package database

import (
	"database/sql"
	"fmt"
)

// MigrateUp runs all database migrations
func MigrateUp(db *sql.DB) error {
	migrations := []string{
		// Tokens table for API key management
		`CREATE TABLE IF NOT EXISTS tokens (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			service TEXT NOT NULL CHECK(service IN ('tavily', 'exa', 'brave', 'context7')),
			token TEXT NOT NULL,
			monthly_limit INTEGER DEFAULT 1000,
			used_this_month INTEGER DEFAULT 0,
			last_used DATETIME,
			is_active BOOLEAN DEFAULT 1,
			health_status TEXT DEFAULT 'untested',
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP
		)`,

		// Cache table for storing search results
		`CREATE TABLE IF NOT EXISTS cache (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			url TEXT NOT NULL,
			header TEXT,
			snippet TEXT,
			content TEXT,
			source TEXT NOT NULL,
			exact_query TEXT,
			keywords TEXT,
			results_json TEXT,
			access_count INTEGER DEFAULT 0,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			expires_at DATETIME NOT NULL
		)`,

		// Index for keyword-based cache lookups
		`CREATE INDEX IF NOT EXISTS idx_cache_keywords ON cache(keywords)`,

		// Metrics table for tracking usage
		`CREATE TABLE IF NOT EXISTS metrics (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			timestamp DATETIME DEFAULT CURRENT_TIMESTAMP,
			service TEXT,
			token_id INTEGER,
			request_count INTEGER DEFAULT 0,
			cache_hit BOOLEAN DEFAULT 0,
			response_time_ms INTEGER,
			error TEXT
		)`,

		// Index for metrics queries
		`CREATE INDEX IF NOT EXISTS idx_metrics_timestamp ON metrics(timestamp)`,

		// Config table for application settings
		`CREATE TABLE IF NOT EXISTS config (
			key TEXT PRIMARY KEY,
			value TEXT
		)`,

		// Panel auth table for web panel authentication
		`CREATE TABLE IF NOT EXISTS panel_auth (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			token_hash TEXT NOT NULL UNIQUE,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP
		)`,

		// Panel sessions table for session-based authentication
		`CREATE TABLE IF NOT EXISTS panel_sessions (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			session_token TEXT NOT NULL UNIQUE,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			last_activity DATETIME DEFAULT CURRENT_TIMESTAMP
		)`,
	}

	for i, migration := range migrations {
		_, err := db.Exec(migration)
		if err != nil {
			return fmt.Errorf("migration %d failed: %w", i+1, err)
		}
	}

	// Ensure health_status column exists and has proper values for older databases
	// Try to add column if it doesn't exist
	if _, err := db.Exec("ALTER TABLE tokens ADD COLUMN health_status TEXT DEFAULT 'untested'"); err == nil {
		// Column added successfully
	}

	// Update any NULL values to 'untested'
	if _, err := db.Exec("UPDATE tokens SET health_status = 'untested' WHERE health_status IS NULL"); err != nil {
		return fmt.Errorf("failed to set default health status: %w", err)
	}

	// Add exact_query column to cache table for hybrid caching (exact match + keyword match)
	if _, err := db.Exec("ALTER TABLE cache ADD COLUMN exact_query TEXT"); err == nil {
		// Column added successfully
	}

	// Create index for exact query match if it doesn't exist
	if _, err := db.Exec("CREATE INDEX IF NOT EXISTS idx_cache_exact_query ON cache(exact_query, source)"); err == nil {
		// Index created successfully
	}

	// Add results_json column to cache table for storing all search results
	if _, err := db.Exec("ALTER TABLE cache ADD COLUMN results_json TEXT"); err == nil {
		// Column added successfully
	}

	return nil
}

// MigrateDown drops all tables (for development/reset purposes)
func MigrateDown(db *sql.DB) error {
	tables := []string{"tokens", "cache", "metrics", "config", "panel_auth", "panel_sessions"}

	for _, table := range tables {
		_, err := db.Exec(fmt.Sprintf("DROP TABLE IF EXISTS %s", table))
		if err != nil {
			return fmt.Errorf("failed to drop table %s: %w", table, err)
		}
	}

	return nil
}
