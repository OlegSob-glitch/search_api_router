package database

import (
	"database/sql"
	"time"

	"search-api-router/pkg/models"
)

// SessionRepository handles session-related database operations
type SessionRepository struct {
	db *sql.DB
}

// NewSessionRepository creates a new session repository
func NewSessionRepository(db *sql.DB) *SessionRepository {
	return &SessionRepository{db: db}
}

// Create inserts a new session
func (r *SessionRepository) Create(session *models.Session) error {
	query := `
		INSERT INTO panel_sessions (session_token, created_at, last_activity)
		VALUES (?, ?, ?)
	`
	result, err := r.db.Exec(query, session.SessionToken, session.CreatedAt, session.LastActivity)
	if err != nil {
		return err
	}

	id, err := result.LastInsertId()
	if err != nil {
		return err
	}
	session.ID = int(id)

	return nil
}

// GetByToken retrieves a session by its token
func (r *SessionRepository) GetByToken(sessionToken string) (*models.Session, error) {
	query := `
		SELECT id, session_token, created_at, last_activity
		FROM panel_sessions WHERE session_token = ?
	`
	session := &models.Session{}
	err := r.db.QueryRow(query, sessionToken).Scan(
		&session.ID,
		&session.SessionToken,
		&session.CreatedAt,
		&session.LastActivity,
	)
	if err != nil {
		return nil, err
	}
	return session, nil
}

// UpdateActivity updates the last activity timestamp
func (r *SessionRepository) UpdateActivity(sessionToken string) error {
	query := `UPDATE panel_sessions SET last_activity = ? WHERE session_token = ?`
	_, err := r.db.Exec(query, time.Now(), sessionToken)
	return err
}

// Delete removes a session by token
func (r *SessionRepository) Delete(sessionToken string) error {
	query := `DELETE FROM panel_sessions WHERE session_token = ?`
	_, err := r.db.Exec(query, sessionToken)
	return err
}

// Cleanup removes sessions older than the specified duration
func (r *SessionRepository) Cleanup(maxAge time.Duration) (int64, error) {
	cutoff := time.Now().Add(-maxAge)
	query := `DELETE FROM panel_sessions WHERE last_activity < ?`
	result, err := r.db.Exec(query, cutoff)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}
