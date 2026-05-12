# token-fallback-mechanism Specification

## Purpose
TBD - created by archiving change rate-limit-management-with-fallback. Update Purpose after archive.
## Requirements
### Requirement: Token fallback on rate limit
The system SHALL automatically attempt to use the next available token when the current token returns a rate limit error.

#### Scenario: First token rate limited, second token available
- **WHEN** first token returns HTTP 429 rate limit error
- **AND** second token exists for the same service with health_status = 'active'
- **THEN** system retries the request with the second token
- **AND** system sets first token health_status to 'rate_limit'

#### Scenario: All tokens rate limited
- **WHEN** all tokens for a service return HTTP 429 rate limit error
- **THEN** system returns error with retry_after set to maximum of all tokens' retry-after values

### Requirement: Token fallback on quota exhaustion
The system SHALL automatically attempt to use the next available token when the current token returns a quota exhaustion error.

#### Scenario: First token quota exhausted, second token available
- **WHEN** first token returns HTTP 402/403 quota exhaustion error
- **AND** second token exists for the same service with health_status = 'active'
- **THEN** system retries the request with the second token
- **AND** system sets first token health_status to 'free_limit_out'
- **AND** system sets first token used_this_month to monthly_limit

#### Scenario: All tokens quota exhausted
- **WHEN** all tokens for a service return HTTP 402/403 quota exhaustion error
- **THEN** system returns error suggesting alternative services

### Requirement: Token selection excludes unhealthy tokens
The system SHALL exclude tokens with health_status = 'rate_limit' or 'free_limit_out' from selection.

#### Scenario: Select token with some rate limited
- **WHEN** system needs to select a token for a service
- **AND** some tokens have health_status = 'rate_limit'
- **THEN** system only considers tokens with health_status = 'active' or 'untested'

#### Scenario: Select token with some quota exhausted
- **WHEN** system needs to select a token for a service
- **AND** some tokens have health_status = 'free_limit_out'
- **THEN** system only considers tokens with health_status = 'active' or 'untested'

### Requirement: Fallback preserves request context
The system SHALL preserve the original request parameters when retrying with a different token.

#### Scenario: Retry with different token
- **WHEN** system retries request with different token
- **THEN** query string and all request parameters remain unchanged
- **AND** only the authentication token changes

