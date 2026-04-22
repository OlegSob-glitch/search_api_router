package database

import (
	"database/sql"
	"fmt"
	"log"
	"time"

	"search-api-router/pkg/models"
)

// TokenRepository handles token-related database operations
type TokenRepository struct {
	db *sql.DB
}

// NewTokenRepository creates a new token repository
func NewTokenRepository(db *sql.DB) *TokenRepository {
	return &TokenRepository{db: db}
}

// Create inserts a new token
func (r *TokenRepository) Create(token *models.Token) error {
	query := `
		INSERT INTO tokens (service, token, monthly_limit, used_this_month, is_active, health_status)
		VALUES (?, ?, ?, ?, ?, ?)
	`
	result, err := r.db.Exec(query, token.Service, token.Token, token.MonthlyLimit, token.UsedThisMonth, token.IsActive, token.HealthStatus)
	if err != nil {
		return err
	}

	id, err := result.LastInsertId()
	if err != nil {
		return err
	}
	token.ID = int(id)

	return nil
}

// GetByID retrieves a token by ID
func (r *TokenRepository) GetByID(id int) (*models.Token, error) {
	query := `
		SELECT id, service, token, monthly_limit, used_this_month, last_used, is_active, health_status, created_at
		FROM tokens WHERE id = ?
	`
	token := &models.Token{}
	err := r.db.QueryRow(query, id).Scan(
		&token.ID,
		&token.Service,
		&token.Token,
		&token.MonthlyLimit,
		&token.UsedThisMonth,
		&token.LastUsed,
		&token.IsActive,
		&token.HealthStatus,
		&token.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	return token, nil
}

// GetByService retrieves all tokens for a service
func (r *TokenRepository) GetByService(service string) ([]*models.Token, error) {
	query := `
		SELECT id, service, token, monthly_limit, used_this_month, last_used, is_active, health_status, created_at
		FROM tokens WHERE service = ? AND is_active = 1
	`
	rows, err := r.db.Query(query, service)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var tokens []*models.Token
	for rows.Next() {
		token := &models.Token{}
		err := rows.Scan(
			&token.ID,
			&token.Service,
			&token.Token,
			&token.MonthlyLimit,
			&token.UsedThisMonth,
			&token.LastUsed,
			&token.IsActive,
			&token.HealthStatus,
			&token.CreatedAt,
		)
		if err != nil {
			return nil, err
		}
		tokens = append(tokens, token)
	}
	return tokens, rows.Err()
}

// GetAll retrieves all tokens
func (r *TokenRepository) GetAll() ([]*models.Token, error) {
	query := `
		SELECT id, service, token, monthly_limit, used_this_month, last_used, is_active, health_status, created_at
		FROM tokens
	`
	rows, err := r.db.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var tokens []*models.Token
	for rows.Next() {
		token := &models.Token{}
		err := rows.Scan(
			&token.ID,
			&token.Service,
			&token.Token,
			&token.MonthlyLimit,
			&token.UsedThisMonth,
			&token.LastUsed,
			&token.IsActive,
			&token.HealthStatus,
			&token.CreatedAt,
		)
		if err != nil {
			return nil, err
		}
		tokens = append(tokens, token)
	}
	return tokens, rows.Err()
}

// GetWithMostQuota retrieves the active token with the most remaining quota for a service
// DEPRECATED: Use SelectAndIncrementToken for atomic operations
func (r *TokenRepository) GetWithMostQuota(service string) (*models.Token, error) {
	query := `
		SELECT id, service, token, monthly_limit, used_this_month, last_used, is_active, health_status, created_at
		FROM tokens
		WHERE service = ? AND is_active = 1
		ORDER BY (monthly_limit - used_this_month) DESC
		LIMIT 1
	`
	token := &models.Token{}
	err := r.db.QueryRow(query, service).Scan(
		&token.ID,
		&token.Service,
		&token.Token,
		&token.MonthlyLimit,
		&token.UsedThisMonth,
		&token.LastUsed,
		&token.IsActive,
		&token.HealthStatus,
		&token.CreatedAt,
	)
	if err != nil {
		return nil, err
	}

	// Log token selection for debugging race conditions
	remainingQuota := token.MonthlyLimit - token.UsedThisMonth
	log.Printf("[TOKEN-SELECT] service=%s token_id=%d quota_remaining=%d used=%d limit=%d timestamp=%s",
		service, token.ID, remainingQuota, token.UsedThisMonth, token.MonthlyLimit, time.Now().Format("15:04:05.000"))

	return token, nil
}

// SelectAndIncrementToken atomically selects the token with most remaining quota and increments its usage
// This method uses a database transaction to prevent race conditions in parallel requests
// Note: The database connection must be opened with _txlock=immediate for proper SQLite locking
func (r *TokenRepository) SelectAndIncrementToken(service string) (*models.Token, error) {
	// Start a transaction - with _txlock=immediate, SQLite acquires a write lock immediately
	tx, err := r.db.Begin()
	if err != nil {
		return nil, fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback()

	// Select the token with most remaining quota
	query := `
		SELECT id, service, token, monthly_limit, used_this_month, last_used, is_active, health_status, created_at
		FROM tokens
		WHERE service = ? AND is_active = 1
		ORDER BY (monthly_limit - used_this_month) DESC
		LIMIT 1
	`
	token := &models.Token{}
	err = tx.QueryRow(query, service).Scan(
		&token.ID,
		&token.Service,
		&token.Token,
		&token.MonthlyLimit,
		&token.UsedThisMonth,
		&token.LastUsed,
		&token.IsActive,
		&token.HealthStatus,
		&token.CreatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to select token: %w", err)
	}

	// Check if token is exhausted before incrementing
	if token.IsExhausted() {
		return nil, fmt.Errorf("token exhausted: monthly_limit=%d used=%d", token.MonthlyLimit, token.UsedThisMonth)
	}

	// Increment usage atomically within the transaction
	updateQuery := `
		UPDATE tokens
		SET used_this_month = used_this_month + 1, last_used = ?
		WHERE id = ?
	`
	_, err = tx.Exec(updateQuery, time.Now(), token.ID)
	if err != nil {
		return nil, fmt.Errorf("failed to update token usage: %w", err)
	}

	// Update the local token object with the new usage count
	token.UsedThisMonth++

	// Commit the transaction
	err = tx.Commit()
	if err != nil {
		return nil, fmt.Errorf("failed to commit transaction: %w", err)
	}

	// Log the atomic operation
	remainingQuota := token.MonthlyLimit - token.UsedThisMonth
	log.Printf("[TOKEN-ATOMIC] service=%s token_id=%d quota_after=%d used=%d limit=%d timestamp=%s",
		service, token.ID, remainingQuota, token.UsedThisMonth, token.MonthlyLimit, time.Now().Format("15:04:05.000"))

	return token, nil
}

// Update modifies an existing token
func (r *TokenRepository) Update(token *models.Token) error {
	query := `
		UPDATE tokens
		SET service = ?, token = ?, monthly_limit = ?, used_this_month = ?, last_used = ?, is_active = ?, health_status = ?
		WHERE id = ?
	`
	_, err := r.db.Exec(query, token.Service, token.Token, token.MonthlyLimit, token.UsedThisMonth, token.LastUsed, token.IsActive, token.HealthStatus, token.ID)
	return err
}

// UpdateUsage increments the used_this_month counter for a token
func (r *TokenRepository) UpdateUsage(id int, increment int) error {
	query := `
		UPDATE tokens
		SET used_this_month = used_this_month + ?, last_used = ?
		WHERE id = ?
	`
	result, err := r.db.Exec(query, increment, time.Now(), id)
	if err != nil {
		return err
	}

	// Log usage update for debugging race conditions
	rowsAffected, _ := result.RowsAffected()
	log.Printf("[TOKEN-UPDATE] token_id=%d increment=%d rows_affected=%d timestamp=%s",
		id, increment, rowsAffected, time.Now().Format("15:04:05.000"))

	return nil
}

// Delete removes a token (soft delete by setting is_active to false)
func (r *TokenRepository) Delete(id int) error {
	query := `UPDATE tokens SET is_active = 0 WHERE id = ?`
	_, err := r.db.Exec(query, id)
	return err
}

// HardDelete permanently removes a token from the database
func (r *TokenRepository) HardDelete(id int) error {
	query := `DELETE FROM tokens WHERE id = ?`
	_, err := r.db.Exec(query, id)
	return err
}

// ResetMonthlyUsage resets the used_this_month counter for all tokens
func (r *TokenRepository) ResetMonthlyUsage() error {
	query := `UPDATE tokens SET used_this_month = 0`
	_, err := r.db.Exec(query)
	return err
}

// UpdateTokenHealthStatus updates the health status of a token
func (r *TokenRepository) UpdateTokenHealthStatus(id int, status string, retryAfter int) error {
	query := `UPDATE tokens SET health_status = ? WHERE id = ?`
	_, err := r.db.Exec(query, status, id)
	return err
}

// IncrementFailureCount increments the failure count for a token
func (r *TokenRepository) IncrementFailureCount(id int) error {
	query := `UPDATE tokens SET failure_count = failure_count + 1, last_failure_at = ? WHERE id = ?`
	_, err := r.db.Exec(query, time.Now(), id)
	return err
}

// ResetFailureCount resets the failure count for a token
func (r *TokenRepository) ResetFailureCount(id int) error {
	query := `UPDATE tokens SET failure_count = 0, last_failure_at = NULL WHERE id = ?`
	_, err := r.db.Exec(query, id)
	return err
}

// DecrementFailureCount decrements the failure count for a token (decay mechanism)
func (r *TokenRepository) DecrementFailureCount(id int) error {
	query := `UPDATE tokens SET failure_count = MAX(0, failure_count - 1) WHERE id = ?`
	_, err := r.db.Exec(query, id)
	return err
}

// SyncTokenCounter synchronizes the token counter to a specific value (used on quota exceeded)
func (r *TokenRepository) SyncTokenCounter(id int, monthlyLimit int) error {
	query := `UPDATE tokens SET used_this_month = ? WHERE id = ?`
	_, err := r.db.Exec(query, monthlyLimit, id)
	return err
}

// GetTokensNeedingRecovery returns tokens with free_limit_out status that need recovery check
func (r *TokenRepository) GetTokensNeedingRecovery(service string, intervalHours int) ([]*models.Token, error) {
	query := `
		SELECT id, service, token, monthly_limit, used_this_month, last_used, is_active, health_status, created_at, last_recovery_check, failure_count, last_failure_at
		FROM tokens
		WHERE service = ? AND health_status = 'free_limit_out' AND is_active = 1
		AND (last_recovery_check IS NULL OR last_recovery_check < datetime('now', '-' || ? || ' hours'))
	`
	rows, err := r.db.Query(query, service, intervalHours)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var tokens []*models.Token
	for rows.Next() {
		token := &models.Token{}
		err := rows.Scan(
			&token.ID,
			&token.Service,
			&token.Token,
			&token.MonthlyLimit,
			&token.UsedThisMonth,
			&token.LastUsed,
			&token.IsActive,
			&token.HealthStatus,
			&token.CreatedAt,
			&token.LastRecoveryCheck,
			&token.FailureCount,
			&token.LastFailureAt,
		)
		if err != nil {
			return nil, err
		}
		tokens = append(tokens, token)
	}
	return tokens, rows.Err()
}

// UpdateLastRecoveryCheck updates the last_recovery_check timestamp for a token
func (r *TokenRepository) UpdateLastRecoveryCheck(id int) error {
	query := `UPDATE tokens SET last_recovery_check = ? WHERE id = ?`
	_, err := r.db.Exec(query, time.Now(), id)
	return err
}

// IsDeprioritized checks if a token should be deprioritized due to repeated failures
func (r *TokenRepository) IsDeprioritized(id int) (bool, error) {
	query := `
		SELECT failure_count, last_failure_at
		FROM tokens WHERE id = ?
	`
	var failureCount int
	var lastFailureAt *time.Time
	err := r.db.QueryRow(query, id).Scan(&failureCount, &lastFailureAt)
	if err != nil {
		return false, err
	}

	// Deprioritize if failure_count >= 3 AND last_failure_at < 5 minutes ago
	if failureCount >= 3 && lastFailureAt != nil {
		if time.Since(*lastFailureAt) < 5*time.Minute {
			return true, nil
		}
	}
	return false, nil
}
