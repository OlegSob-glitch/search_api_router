# daily-recovery-check Specification

## Purpose
TBD - created by archiving change rate-limit-management-with-fallback. Update Purpose after archive.
## Requirements
### Requirement: Daily recovery check job
The system SHALL run a daily recovery check job to test tokens with health_status = 'free_limit_out'.

#### Scenario: Daily check runs
- **WHEN** daily recovery check job executes
- **THEN** system queries all tokens with health_status = 'free_limit_out'
- **AND** system makes a test request for each token

### Requirement: Recovery check success handling
The system SHALL reset token counters and restore health_status when recovery check succeeds.

#### Scenario: Recovery check succeeds
- **WHEN** token with health_status = 'free_limit_out' returns successful response
- **THEN** system sets used_this_month to 0
- **AND** system sets health_status to 'active'

### Requirement: Recovery check failure handling
The system SHALL leave token unchanged when recovery check fails.

#### Scenario: Recovery check fails
- **WHEN** token with health_status = 'free_limit_out' returns error response
- **THEN** system keeps health_status as 'free_limit_out'
- **AND** system keeps used_this_month unchanged

### Requirement: Recovery check spacing
The system SHALL space out recovery check requests to avoid rate limiting.

#### Scenario: Multiple tokens need recovery check
- **WHEN** multiple tokens have health_status = 'free_limit_out'
- **THEN** system makes requests with at least 1 second between each

### Requirement: Recovery check skip recent
The system SHALL skip tokens that were last checked within 23 hours.

#### Scenario: Token recently checked
- **WHEN** token with health_status = 'free_limit_out' was last checked less than 23 hours ago
- **THEN** system skips the recovery check for that token

### Requirement: Minimal test query
The system SHALL use minimal test queries for recovery checks.

#### Scenario: Recovery check query
- **WHEN** system makes recovery check request
- **THEN** query is a simple test string like "test"
- **AND** request parameters minimize API consumption (e.g., limit=1)

