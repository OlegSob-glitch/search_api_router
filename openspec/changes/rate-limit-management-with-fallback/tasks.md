# Implementation Tasks

## 1. Database Schema Updates

- [x] 1.1 Add request_status column to metrics table (TEXT: success/rate_limit/quota_exceeded/error)
- [x] 1.2 Add response_code column to metrics table (INTEGER: HTTP status code)
- [x] 1.3 Add retry_after column to metrics table (INTEGER: seconds from Retry-After header)
- [x] 1.4 Add fallback_used column to metrics table (BOOLEAN: whether fallback was used)
- [x] 1.5 Add fallback_from_token_id column to metrics table (INTEGER: original token that failed)
- [x] 1.6 Add last_recovery_check column to tokens table (DATETIME: for recovery tracking)
- [x] 1.7 Add failure_count column to tokens table (INTEGER: consecutive failure count)
- [x] 1.8 Add last_failure_at column to tokens table (DATETIME: last failure timestamp)
- [x] 1.9 Create service_config table (service, requests_per_second, requests_per_month, burst_size, recovery_check_interval_hours)
- [x] 1.10 Create database migration script for schema changes
- [x] 1.11 Create INSERT statements for default service_config records
- [x] 1.12 Execute INSERT statements for brave, tavily, exa, context7

## 2. Model Updates

- [x] 2.1 Add HealthStatusRateLimit constant to pkg/models/token.go
- [x] 2.2 Add HealthStatusFreeLimitOut constant to pkg/models/token.go
- [x] 2.3 Add LastRecoveryCheck field to Token struct
- [x] 2.4 Add FailureCount field to Token struct
- [x] 2.5 Add LastFailureAt field to Token struct
- [x] 2.6 Update Metric struct to include RequestStatus, ResponseCode, RetryAfter fields
- [x] 2.7 Update Metric struct to include FallbackUsed, FallbackFromTokenId fields

## 3. Service Rate Limit Configuration

- [x] 3.1 Create ServiceRateLimit struct in internal/router/ratelimit.go
- [x] 3.2 Add DefaultServiceRateLimits map with default values
- [x] 3.3 Create ServiceConfigRepository for database operations
- [x] 3.4 Add GetServiceConfig function (database first, fallback to defaults)
- [x] 3.5 Add UpdateServiceConfig function for settings page

## 4. Error Detection and Classification

- [x] 4.1 Create ErrorType enum (rate_limit, quota_exceeded, other_error)
- [x] 4.2 Create ClassifyAPIError function in internal/handlers/service.go
- [x] 4.3 Implement HTTP 429 detection for rate_limit classification
- [x] 4.4 Implement HTTP 402/403 detection for quota_exceeded classification
- [x] 4.5 Implement Retry-After header extraction from response
- [x] 4.6 Update all handler Search methods to return classified errors

## 5. Token Fallback Logic

- [x] 5.1 Update SelectAndIncrementToken to exclude rate_limit and free_limit_out tokens
- [x] 5.2 Create GetNextAvailableToken function in internal/database/tokens.go
- [x] 5.3 Implement fallback loop in internal/router/router.go Search method
- [x] 5.4 Add retry tracking to count failed token attempts
- [x] 5.5 Implement max retry limit (equal to number of tokens for service)

## 6. Health Status Updates

- [x] 6.1 Create UpdateTokenHealthStatus function in internal/database/tokens.go
- [x] 6.2 Implement rate_limit status transition on HTTP 429
- [x] 6.3 Implement free_limit_out status transition on HTTP 402/403
- [x] 6.4 Implement active status recovery on successful request after rate_limit
- [x] 6.5 Add counter sync (used_this_month = monthly_limit) on quota_exceeded

## 7. Agent Error Response

- [x] 7.1 Create RateLimitErrorResponse struct in pkg/models/response.go
- [x] 7.2 Create QuotaExhaustedErrorResponse struct in pkg/models/response.go
- [x] 7.3 Implement error response formatting with retry_after calculation
- [x] 7.4 Add alternative services suggestion to error responses
- [x] 7.5 Update router to return structured errors instead of generic errors

## 8. Request Counter Accuracy

- [x] 8.1 Create CalculateRequestCost function in internal/router/router.go
- [x] 8.2 Implement limit parameter parsing for generic requests
- [x] 8.3 Implement max_results parsing for Tavily
- [x] 8.4 Implement numResults parsing for Exa
- [x] 8.5 Implement count parsing for Brave
- [x] 8.6 Update token usage increment to use calculated cost

## 9. Daily Recovery Check

- [x] 9.0 Create internal/router/recovery.go file
- [x] 9.1 Create DailyRecoveryChecker struct
- [x] 9.2 Implement GetTokensNeedingRecovery function (check last_recovery_check + interval)
- [x] 9.3 Implement CheckTokenRecovery function with minimal test query
- [x] 9.4 Implement recovery success handling (reset counters, update status, update last_recovery_check)
- [x] 9.5 Implement recovery failure handling (update last_recovery_check only)
- [x] 9.6 Add 1-second spacing between recovery check requests
- [x] 9.7 Implement configurable interval skip logic (from service_config)
- [x] 9.8 Create StartRecoveryJob function with configurable schedule

## 10. Request/Response Logging

- [x] 10.1 Update RecordRequest to accept request_status parameter
- [x] 10.2 Update RecordRequest to accept response_code parameter
- [x] 10.3 Update RecordRequest to accept retry_after parameter
- [x] 10.4 Update RecordRequest to accept fallback_used parameter
- [x] 10.5 Update RecordRequest to accept fallback_from_token_id parameter
- [x] 10.6 Add logging calls in router Search method for all outcomes
- [x] 10.7 Log successful requests with status 'success'
- [x] 10.8 Log rate limit errors with status 'rate_limit'
- [x] 10.9 Log quota exceeded errors with status 'quota_exceeded'
- [x] 10.10 Log other errors with status 'error'
- [x] 10.11 Set fallback_used=true when token fallback occurred
- [x] 10.12 Set fallback_from_token_id to original failed token ID

## 11. Metrics Page Updates

- [x] 11.1 Update web/templates/metrics.html to display request logs
- [x] 11.2 Add request log table with columns: timestamp, service, token_id, status, response_code, response_time, fallback_used, error
- [x] 11.3 Add filtering by service and status
- [x] 11.4 Add summary statistics section showing success rates and error counts
- [x] 11.5 Add fallback rate statistic (X% of requests required fallback)
- [x] 11.6 Add color coding for different health statuses (active=green, rate_limit=yellow, free_limit_out=red)

## 12. Token Deprioritization Logic

- [x] 12.1 Implement IncrementFailureCount function
- [x] 12.2 Implement ResetFailureCount function (on success)
- [x] 12.3 Implement IsDeprioritized function (failure_count >= 3 AND last_failure_at < 5 minutes ago)
- [x] 12.4 Update token selection to deprioritize (not exclude) deprioritized tokens
- [x] 12.5 Implement failure count decay (decrement on each success)
- [x] 12.6 Implement failure count reset (after 1 hour of no failures)

## 13. Settings Page

- [x] 13.1 Create web/templates/settings.html template
- [x] 13.2 Add HandleSettings GET handler (show current config)
- [x] 13.3 Add HandleSettings POST handler (save config)
- [x] 13.4 Add form for each service with fields: requests_per_second, requests_per_month, burst_size, recovery_check_interval_hours
- [x] 13.5 Pre-fill form with current values from database or defaults
- [x] 13.6 Add validation for form inputs (positive numbers only)
- [x] 13.7 Add success/error flash messages

## 14. Documentation

- [x] 14.1 Update README with rate limit handling behavior
- [x] 14.2 Document health status states and transitions
- [x] 14.3 Document error response formats for API consumers
- [x] 14.4 Add troubleshooting guide for rate limit issues
- [x] 14.5 Document settings page configuration options

## 15. Integration Testing

- [x] 15.1 Test token fallback on rate limit with mock API
- [x] 15.2 Test token fallback on quota exhaustion with mock API
- [x] 15.3 Test health status transitions
- [x] 15.4 Test daily recovery check job
- [x] 15.5 Test request counter accuracy with various limit parameters
- [x] 15.6 Test error response formatting for agents
- [x] 15.7 Test metrics page displays logs correctly
- [x] 15.8 Test token deprioritization logic
- [x] 15.9 Test settings page save/load functionality
