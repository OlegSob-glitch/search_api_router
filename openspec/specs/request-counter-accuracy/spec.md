# request-counter-accuracy Specification

## Purpose
TBD - created by archiving change rate-limit-management-with-fallback. Update Purpose after archive.
## Requirements
### Requirement: Request cost calculation from limit parameter
The system SHALL calculate request cost based on limit/max_results/numResults parameters in request body.

#### Scenario: Request with limit parameter
- **WHEN** request body contains "limit": 5
- **THEN** system counts the request as 5 API calls

#### Scenario: Request with max_results parameter
- **WHEN** request body contains "max_results": 10
- **THEN** system counts the request as 10 API calls

#### Scenario: Request with numResults parameter
- **WHEN** request body contains "numResults": 3
- **THEN** system counts the request as 3 API calls

#### Scenario: Request without limit parameters
- **WHEN** request body does not contain limit/max_results/numResults
- **THEN** system counts the request as 1 API call

### Requirement: Counter increment by calculated cost
The system SHALL increment used_this_month by the calculated request cost.

#### Scenario: Successful request with limit=5
- **WHEN** request with limit=5 succeeds
- **THEN** system increments used_this_month by 5

#### Scenario: Failed request
- **WHEN** request fails with error
- **THEN** system does not increment used_this_month

### Requirement: Counter sync on quota exhaustion
The system SHALL synchronize counters when quota exhaustion error is received.

#### Scenario: Quota exhaustion error
- **WHEN** API returns HTTP 402/403 quota exhaustion error
- **THEN** system sets used_this_month to monthly_limit (typically 1000)
- **AND** system sets health_status to 'free_limit_out'

### Requirement: Counter accuracy per service
The system SHALL use service-specific parameter names for cost calculation.

#### Scenario: Tavily request cost
- **WHEN** Tavily request contains "max_results": 5
- **THEN** system counts as 5 API calls

#### Scenario: Exa request cost
- **WHEN** Exa request contains "numResults": 5
- **THEN** system counts as 5 API calls

#### Scenario: Brave request cost
- **WHEN** Brave request contains "count": 5
- **THEN** system counts as 5 API calls

