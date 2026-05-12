## Why

The current web panel requires manual token generation and has no automatic onboarding flow for first-time users. Users must generate a token via background goroutine, then manually access the login page. This creates a poor first-time user experience and the panel is not accessible from the root URL.

## What Changes

- **Auto-generate and display access token** on first visit when no users/tokens exist
- **Show token with "OK" button** - user must click OK to acknowledge and proceed to login
- **Session timeout** - 24-hour session lifetime with inactivity-based expiration
- **Root URL redirect** - accessing `http://ip:port/` automatically redirects to `/panel/login`
- **Smart login flow** - if tokens exist, show login form; if no tokens, show auto-generated token

## Capabilities

### New Capabilities
- `web-panel-initial-auth`: First-time user onboarding with automatic token generation and display
- `web-panel-session-management`: Session-based authentication with 24-hour inactivity timeout
- `web-panel-root-redirect`: Root URL routing to panel login page

### Modified Capabilities
- `panel-authentication`: Adding initial token display flow and session timeout logic

## Impact

- **Code**: `internal/panel/auth.go`, `internal/panel/panel.go`, `cmd/server/main.go`
- **Templates**: `web/templates/login.html`, new `web/templates/token-display.html`
- **Database**: Session tracking table or extended panel_tokens table
- **API**: New endpoint for token acknowledgment (`POST /panel/token/acknowledge`)
- **Behavior**: Root path `/` now redirects to panel instead of returning 404
