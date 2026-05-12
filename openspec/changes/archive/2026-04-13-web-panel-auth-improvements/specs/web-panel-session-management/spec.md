## ADDED Requirements

### Requirement: Session token generation
The system SHALL generate a unique session token for each authenticated user.

#### Scenario: Successful authentication
- **WHEN** user provides valid panel token or acknowledges auto-generated token
- **THEN** system generates a UUID v4 session token
- **THEN** system stores session in `panel_sessions` table with `created_at` and `last_activity` timestamps
- **THEN** system sets HTTP-only cookie with session token

### Requirement: 24-hour session timeout
The system SHALL invalidate sessions after 24 hours of inactivity.

#### Scenario: Active session
- **WHEN** authenticated user makes a request to `/panel/*` endpoint
- **THEN** system updates `last_activity` timestamp to current time
- **THEN** system allows access to the requested resource

#### Scenario: Inactive session
- **WHEN** authenticated user's session has `last_activity` older than 24 hours
- **THEN** system invalidates the session
- **THEN** system redirects user to `/panel/login`

### Requirement: Session validation
The system SHALL validate session on every protected panel request.

#### Scenario: Valid session
- **WHEN** request includes valid session cookie
- **THEN** system grants access to panel resources

#### Scenario: Invalid session
- **WHEN** request includes invalid or expired session cookie
- **THEN** system denies access
- **THEN** system redirects to `/panel/login`

### Requirement: Session cleanup
The system SHALL periodically remove expired sessions from the database.

#### Scenario: Background cleanup
- **WHEN** cleanup job runs (at least once per hour)
- **THEN** system deletes all sessions with `last_activity` older than 24 hours
