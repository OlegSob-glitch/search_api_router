# agent-retry-guidance Specification

## Purpose
TBD - created by archiving change rate-limit-management-with-fallback. Update Purpose after archive.
## Requirements
### Requirement: Rate limit error response format
The system SHALL return structured error responses when all tokens for a service are rate limited.

#### Scenario: All tokens rate limited
- **WHEN** all tokens for a service are rate limited
- **THEN** system returns JSON error with error type "rate_limit_exceeded"
- **AND** response includes service name
- **AND** response includes retry_after in seconds
- **AND** response includes human-readable message with wait time
- **AND** response includes list of alternative services

### Requirement: Quota exhaustion error response format
The system SHALL return structured error responses when all tokens for a service have exhausted their monthly quota.

#### Scenario: All tokens quota exhausted
- **WHEN** all tokens for a service have exhausted monthly quota
- **THEN** system returns JSON error with error type "quota_exhausted"
- **AND** response includes service name
- **AND** response includes human-readable message suggesting alternative service
- **AND** response includes list of alternative services

### Requirement: Error message includes actionable guidance
The system SHALL include actionable guidance in error messages for agents.

#### Scenario: Rate limit error message
- **WHEN** system returns rate limit error
- **THEN** error message explicitly states "Retry after X seconds"

#### Scenario: Quota exhaustion error message
- **WHEN** system returns quota exhaustion error
- **THEN** error message explicitly suggests using alternative service by name

### Requirement: Retry-after calculation
The system SHALL calculate retry_after as the maximum of all tokens' retry-after values.

#### Scenario: Multiple tokens with different retry-after
- **WHEN** token A has retry_after = 30 and token B has retry_after = 45
- **THEN** system returns retry_after = 45

#### Scenario: Token without retry-after header
- **WHEN** token returns 429 without Retry-After header
- **THEN** system uses default value of 60 seconds for that token

