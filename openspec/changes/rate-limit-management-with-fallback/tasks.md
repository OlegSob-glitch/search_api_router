# Implementation Tasks

## 1. Database Schema Updates

- [ ] 1.1 Add request_status column to metrics table (TEXT: success/rate_limit/quota_exceeded/error)
- [ ] 1.2 Add response_code column to metrics table (INTEGER: HTTP status code)
- [ ] 1.3 Add retry_after column to metrics table (INTEGER: seconds from Retry-After header)
- [ ] 1.4 Add fallback_used column to metrics table (BOOLEAN: whether fallback was used)
- [ ] 1.5 Add fallback_from_token_id column to metrics table (INTEGER: original token that failed)
- [ ] 1.6 Add last_recovery_check column to tokens table (DATETIME: for recovery tracking)
- [ ] 1.7 Add failure_count column to tokens table (INTEGER: consecutive failure count)
- [ ] 1.8 Add last_failure_at column to tokens table (DATETIME: last failure timestamp)
- [ ] 1.9 Create service_config table (service, requests_per_second, requests_per_month, burst_size, recovery_check_interval_hours)
- [ ] 1.10 Create database migration script for schema changes
- [ ] 1.11 Create INSERT statements for default service_config records
- [ ] 1.12 Execute INSERT statements for brave, tavily, exa, context7

## 2. Model Updates

- [ ] 2.1 Add HealthStatusRateLimit constant to pkg/models/token.go
- [ ] 2.2 Add HealthStatusFreeLimitOut constant to pkg/models/token.go
- [ ] 2.3 Add LastRecoveryCheck field to Token struct
- [ ] 2.4 Add FailureCount field to Token struct
- [ ] 2.5 Add LastFailureAt field to Token struct
- [ ] 2.6 Update Metric struct to include RequestStatus, ResponseCode, RetryAfter fields
- [ ] 2.7 Update Metric struct to include FallbackUsed, FallbackFromTokenId fields

## 3. Service Rate Limit Configuration

- [ ] 3.1 Create ServiceRateLimit struct in internal/router/ratelimit.go
- [ ] 3.2 Add DefaultServiceRateLimits map with default values
- [ ] 3.3 Create ServiceConfigRepository for database operations
- [ ] 3.4 Add GetServiceConfig function (database first, fallback to defaults)
- [ ] 3.5 Add UpdateServiceConfig function for settings page

## 4. Error Detection and Classification

- [ ] 4.1 Create ErrorType enum (rate_limit, quota_exceeded, other_error)
- [ ] 4.2 Create ClassifyAPIError function in internal/handlers/service.go
- [ ] 4.3 Implement HTTP 429 detection for rate_limit classification
- [ ] 4.4 Implement HTTP 402/403 detection for quota_exceeded classification
- [ ] 4.5 Implement Retry-After header extraction from response
- [ ] 4.6 Update all handler Search methods to return classified errors

## 5. Token Fallback Logic

- [ ] 5.1 Update SelectAndIncrementToken to exclude rate_limit and free_limit_out tokens
- [ ] 5.2 Create GetNextAvailableToken function in internal/database/tokens.go
- [ ] 5.3 Implement fallback loop in internal/router/router.go Search method
- [ ] 5.4 Add retry tracking to count failed token attempts
- [ ] 5.5 Implement max retry limit (equal to number of tokens for service)

## 6. Health Status Updates

- [ ] 6.1 Create UpdateTokenHealthStatus function in internal/database/tokens.go
- [ ] 6.2 Implement rate_limit status transition on HTTP 429
- [ ] 6.3 Implement free_limit_out status transition on HTTP 402/403
- [ ] 6.4 Implement active status recovery on successful request after rate_limit
- [ ] 6.5 Add counter sync (used_this_month = monthly_limit) on quota_exceeded

## 7. Agent Error Response

- [ ] 7.1 Create RateLimitErrorResponse struct in pkg/models/response.go
- [ ] 7.2 Create QuotaExhaustedErrorResponse struct in pkg/models/response.go
- [ ] 7.3 Implement error response formatting with retry_after calculation
- [ ] 7.4 Add alternative services suggestion to error responses
- [ ] 7.5 Update router to return structured errors instead of generic errors

## 8. Request Counter Accuracy

- [ ] 8.1 Create CalculateRequestCost function in internal/router/router.go
- [ ] 8.2 Implement limit parameter parsing for generic requests
- [ ] 8.3 Implement max_results parsing for Tavily
- [ ] 8.4 Implement numResults parsing for Exa
- [ ] 8.5 Implement count parsing for Brave
- [ ] 8.6 Update token usage increment to use calculated cost

## 9. Daily Recovery Check

- [ ] 9.0 Create internal/router/recovery.go file
- [ ] 9.1 Create DailyRecoveryChecker struct
- [ ] 9.2 Implement GetTokensNeedingRecovery function (check last_recovery_check + interval)
- [ ] 9.3 Implement CheckTokenRecovery function with minimal test query
- [ ] 9.4 Implement recovery success handling (reset counters, update status, update last_recovery_check)
- [ ] 9.5 Implement recovery failure handling (update last_recovery_check only)
- [ ] 9.6 Add 1-second spacing between recovery check requests
- [ ] 9.7 Implement configurable interval skip logic (from service_config)
- [ ] 9.8 Create StartRecoveryJob function with configurable schedule

## 10. Request/Response Logging

- [ ] 10.1 Update RecordRequest to accept request_status parameter
- [ ] 10.2 Update RecordRequest to accept response_code parameter
- [ ] 10.3 Update RecordRequest to accept retry_after parameter
- [ ] 10.4 Update RecordRequest to accept fallback_used parameter
- [ ] 10.5 Update RecordRequest to accept fallback_from_token_id parameter
- [ ] 10.6 Add logging calls in router Search method for all outcomes
- [ ] 10.7 Log successful requests with status 'success'
- [ ] 10.8 Log rate limit errors with status 'rate_limit'
- [ ] 10.9 Log quota exceeded errors with status 'quota_exceeded'
- [ ] 10.10 Log other errors with status 'error'
- [ ] 10.11 Set fallback_used=true when token fallback occurred
- [ ] 10.12 Set fallback_from_token_id to original failed token ID

## 11. Metrics Page Updates

- [ ] 11.1 Update web/templates/metrics.html to display request logs
- [ ] 11.2 Add request log table with columns: timestamp, service, token_id, status, response_code, response_time, fallback_used, error
- [ ] 11.3 Add filtering by service and status
- [ ] 11.4 Add summary statistics section showing success rates and error counts
- [ ] 11.5 Add fallback rate statistic (X% of requests required fallback)
- [ ] 11.6 Add color coding for different health statuses (active=green, rate_limit=yellow, free_limit_out=red)

## 12. Token Deprioritization Logic

- [ ] 12.1 Implement IncrementFailureCount function
- [ ] 12.2 Implement ResetFailureCount function (on success)
- [ ] 12.3 Implement IsDeprioritized function (failure_count >= 3 AND last_failure_at < 5 minutes ago)
- [ ] 12.4 Update token selection to deprioritize (not exclude) deprioritized tokens
- [ ] 12.5 Implement failure count decay (decrement on each success)
- [ ] 12.6 Implement failure count reset (after 1 hour of no failures)

## 13. Settings Page

- [ ] 13.1 Create web/templates/settings.html template
- [ ] 13.2 Add HandleSettings GET handler (show current config)
- [ ] 13.3 Add HandleSettings POST handler (save config)
- [ ] 13.4 Add form for each service with fields: requests_per_second, requests_per_month, burst_size, recovery_check_interval_hours
- [ ] 13.5 Pre-fill form with current values from database or defaults
- [ ] 13.6 Add validation for form inputs (positive numbers only)
- [ ] 13.7 Add success/error flash messages

## 14. Documentation

- [ ] 14.1 Update README with rate limit handling behavior
- [ ] 14.2 Document health status states and transitions
- [ ] 14.3 Document error response formats for API consumers
- [ ] 14.4 Add troubleshooting guide for rate limit issues
- [ ] 14.5 Document settings page configuration options

## 15. Integration Testing

- [ ] 15.1 Test token fallback on rate limit with mock API
- [ ] 15.2 Test token fallback on quota exhaustion with mock API
- [ ] 15.3 Test health status transitions
- [ ] 15.4 Test daily recovery check job
- [ ] 15.5 Test request counter accuracy with various limit parameters
- [ ] 15.6 Test error response formatting for agents
- [ ] 15.7 Test metrics page displays logs correctly
- [ ] 15.8 Test token deprioritization logic
- [ ] 15.9 Test settings page save/load functionality
