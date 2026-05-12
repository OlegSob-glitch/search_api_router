## ADDED Requirements

### Requirement: Root URL redirect
The system SHALL redirect requests to the root URL to the panel login page.

#### Scenario: Root URL access
- **WHEN** user visits `http://ip:port/` or `http://localhost:8088/`
- **THEN** system responds with HTTP 302 redirect
- **THEN** redirect location is `/panel/login`

### Requirement: Preserve query parameters
The system SHALL preserve query parameters during redirect when applicable.

#### Scenario: Root URL with query params
- **WHEN** user visits `http://ip:port/?param=value`
- **THEN** system redirects to `/panel/login?param=value`
