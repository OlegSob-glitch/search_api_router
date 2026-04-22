# Rate Limit Management with Fallback

## Why

The current implementation lacks proper handling of API rate limits (429 errors) and monthly quota exhaustion (402/403 errors). When limits are exceeded, the system returns errors to agents without attempting fallback to alternative tokens or providing actionable retry guidance. This results in failed agent tasks and poor user experience when dealing with rate-limited API services.

## What Changes

- **Per-service rate limit configuration**: Each API service (Brave, Tavily, Exa, Context7) will have individual rate limit settings based on their documented limits
- **Token fallback on rate limit**: When a token hits rate limit (429), automatically retry with the next available token for the same service
- **Token fallback on monthly quota exhaustion**: When a token hits monthly quota (402/403), automatically retry with the next available token
- **Agent retry guidance**: When all tokens for a service are rate-limited, return a structured error message telling the agent to wait X seconds before retrying
- **Health status tracking**: 
  - `rate_limit` (yellow) - token hit rate limit, set on 429 response
  - `free_limit_out` - token exhausted monthly quota, set on 402/403 response
  - `active` - token is healthy, restored after successful request
- **Daily recovery check**: Tokens with `free_limit_out` status will be tested once per day; if successful, reset counters and restore to `active`
- **Request counter accuracy**: Track actual API consumption based on request parameters (e.g., `limit: 5` may count as 5 requests to the API)
- **Request/response logging**: Log all request statuses and display on metrics page
- **Counter synchronization**: When monthly quota exceeded error is received, set `query=max` (1000) and `remain=0` to prevent confusion with rate limits

## Capabilities

### New Capabilities

- `api-rate-limit-handling`: Per-service rate limit configuration, detection of 429 vs 402/403 errors, and appropriate response handling
- `token-fallback-mechanism`: Automatic fallback to next available token when current token hits rate limit or monthly quota
- `agent-retry-guidance`: Structured error responses that tell agents to wait specific duration before retrying
- `health-status-lifecycle`: Health status state machine with transitions between active, rate_limit, and free_limit_out states
- `daily-recovery-check`: Scheduled job to test tokens with free_limit_out status once per day
- `request-counter-accuracy`: Accurate tracking of API consumption based on actual request parameters
- `request-response-logging`: Comprehensive logging of all request/response statuses for metrics display

### Modified Capabilities

- `token-management`: Adding health_status transitions, rate_limit and free_limit_out states, and counter synchronization logic
- `router-search-flow`: Modifying search flow to include fallback logic and rate limit detection

## Impact

- **Code**: 
  - `internal/router/router.go` - Add fallback logic and rate limit detection
  - `internal/router/ratelimit.go` - Add per-service rate limit configuration
  - `internal/handlers/*.go` - Enhance error parsing for 429 vs 402/403
  - `internal/database/tokens.go` - Add health status update methods
  - `pkg/models/token.go` - Add new health status constants
  - `internal/metrics/metrics.go` - Add request/response logging
  - `web/templates/metrics.html` - Display request logs
- **Database**: New columns for health status tracking (already exists), potential new table for request logs
- **APIs**: Error response format changes to include retry-after information
- **Dependencies**: No new external dependencies required
