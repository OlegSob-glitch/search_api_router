## Context

Current state:
- Panel authentication uses a simple token stored in SQLite (`panel_tokens` table)
- Token is generated asynchronously via goroutine on server start
- Login page (`/panel/login`) requires manual token entry
- Root URL `/` returns 404 (handled by SearXNG or similar)
- No session management - token is passed via header or query param

Constraints:
- SQLite database (no external session store)
- Go `html/template` for rendering
- Existing auth pattern uses bearer tokens
- Must maintain backward compatibility with existing tokens

## Goals / Non-Goals

**Goals:**
- First-time users see auto-generated token immediately on first visit
- Token display page with "OK" acknowledgment button
- 24-hour session timeout based on inactivity
- Root URL `/` redirects to `/panel/login`
- Seamless transition from token display to authenticated session

**Non-Goals:**
- Multi-user support
- Password-based authentication
- Token rotation or regeneration UI
- Remember me functionality

## Decisions

### 1. Session Storage: Cookie-based with DB validation

**Decision**: Use HTTP-only cookies for session tokens, validated against database.

**Rationale**: 
- Cookies are standard for web sessions
- HTTP-only prevents XSS attacks
- DB validation allows server-side session invalidation
- Alternative considered: Pure cookie-based (rejected - no server control)

**Implementation**:
- Generate UUID v4 session token
- Store in `panel_sessions` table with `created_at` and `last_activity`
- Set cookie with 24h max-age, HttpOnly, SameSite=Strict

### 2. First-Time Detection: Check panel_tokens count

**Decision**: Query `SELECT COUNT(*) FROM panel_tokens` on login page request.

**Rationale**:
- Simple, reliable check
- No additional state needed
- Alternative considered: Config flag (rejected - requires manual setup)

### 3. Token Display Flow: Separate page with acknowledgment

**Decision**: Create `/panel/token-display` page that shows token and requires acknowledgment.

**Rationale**:
- Clear separation of concerns
- User explicitly acknowledges receiving token
- Alternative considered: Modal on login page (rejected - more complex JS)

**Flow**:
1. GET `/panel/login` → no tokens exist → redirect to `/panel/token-display`
2. `/panel/token-display` shows token in copyable field with "OK" button
3. POST `/panel/token/acknowledge` → creates session, redirects to `/panel/services`

### 4. Session Timeout: 24-hour sliding window

**Decision**: Update `last_activity` on each authenticated request, invalidate if >24h old.

**Rationale**:
- Sliding window is user-friendly
- 24h balances security and convenience
- Alternative considered: Fixed 24h from creation (rejected - poor UX)

**Implementation**:
- Middleware checks session validity on `/panel/*` routes
- Update `last_activity = NOW()` on each valid request
- Background job or on-demand cleanup of expired sessions

### 5. Root Redirect: Simple HTTP 302

**Decision**: Add route handler for `/` that redirects to `/panel/login`.

**Rationale**:
- Simple, standard HTTP behavior
- Alternative considered: SPA-style routing (rejected - overkill)

## Risks / Trade-offs

| Risk | Mitigation |
|------|------------|
| Token displayed in browser history/URL | Use POST for token generation, display via page body only |
| Session fixation attack | Generate new session token on each login |
| Cookie theft via XSS | HttpOnly flag, Content-Security-Policy header |
| Database bloat from old sessions | Background cleanup job (existing pattern in codebase) |
| Concurrent token display | Use mutex or atomic check on token generation |

## Migration Plan

1. **Add database migration** for `panel_sessions` table
2. **Update auth.go**: Add session management methods
3. **Update panel.go**: Add session middleware, root redirect handler
4. **Create token-display.html** template
5. **Update login.html**: Add redirect logic for first-time users
6. **Update main.go**: Register new routes
7. **Test**: Verify flow with no existing tokens
8. **Backward compat**: Existing tokens continue to work

**Rollback**: Revert migration, restore previous code versions.

## Open Questions

- Should we show the token in a masked format with "reveal" button? (Decision: Show last 4 chars only, with reveal toggle)
- What happens if user closes browser before acknowledging? (Decision: Token persists, can revisit `/panel/token-display`)
- Should we allow multiple panel tokens? (Decision: Out of scope for now, but DB schema should support it)
