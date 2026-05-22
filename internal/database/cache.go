package database

import (
	"database/sql"
	"strings"
	"time"

	"search-api-router/pkg/models"
)

// CacheRepository handles cache-related database operations
type CacheRepository struct {
	db *sql.DB
}

// NewCacheRepository creates a new cache repository
func NewCacheRepository(db *sql.DB) *CacheRepository {
	return &CacheRepository{db: db}
}

// Create inserts a new cache entry
func (r *CacheRepository) Create(entry *models.CacheEntry) error {
	var exactQuery sql.NullString
	if entry.ExactQuery != nil {
		exactQuery = sql.NullString{String: *entry.ExactQuery, Valid: true}
	}
	var resultsJSON sql.NullString
	if entry.ResultsJSON != nil {
		resultsJSON = sql.NullString{String: *entry.ResultsJSON, Valid: true}
	}
	query := `
		INSERT INTO cache (url, header, snippet, content, source, exact_query, keywords, results_json, access_count, expires_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`
	result, err := r.db.Exec(query, entry.URL, entry.Header, entry.Snippet, entry.Content, entry.Source, exactQuery, entry.Keywords, resultsJSON, entry.AccessCount, entry.ExpiresAt)
	if err != nil {
		return err
	}

	id, err := result.LastInsertId()
	if err != nil {
		return err
	}
	entry.ID = int(id)

	return nil
}

// GetByID retrieves a cache entry by ID
func (r *CacheRepository) GetByID(id int) (*models.CacheEntry, error) {
	query := `
		SELECT id, url, header, snippet, content, source, exact_query, keywords, results_json, access_count, created_at, expires_at
		FROM cache WHERE id = ?
	`
	entry := &models.CacheEntry{}
	var exactQuery sql.NullString
	var resultsJSON sql.NullString
	err := r.db.QueryRow(query, id).Scan(
		&entry.ID,
		&entry.URL,
		&entry.Header,
		&entry.Snippet,
		&entry.Content,
		&entry.Source,
		&exactQuery,
		&entry.Keywords,
		&resultsJSON,
		&entry.AccessCount,
		&entry.CreatedAt,
		&entry.ExpiresAt,
	)
	if err != nil {
		return nil, err
	}
	if exactQuery.Valid {
		entry.ExactQuery = &exactQuery.String
	}
	if resultsJSON.Valid {
		entry.ResultsJSON = &resultsJSON.String
	}
	return entry, nil
}

// GetByExactQuery retrieves a cache entry by exact query match
func (r *CacheRepository) GetByExactQuery(query, source string) (*models.CacheEntry, error) {
	querySQL := `
		SELECT id, url, header, snippet, content, source, exact_query, keywords, results_json, access_count, created_at, expires_at
		FROM cache
		WHERE exact_query = ? AND source = ? AND expires_at > ?
		ORDER BY access_count DESC
		LIMIT 1
	`
	entry := &models.CacheEntry{}
	var exactQuery sql.NullString
	var resultsJSON sql.NullString
	err := r.db.QueryRow(querySQL, query, source, time.Now()).Scan(
		&entry.ID,
		&entry.URL,
		&entry.Header,
		&entry.Snippet,
		&entry.Content,
		&entry.Source,
		&exactQuery,
		&entry.Keywords,
		&resultsJSON,
		&entry.AccessCount,
		&entry.CreatedAt,
		&entry.ExpiresAt,
	)
	if err != nil {
		return nil, err
	}
	if exactQuery.Valid {
		entry.ExactQuery = &exactQuery.String
	}
	if resultsJSON.Valid {
		entry.ResultsJSON = &resultsJSON.String
	}
	return entry, nil
}

// allKeywordsMatch checks if ALL provided keywords are present in the cached keywords string
func allKeywordsMatch(cachedKeywords string, keywords []string) bool {
	for _, kw := range keywords {
		if !strings.Contains(cachedKeywords, kw) {
			return false
		}
	}
	return true
}

// GetByKeywords retrieves cache entries matching ALL of the provided keywords
func (r *CacheRepository) GetByKeywords(keywords []string) ([]*models.CacheEntry, error) {
	if len(keywords) == 0 {
		return nil, nil
	}

	// Use the first keyword to find candidate entries
	query := `
		SELECT id, url, header, snippet, content, source, exact_query, keywords, results_json, access_count, created_at, expires_at
		FROM cache
		WHERE keywords LIKE ?
		ORDER BY access_count DESC
		LIMIT 50
	`

	pattern := "%" + keywords[0] + "%"
	rows, err := r.db.Query(query, pattern)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var entries []*models.CacheEntry
	for rows.Next() {
		entry := &models.CacheEntry{}
		var exactQuery sql.NullString
		var resultsJSON sql.NullString
		err := rows.Scan(
			&entry.ID,
			&entry.URL,
			&entry.Header,
			&entry.Snippet,
			&entry.Content,
			&entry.Source,
			&exactQuery,
			&entry.Keywords,
			&resultsJSON,
			&entry.AccessCount,
			&entry.CreatedAt,
			&entry.ExpiresAt,
		)
		if err != nil {
			return nil, err
		}
		if exactQuery.Valid {
			entry.ExactQuery = &exactQuery.String
		}
		if resultsJSON.Valid {
			entry.ResultsJSON = &resultsJSON.String
		}

		// Skip expired entries
		if entry.IsExpired() {
			continue
		}

		// Require ALL keywords to match, not just the first one
		if !allKeywordsMatch(entry.Keywords, keywords) {
			continue
		}

		entries = append(entries, entry)
	}

	return entries, nil
}

// GetAll retrieves all non-expired cache entries
func (r *CacheRepository) GetAll() ([]*models.CacheEntry, error) {
	query := `
		SELECT id, url, header, snippet, content, source, exact_query, keywords, results_json, access_count, created_at, expires_at
		FROM cache
		WHERE expires_at > ?
		ORDER BY access_count DESC
	`
	rows, err := r.db.Query(query, time.Now())
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var entries []*models.CacheEntry
	for rows.Next() {
		entry := &models.CacheEntry{}
		var exactQuery sql.NullString
		var resultsJSON sql.NullString
		err := rows.Scan(
			&entry.ID,
			&entry.URL,
			&entry.Header,
			&entry.Snippet,
			&entry.Content,
			&entry.Source,
			&exactQuery,
			&entry.Keywords,
			&resultsJSON,
			&entry.AccessCount,
			&entry.CreatedAt,
			&entry.ExpiresAt,
		)
		if err != nil {
			return nil, err
		}
		if exactQuery.Valid {
			entry.ExactQuery = &exactQuery.String
		}
		if resultsJSON.Valid {
			entry.ResultsJSON = &resultsJSON.String
		}
		entries = append(entries, entry)
	}
	return entries, rows.Err()
}

// UpdateAccessCount increments the access count for an entry
func (r *CacheRepository) UpdateAccessCount(id int) error {
	query := `UPDATE cache SET access_count = access_count + 1 WHERE id = ?`
	_, err := r.db.Exec(query, id)
	return err
}

// UpdateAccessCountAndExpires increments the access count and updates the expiry date
func (r *CacheRepository) UpdateAccessCountAndExpires(id int, expiresAt time.Time) error {
	query := `UPDATE cache SET access_count = access_count + 1, expires_at = ? WHERE id = ?`
	_, err := r.db.Exec(query, expiresAt, id)
	return err
}

// Delete removes a cache entry
func (r *CacheRepository) Delete(id int) error {
	query := `DELETE FROM cache WHERE id = ?`
	_, err := r.db.Exec(query, id)
	return err
}

// CleanupExpired removes all expired cache entries
func (r *CacheRepository) CleanupExpired() (int64, error) {
	query := `DELETE FROM cache WHERE expires_at < ?`
	result, err := r.db.Exec(query, time.Now())
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

// Count returns the total number of cache entries
func (r *CacheRepository) Count() (int64, error) {
	query := `SELECT COUNT(*) FROM cache WHERE expires_at > ?`
	var count int64
	err := r.db.QueryRow(query, time.Now()).Scan(&count)
	return count, err
}
