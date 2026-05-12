# request-response-logging Specification

## Purpose
TBD - created by archiving change rate-limit-management-with-fallback. Update Purpose after archive.
## Requirements
### Requirement: Request log storage
The system SHALL store request/response logs in the metrics table.

#### Scenario: Successful request logged
- **WHEN** request completes successfully
- **THEN** system creates metrics record with request_status = 'success'
- **AND** response_code = 200
- **AND** service name recorded
- **AND** token_id recorded
- **AND** timestamp recorded
- **AND** response_time_ms recorded

#### Scenario: Rate limit error logged
- **WHEN** request returns HTTP 429
- **THEN** system creates metrics record with request_status = 'rate_limit'
- **AND** response_code = 429
- **AND** retry_after value recorded if available

#### Scenario: Quota exhaustion error logged
- **WHEN** request returns HTTP 402/403 quota error
- **THEN** system creates metrics record with request_status = 'quota_exceeded'
- **AND** response_code = 402 or 403

#### Scenario: Other error logged
- **WHEN** request returns other error
- **THEN** system creates metrics record with request_status = 'error'
- **AND** response_code recorded
- **AND** error message recorded

### Requirement: Metrics page displays request logs
The system SHALL display request/response logs on the metrics page.

#### Scenario: Metrics page shows recent logs
- **WHEN** user views metrics page
- **THEN** page displays recent request logs with:
  - Timestamp
  - Service name
  - Token ID
  - Request status (success/rate_limit/quota_exceeded/error)
  - Response code
  - Response time
  - Error message (if applicable)

### Requirement: Log retention
The system SHALL retain request logs for a configurable number of days.

#### Scenario: Log purging
- **WHEN** logs exceed retention period (default 30 days)
- **THEN** system automatically purges old logs

### Requirement: Log aggregation
The system SHALL aggregate logs for summary statistics.

#### Scenario: Summary statistics
- **WHEN** user views metrics summary
- **THEN** page shows:
  - Total requests by service
  - Success rate by service
  - Rate limit count by service
  - Quota exceeded count by service
  - Average response time by service

