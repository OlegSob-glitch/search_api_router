# Rate Limit Management with Fallback - Design

## Context

The current search API router manages multiple tokens per service (Brave, Tavily, Exa, Context7) but lacks intelligent handling of API rate limits and quota exhaustion. When a token hits a rate limit (HTTP 429) or monthly quota (HTTP 402/403), the system returns an error without attempting fallback to other tokens. Additionally, the request counters may not accurately reflect actual API consumption when agents send parameters like `limit: 5`.

**Current State:**
- Tokens have `health_status` field but it's only used for basic active/inactive tracking
- No distinction between rate limit (429) and quota exhaustion (402/403) errors
- No fallback mechanism when a token fails
- Request counters increment by 1 regardless of actual API consumption
- No structured error messages for agents to understand retry timing

**Constraints:**
- Application runs in Docker
- SQLite database with `_txlock=immediate` for atomic operations
- Existing health_status field in tokens table
- MCP agents consume the API and need actionable error messages

## Goals / Non-Goals

**Goals:**
- Implement per-service rate limit configuration based on API documentation
- Detect and differentiate between rate limit (429) and quota exhaustion (402/403) errors
- Automatically fallback to next available token when current token fails
- Provide structured error messages with retry timing for agents
- Track health status transitions (active → rate_limit → active, active → free_limit_out → active)
- Implement daily recovery check for tokens with free_limit_out status
- Accurately track API consumption based on request parameters
- Log all request/response statuses for metrics display

**Non-Goals:**
- Modifying external API behaviors
- Implementing request queuing or throttling at the application level
- Adding new authentication mechanisms
- Changing the MCP protocol interface

## Decisions

### 1. Health Status State Machine

**Decision:** Use explicit health status constants with defined transitions

**Rationale:** Clear state management prevents ambiguous token states and enables proper fallback logic.

```
States:
- untested: New token, not yet validated
- active: Token is healthy and available for use
- rate_limit: Token hit rate limit (429), temporarily unavailable
- free_limit_out: Token exhausted monthly quota (402/403)
- inactive: Token manually disabled

Transitions:
- untested → active: Successful health check
- active → rate_limit: HTTP 429 response received
- rate_limit → active: Successful request after rate limit
- active → free_limit_out: HTTP 402/403 response received
- free_limit_out → active: Daily recovery check succeeds
- any → inactive: Manual disable via panel
```

### 2. Token Fallback Strategy

**Decision:** Sequential fallback with immediate retry

**Rationale:** Simple to implement and debug. When token A hits rate limit, try token B immediately. If all tokens fail, return aggregated error with retry timing.

**Flow:**
```
1. Select token with most remaining quota
2. Make API request
3. If 429 (rate limit):
   a. Set token health_status = "rate_limit"
   b. Try next token with most quota
   c. If all tokens rate-limited: return error with max(retry_after) from all tokens
4. If 402/403 (quota exhausted):
   a. Set token health_status = "free_limit_out"
   b. Set used_this_month = monthly_limit (counter sync)
   c. Try next token
   d. If all tokens exhausted: return error suggesting alternative service
5. If success:
   a. If token was rate_limit, set health_status = "active"
   b. Return response
```

### 3. Per-Service Rate Limit Configuration

**Decision:** Configurable via settings page with sensible defaults

**Rationale:** Different API plans may have different limits. Admins should be able to adjust based on their actual API subscriptions.

**Implementation:**
- Settings page (`/panel/settings`) with form for each service
- Store configuration in database table `service_config`
- Default values loaded from code if database record doesn't exist

```go
type ServiceRateLimit struct {
    RequestsPerSecond float64
    RequestsPerMonth  int
    BurstSize         int
}

// Default values (used if not configured in database)
var DefaultServiceRateLimits = map[string]ServiceRateLimit{
    "brave":      {RequestsPerSecond: 10, RequestsPerMonth: 1000, BurstSize: 10},
    "tavily":     {RequestsPerSecond: 3, RequestsPerMonth: 1000, BurstSize: 3},
    "exa":        {RequestsPerSecond: 10, RequestsPerMonth: 1000, BurstSize: 10},
    "context7":   {RequestsPerSecond: 5, RequestsPerMonth: 1000, BurstSize: 5},
}
```

**Database Schema:**
```sql
CREATE TABLE service_config (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    service TEXT UNIQUE NOT NULL,
    requests_per_second REAL DEFAULT 10,
    requests_per_month INTEGER DEFAULT 1000,
    burst_size INTEGER DEFAULT 10,
    recovery_check_interval_hours INTEGER DEFAULT 24,
    updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
);
```

### 4. Request Counter Accuracy

**Decision:** Parse request body for `limit` parameter and multiply counter accordingly

**Rationale:** Some APIs count each result as a separate request. If agent sends `limit: 5`, the API may consume 5 quota units.

**Implementation:**
```go
func calculateRequestCost(service string, requestBody []byte) int {
    var req map[string]interface{}
    json.Unmarshal(requestBody, &req)
    
    if limit, ok := req["limit"].(float64); ok {
        return int(limit)
    }
    if maxResults, ok := req["max_results"].(float64); ok {
        return int(maxResults)
    }
    if numResults, ok := req["numResults"].(float64); ok {
        return int(numResults)
    }
    return 1
}
```

### 5. Daily Recovery Check

**Decision:** Configurable interval per service via settings page

**Rationale:** Different APIs may have different quota reset schedules. Admins can configure based on their API plan.

**Implementation:** Background goroutine that:
1. Queries all tokens with `health_status = 'free_limit_out'`
2. For each token, check if last_recovery_check was > configured interval ago
3. If eligible, make a test request
4. If successful: reset `used_this_month = 0`, set `health_status = 'active'`, update last_recovery_check
5. If failed: update last_recovery_check only, leave status unchanged
6. Space out requests (1 second between each)

**Database Schema Addition:**
```sql
ALTER TABLE tokens ADD COLUMN last_recovery_check DATETIME;
```

### 6. Request/Response Logging

**Decision:** Store logs in existing metrics table with extended fields

**Rationale:** Reuses existing infrastructure, no new table needed.

**Schema Extension:**
```sql
ALTER TABLE metrics ADD COLUMN request_status TEXT;  -- success, rate_limit, quota_exceeded, error
ALTER TABLE metrics ADD COLUMN response_code INTEGER; -- HTTP status code
ALTER TABLE metrics ADD COLUMN retry_after INTEGER;   -- seconds from Retry-After header
```

### 7. Agent Error Response Format

**Decision:** Structured JSON with retry guidance

**Rationale:** Agents need machine-readable error responses to make decisions.

```json
{
    "error": "rate_limit_exceeded",
    "service": "tavily",
    "message": "All tavily tokens are rate-limited. Retry after 45 seconds.",
    "retry_after": 45,
    "alternatives": ["exa", "brave", "context7"]
}
```

### 8. Token Deprioritization for Repeated Failures

**Decision:** Temporary deprioritization with decay mechanism

**Rationale:** Prevents "thrashing" where a token keeps getting selected and failing due to rate limits.

**Implementation:**
- Add `failure_count` and `last_failure_at` fields to Token
- After 3 consecutive rate limit failures, deprioritize token for 5 minutes
- Each successful request reduces failure_count by 1
- Reset failure_count after 1 hour of no failures
- Deprioritized tokens are selected LAST (after all active tokens) but not excluded

**Database Schema Addition:**
```sql
ALTER TABLE tokens ADD COLUMN failure_count INTEGER DEFAULT 0;
ALTER TABLE tokens ADD COLUMN last_failure_at DATETIME;
```

### 9. Fallback Metrics Logging

**Decision:** Log fallback events in metrics table

**Rationale:** Understand how often fallback is needed for capacity planning and debugging.

**Implementation:**
- Add `fallback_used` boolean field to metrics table
- Add `fallback_from_token_id` to track which token was replaced
- Dashboard shows fallback rate: "X% of requests required token fallback"
- Alert if fallback rate > 10% (indicates capacity issues)

## Risks / Trade-offs

### Risk 1: Race Conditions in Token Selection

**Risk:** Parallel requests may select the same token, causing cascading rate limits.

**Mitigation:** Use existing atomic `SelectAndIncrementToken` with SQLite `_txlock=immediate`. Add health_status filter to exclude rate_limited tokens.

### Risk 2: Counter Drift Between App and API

**Risk:** Application counters may diverge from actual API counters due to:
- Failed requests that still consumed quota
- Different counting rules (e.g., limit parameter)
- API counting retries as separate requests

**Mitigation:** 
- On 402/403 error, immediately sync counter: `used_this_month = monthly_limit`
- Log discrepancies for manual review
- Accept small drift as unavoidable

### Risk 3: Daily Recovery Check Rate Limiting

**Risk:** Daily check requests may themselves hit rate limits.

**Mitigation:**
- Use minimal test queries
- Space out checks across tokens (1 request per second)
- Skip check if token was last checked < configured interval (default 24 hours)

### Risk 4: Agent Confusion on Error Messages

**Risk:** Agents may not understand retry guidance or may retry too aggressively.

**Mitigation:**
- Use clear, explicit error messages
- Include `retry_after` in seconds
- Suggest alternative services when all tokens exhausted

### Trade-off: Simplicity vs. Sophistication

**Decision:** Favor simplicity over sophisticated rate limiting algorithms.

**Rationale:** Token bucket algorithm already exists in `ratelimit.go`. Adding per-token tracking and fallback is complex enough without adding predictive rate limiting or machine learning.

## Migration Plan

### Phase 1: Data Model Changes (No Downtime)
1. Add database columns for request logging (request_status, response_code, retry_after)
2. Add health status constants to models
3. Deploy and verify migrations

### Phase 2: Core Logic (No Downtime)
1. Implement service rate limit configuration
2. Add error parsing in handlers (429 vs 402/403 detection)
3. Implement token fallback logic in router
4. Add health status update methods
5. Deploy and monitor

### Phase 3: Enhanced Features (No Downtime)
1. Implement daily recovery check job
2. Add request counter accuracy logic
3. Update metrics page to show request logs
4. Deploy and validate

### Rollback Strategy
- All changes are additive; no breaking changes
- If issues arise, set recovery_check_interval_hours to 9999 to disable recovery checks
- Database migrations are reversible (add columns only)

## Decisions Summary (Open Questions Resolved)

1. **Feature flag for fallback logic:** NOT NEEDED - service is in test environment with no traffic yet

2. **Token deprioritization:** IMPLEMENTED - see Decision 8 above (failure_count with decay)

3. **Configurable recovery check:** IMPLEMENTED - via settings page with per-service configuration (see Decision 5)

4. **Error format for agents:** STRUCTURED JSON - see Decision 7 above

5. **Log fallbacks as metric:** IMPLEMENTED - see Decision 9 above (fallback_used field in metrics)
