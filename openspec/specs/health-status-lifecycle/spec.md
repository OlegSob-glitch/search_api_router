# health-status-lifecycle Specification

## Purpose
TBD - created by archiving change rate-limit-management-with-fallback. Update Purpose after archive.
## Requirements
### Requirement: Health status constants
The system SHALL define the following health status constants: untested, active, rate_limit, free_limit_out, inactive.

#### Scenario: Health status constants exist
- **WHEN** system initializes
- **THEN** HealthStatusUntested constant equals "untested"
- **AND** HealthStatusActive constant equals "active"
- **AND** HealthStatusRateLimit constant equals "rate_limit"
- **AND** HealthStatusFreeLimitOut constant equals "free_limit_out"
- **AND** HealthStatusInactive constant equals "inactive"

### Requirement: Rate limit status transition
The system SHALL transition token health_status from 'active' to 'rate_limit' when HTTP 429 is received.

#### Scenario: Token hits rate limit
- **WHEN** token with health_status = 'active' returns HTTP 429
- **THEN** system updates token health_status to 'rate_limit'
- **AND** system stores retry_after value if provided

### Requirement: Rate limit recovery transition
The system SHALL transition token health_status from 'rate_limit' to 'active' on successful request.

#### Scenario: Token recovers from rate limit
- **WHEN** token with health_status = 'rate_limit' successfully completes a request
- **THEN** system updates token health_status to 'active'

### Requirement: Free limit out status transition
The system SHALL transition token health_status from 'active' to 'free_limit_out' when HTTP 402/403 quota error is received.

#### Scenario: Token exhausts monthly quota
- **WHEN** token with health_status = 'active' returns HTTP 402/403 with quota error
- **THEN** system updates token health_status to 'free_limit_out'
- **AND** system sets used_this_month to monthly_limit

### Requirement: Free limit recovery transition
The system SHALL transition token health_status from 'free_limit_out' to 'active' when daily recovery check succeeds.

#### Scenario: Token recovers from free limit out
- **WHEN** token with health_status = 'free_limit_out' passes daily recovery check
- **THEN** system updates token health_status to 'active'
- **AND** system resets used_this_month to 0

### Requirement: Token selection excludes rate_limit and free_limit_out
The system SHALL exclude tokens with health_status = 'rate_limit' or 'free_limit_out' from automatic selection.

#### Scenario: Select token with rate limited tokens
- **WHEN** system selects token for request
- **AND** some tokens have health_status = 'rate_limit'
- **THEN** system does not select tokens with health_status = 'rate_limit'

#### Scenario: Select token with free limit out tokens
- **WHEN** system selects token for request
- **AND** some tokens have health_status = 'free_limit_out'
- **THEN** system does not select tokens with health_status = 'free_limit_out'

