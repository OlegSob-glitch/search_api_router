# api-rate-limit-handling Specification

## Purpose
TBD - created by archiving change rate-limit-management-with-fallback. Update Purpose after archive.
## Requirements
### Requirement: Service-specific rate limit configuration
The system SHALL maintain per-service rate limit configuration based on API documentation.

#### Scenario: Brave rate limit configuration
- **WHEN** system initializes rate limit configuration
- **THEN** Brave service is configured with 10 requests per second limit

#### Scenario: Tavily rate limit configuration
- **WHEN** system initializes rate limit configuration
- **THEN** Tavily service is configured with 3 requests per second limit

#### Scenario: Exa rate limit configuration
- **WHEN** system initializes rate limit configuration
- **THEN** Exa service is configured with 10 requests per second limit

#### Scenario: Context7 rate limit configuration
- **WHEN** system initializes rate limit configuration
- **THEN** Context7 service is configured with 5 requests per second limit

### Requirement: Rate limit error detection (HTTP 429)
The system SHALL detect HTTP 429 responses from API services as rate limit errors.

#### Scenario: Brave returns 429
- **WHEN** Brave API returns HTTP 429 status code
- **THEN** system classifies the error as rate_limit type

#### Scenario: Tavily returns 429
- **WHEN** Tavily API returns HTTP 429 status code
- **THEN** system classifies the error as rate_limit type

#### Scenario: Exa returns 429
- **WHEN** Exa API returns HTTP 429 status code
- **THEN** system classifies the error as rate_limit type

#### Scenario: Context7 returns 429
- **WHEN** Context7 API returns HTTP 429 status code
- **THEN** system classifies the error as rate_limit type

### Requirement: Monthly quota exhaustion detection (HTTP 402/403)
The system SHALL detect HTTP 402 or 403 responses with quota-related error messages as monthly quota exhaustion.

#### Scenario: API returns 402 with quota message
- **WHEN** API returns HTTP 402 status code with "quota" or "limit" in error message
- **THEN** system classifies the error as quota_exceeded type

#### Scenario: API returns 403 with quota message
- **WHEN** API returns HTTP 403 status code with "quota" or "limit" in error message
- **THEN** system classifies the error as quota_exceeded type

### Requirement: Retry-After header extraction
The system SHALL extract Retry-After header from 429 responses when available.

#### Scenario: 429 response with Retry-After header
- **WHEN** API returns HTTP 429 with Retry-After header
- **THEN** system extracts the retry delay in seconds

#### Scenario: 429 response without Retry-After header
- **WHEN** API returns HTTP 429 without Retry-After header
- **THEN** system uses default retry delay of 60 seconds

### Requirement: Successful fallback logging
The system SHALL log when a request succeeds after token fallback.

#### Scenario: Fallback succeeds
- **WHEN** first token fails with rate limit or quota error
- **AND** second token succeeds
- **THEN** system logs request with fallback_used = true
- **AND** system logs fallback_from_token_id = first token ID
- **AND** system returns success response (no error to agent)

