## ADDED Requirements

### Requirement: Auto-generate token on first visit
The system SHALL automatically generate a panel access token when no tokens exist and a user visits the login page.

#### Scenario: No tokens exist
- **WHEN** user visits `/panel/login` and no panel tokens exist in the database
- **THEN** system generates a new random token (32+ characters)
- **THEN** system stores the token in `panel_tokens` table
- **THEN** system redirects user to `/panel/token-display`

### Requirement: Display token to user
The system SHALL display the generated token on a dedicated page with copy functionality.

#### Scenario: Token display page
- **WHEN** user is redirected to `/panel/token-display`
- **THEN** system shows the token in a clearly visible format
- **THEN** system shows only the last 4 characters by default
- **THEN** system provides a "Reveal" button to show full token
- **THEN** system provides a "Copy" button to copy the token
- **THEN** system provides an "OK" button to acknowledge and proceed

### Requirement: Token acknowledgment
The system SHALL require explicit acknowledgment before granting access.

#### Scenario: User acknowledges token
- **WHEN** user clicks the "OK" button on token display page
- **THEN** system creates a session for the user
- **THEN** system redirects to `/panel/services`

#### Scenario: User closes browser without acknowledging
- **WHEN** user closes browser before clicking "OK"
- **THEN** token remains in database
- **THEN** revisiting `/panel/login` shows the same token again
