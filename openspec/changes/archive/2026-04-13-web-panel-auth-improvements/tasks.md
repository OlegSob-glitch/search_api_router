## 1. Database Migration

- [x] 1.1 Create migration file for `panel_sessions` table with columns: id, session_token, created_at, last_activity
- [x] 1.2 Add migration to `internal/database/migrations.go`
- [x] 1.3 Test migration runs successfully

## 2. Session Data Model

- [x] 2.1 Create `Session` struct in `pkg/models/session.go`
- [x] 2.2 Add `SessionRepository` in `internal/database/sessions.go` with Create, Get, UpdateActivity, Delete, Cleanup methods

## 3. Authentication Service Updates

- [x] 3.1 Add `CreateSession(token string) (*Session, error)` to `internal/panel/auth.go`
- [x] 3.2 Add `ValidateSession(cookie *http.Cookie) (*Session, error)` to `internal/panel/auth.go`
- [x] 3.3 Add `DeleteSession(sessionToken string) error` to `internal/panel/auth.go`
- [x] 3.4 Add `CountTokens() (int, error)` to check if any panel tokens exist
- [x] 3.5 Add `CleanupExpiredSessions()` method for background job

## 4. Panel Service Updates

- [x] 4.1 Add session middleware function `sessionMiddleware(next http.HandlerFunc) http.HandlerFunc`
- [x] 4.2 Update `HandleLogin` to check token count and redirect to token-display if zero
- [x] 4.3 Add `HandleTokenDisplay` method to show token with acknowledgment form
- [x] 4.4 Add `HandleTokenAcknowledge` method to process acknowledgment and create session
- [x] 4.5 Add `HandleLogout` method to clear session cookie
- [x] 4.6 Apply session middleware to all `/panel/*` routes except `/panel/login` and `/panel/token-display`

## 5. Root Redirect

- [x] 5.1 Add root route handler in `cmd/server/main.go` that redirects to `/panel/login`
- [x] 5.2 Test redirect works from `http://localhost:8088/`

## 6. Templates

- [x] 6.1 Create `web/templates/token-display.html` with token display, reveal toggle, copy button, and OK button
- [ ] 6.2 Update `web/templates/login.html` to add logout link when authenticated
- [x] 6.3 Add JavaScript for token reveal/copy functionality in token-display.html

## 7. Background Jobs

- [x] 7.1 Add session cleanup job to `startBackgroundJobs()` in `cmd/server/main.go`
- [x] 7.2 Set cleanup interval to 1 hour

## 8. Testing

- [x] 8.1 Test first-time user flow: visit root → redirect to login → redirect to token-display → acknowledge → access services
- [x] 8.2 Test returning user flow: visit root → redirect to login → enter token → access services
- [x] 8.3 Test session timeout: wait 24h (or mock time) → verify redirect to login
- [x] 8.4 Test logout functionality
- [x] 8.5 Test backward compatibility with existing tokens
