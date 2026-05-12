package panel

import (
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"search-api-router/internal/database"
	"search-api-router/pkg/models"
)

// SessionDuration is the session timeout (24 hours)
const SessionDuration = 24 * time.Hour

// LoginRateLimit is the max login attempts per window per IP
const LoginRateLimit = 5

// LoginRateWindow is the time window for login rate limiting
const LoginRateWindow = 1 * time.Minute

// loginAttempt tracks a single login attempt
type loginAttempt struct {
	timestamp time.Time
}

// loginRateLimiter tracks login attempts per IP
type loginRateLimiter struct {
	mu       sync.Mutex
	attempts map[string][]loginAttempt
}

func newLoginRateLimiter() *loginRateLimiter {
	return &loginRateLimiter{
		attempts: make(map[string][]loginAttempt),
	}
}

// isAllowed checks if an IP can make a login attempt
func (l *loginRateLimiter) isAllowed(ip string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := time.Now()
	windowStart := now.Add(-LoginRateWindow)

	// Clean old attempts
	attempts := l.attempts[ip]
	valid := make([]loginAttempt, 0)
	for _, a := range attempts {
		if a.timestamp.After(windowStart) {
			valid = append(valid, a)
		}
	}

	// Check limit
	if len(valid) >= LoginRateLimit {
		l.attempts[ip] = valid
		return false
	}

	// Record attempt
	valid = append(valid, loginAttempt{timestamp: now})
	l.attempts[ip] = valid
	return true
}

// AuthService handles panel authentication
type AuthService struct {
	db          *sql.DB
	sessionRepo *database.SessionRepository
	rateLimiter *loginRateLimiter
}

// NewAuthService creates a new auth service
func NewAuthService(db *sql.DB) *AuthService {
	return &AuthService{
		db:          db,
		sessionRepo: database.NewSessionRepository(db),
		rateLimiter: newLoginRateLimiter(),
	}
}

// CheckRateLimit checks if the IP is allowed to attempt login
// Returns true if allowed, false if rate limited
func (a *AuthService) CheckRateLimit(r *http.Request) bool {
	// Extract IP from request
	ip := r.RemoteAddr
	// Handle X-Forwarded-For / X-Real-IP headers (for Docker/proxy)
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		ip = strings.Split(xff, ",")[0]
		ip = strings.TrimSpace(ip)
	} else if xri := r.Header.Get("X-Real-IP"); xri != "" {
		ip = strings.TrimSpace(xri)
	}
	// Strip port from ip:port
	if host, _, err := net.SplitHostPort(ip); err == nil {
		ip = host
	}
	return a.rateLimiter.isAllowed(ip)
}

// GenerateToken generates a new panel auth token
func (a *AuthService) GenerateToken() (string, error) {
	// Check if token already exists
	var count int
	err := a.db.QueryRow("SELECT COUNT(*) FROM panel_auth").Scan(&count)
	if err != nil {
		return "", err
	}

	if count > 0 {
		// Return existing token hash (for reference)
		var hash string
		err := a.db.QueryRow("SELECT token_hash FROM panel_auth LIMIT 1").Scan(&hash)
		if err != nil {
			return "", err
		}
		return hash, nil
	}

	// Generate new token
	token := make([]byte, 32)
	if _, err := rand.Read(token); err != nil {
		return "", err
	}

	// Hash the token
	hash := sha256.Sum256(token)
	hashStr := hex.EncodeToString(hash[:])

	// Store in database
	_, err = a.db.Exec("INSERT INTO panel_auth (token_hash) VALUES (?)", hashStr)
	if err != nil {
		return "", err
	}

	// Return the raw token (not the hash) for first-time setup
	return hex.EncodeToString(token), nil
}

// GenerateRawToken generates a token without saving it (for display purposes)
func (a *AuthService) GenerateRawToken() (string, error) {
	token := make([]byte, 32)
	if _, err := rand.Read(token); err != nil {
		return "", err
	}
	return hex.EncodeToString(token), nil
}

// SaveToken hashes and saves a token to the database
func (a *AuthService) SaveToken(token string) error {
	tokenBytes, err := hex.DecodeString(token)
	if err != nil {
		return err
	}
	hash := sha256.Sum256(tokenBytes)
	hashStr := hex.EncodeToString(hash[:])
	_, err = a.db.Exec("INSERT INTO panel_auth (token_hash) VALUES (?)", hashStr)
	return err
}

// ValidateToken validates a panel auth token
func (a *AuthService) ValidateToken(token string) bool {
	if token == "" {
		return false
	}

	// Decode the hex token back to bytes
	tokenBytes, err := hex.DecodeString(token)
	if err != nil {
		return false
	}

	// Hash the token bytes (same as in GenerateToken)
	hash := sha256.Sum256(tokenBytes)
	hashStr := hex.EncodeToString(hash[:])

	// Check against stored hash
	var count int
	err = a.db.QueryRow("SELECT COUNT(*) FROM panel_auth WHERE token_hash = ?", hashStr).Scan(&count)
	if err != nil {
		return false
	}

	return count > 0
}

// AuthMiddleware creates HTTP middleware for authentication
func (a *AuthService) AuthMiddleware(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Get token from header or query param
		token := r.Header.Get("Authorization")
		if token == "" {
			token = r.URL.Query().Get("token")
		}

		// Remove "Bearer " prefix if present
		token = strings.TrimPrefix(token, "Bearer ")

		if !a.ValidateToken(token) {
			http.Redirect(w, r, "/panel/login", http.StatusSeeOther)
			return
		}

		next(w, r)
	}
}

// CreateSession creates a new session for a validated token
func (a *AuthService) CreateSession(token string) (*models.Session, error) {
	// Generate session token (UUID-like)
	sessionToken := make([]byte, 32)
	if _, err := rand.Read(sessionToken); err != nil {
		return nil, err
	}

	now := time.Now()
	session := &models.Session{
		SessionToken: hex.EncodeToString(sessionToken),
		CreatedAt:    now,
		LastActivity: now,
	}

	if err := a.sessionRepo.Create(session); err != nil {
		return nil, err
	}

	return session, nil
}

// ValidateSession validates a session cookie and returns the session
func (a *AuthService) ValidateSession(cookie *http.Cookie) (*models.Session, error) {
	if cookie == nil || cookie.Value == "" {
		return nil, nil
	}

	session, err := a.sessionRepo.GetByToken(cookie.Value)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}

	// Check if session has expired (24h sliding window)
	if time.Since(session.LastActivity) > SessionDuration {
		// Delete expired session
		_ = a.sessionRepo.Delete(cookie.Value)
		return nil, nil
	}

	return session, nil
}

// UpdateSessionActivity updates the last activity timestamp
func (a *AuthService) UpdateSessionActivity(sessionToken string) error {
	return a.sessionRepo.UpdateActivity(sessionToken)
}

// DeleteSession removes a session by token
func (a *AuthService) DeleteSession(sessionToken string) error {
	return a.sessionRepo.Delete(sessionToken)
}

// CountTokens returns the number of panel tokens in the database
func (a *AuthService) CountTokens() (int, error) {
	var count int
	err := a.db.QueryRow("SELECT COUNT(*) FROM panel_auth").Scan(&count)
	return count, err
}

// CleanupExpiredSessions removes sessions older than SessionDuration
func (a *AuthService) CleanupExpiredSessions() (int64, error) {
	return a.sessionRepo.Cleanup(SessionDuration)
}

// GetTokenInfo returns information about the panel token
func (a *AuthService) GetTokenInfo() (*TokenInfo, error) {
	var info TokenInfo

	err := a.db.QueryRow(`
		SELECT id, created_at FROM panel_auth LIMIT 1
	`).Scan(&info.ID, &info.CreatedAt)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}

	return &info, nil
}

// TokenInfo contains information about the panel token
type TokenInfo struct {
	ID        int
	CreatedAt time.Time
}
