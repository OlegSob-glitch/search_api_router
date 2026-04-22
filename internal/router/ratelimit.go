package router

import (
	"database/sql"
	"sync"
	"time"
)

// ServiceRateLimit represents rate limit configuration for a service
type ServiceRateLimit struct {
	RequestsPerSecond          float64
	RequestsPerMonth           int
	BurstSize                  int
	RecoveryCheckIntervalHours int
}

// DefaultServiceRateLimits contains default rate limit values for each service
var DefaultServiceRateLimits = map[string]ServiceRateLimit{
	"brave":    {RequestsPerSecond: 10, RequestsPerMonth: 1000, BurstSize: 10, RecoveryCheckIntervalHours: 24},
	"tavily":   {RequestsPerSecond: 3, RequestsPerMonth: 1000, BurstSize: 3, RecoveryCheckIntervalHours: 24},
	"exa":      {RequestsPerSecond: 10, RequestsPerMonth: 1000, BurstSize: 10, RecoveryCheckIntervalHours: 24},
	"context7": {RequestsPerSecond: 5, RequestsPerMonth: 1000, BurstSize: 5, RecoveryCheckIntervalHours: 24},
}

// ServiceConfig represents a service configuration record from the database
type ServiceConfig struct {
	ID                         int
	Service                    string
	RequestsPerSecond          float64
	RequestsPerMonth           int
	BurstSize                  int
	RecoveryCheckIntervalHours int
	UpdatedAt                  *time.Time
}

// ServiceConfigRepository handles service configuration database operations
type ServiceConfigRepository struct {
	db *sql.DB
}

// NewServiceConfigRepository creates a new service config repository
func NewServiceConfigRepository(db *sql.DB) *ServiceConfigRepository {
	return &ServiceConfigRepository{db: db}
}

// GetServiceConfig retrieves configuration for a service from database, falling back to defaults
func (r *ServiceConfigRepository) GetServiceConfig(service string) ServiceRateLimit {
	query := `
		SELECT requests_per_second, requests_per_month, burst_size, recovery_check_interval_hours
		FROM service_config
		WHERE service = ?
	`
	var config ServiceRateLimit
	err := r.db.QueryRow(query, service).Scan(
		&config.RequestsPerSecond,
		&config.RequestsPerMonth,
		&config.BurstSize,
		&config.RecoveryCheckIntervalHours,
	)
	if err != nil {
		// Fall back to default values
		if defaultConfig, ok := DefaultServiceRateLimits[service]; ok {
			return defaultConfig
		}
		// Return a sensible default if service not found
		return ServiceRateLimit{
			RequestsPerSecond:          10,
			RequestsPerMonth:           1000,
			BurstSize:                  10,
			RecoveryCheckIntervalHours: 24,
		}
	}
	return config
}

// UpdateServiceConfig updates or inserts service configuration
func (r *ServiceConfigRepository) UpdateServiceConfig(service string, config ServiceRateLimit) error {
	query := `
		INSERT INTO service_config (service, requests_per_second, requests_per_month, burst_size, recovery_check_interval_hours, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(service) DO UPDATE SET
			requests_per_second = excluded.requests_per_second,
			requests_per_month = excluded.requests_per_month,
			burst_size = excluded.burst_size,
			recovery_check_interval_hours = excluded.recovery_check_interval_hours,
			updated_at = excluded.updated_at
	`
	_, err := r.db.Exec(query, service, config.RequestsPerSecond, config.RequestsPerMonth, config.BurstSize, config.RecoveryCheckIntervalHours, time.Now())
	return err
}

// GetAllServiceConfigs retrieves all service configurations
func (r *ServiceConfigRepository) GetAllServiceConfigs() ([]ServiceConfig, error) {
	query := `
		SELECT id, service, requests_per_second, requests_per_month, burst_size, recovery_check_interval_hours, updated_at
		FROM service_config
		ORDER BY service
	`
	rows, err := r.db.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var configs []ServiceConfig
	for rows.Next() {
		var config ServiceConfig
		err := rows.Scan(
			&config.ID,
			&config.Service,
			&config.RequestsPerSecond,
			&config.RequestsPerMonth,
			&config.BurstSize,
			&config.RecoveryCheckIntervalHours,
			&config.UpdatedAt,
		)
		if err != nil {
			return nil, err
		}
		configs = append(configs, config)
	}
	return configs, rows.Err()
}

// RateLimiter implements a token bucket rate limiter
type RateLimiter struct {
	rates     map[string]*bucket
	mu        sync.RWMutex
	refresher *time.Ticker
	stopChan  chan struct{}
}

// bucket represents a token bucket for a single service
type bucket struct {
	tokens     float64
	maxTokens  float64
	refillRate float64 // tokens per second
	lastRefill time.Time
	mu         sync.Mutex
}

// NewRateLimiter creates a new rate limiter
func NewRateLimiter() *RateLimiter {
	rl := &RateLimiter{
		rates:    make(map[string]*bucket),
		stopChan: make(chan struct{}),
	}

	// Start background refresher
	rl.refresher = time.NewTicker(1 * time.Second)
	go rl.refillLoop()

	return rl
}

// SetRate sets the rate limit for a service
func (rl *RateLimiter) SetRate(service string, requestsPerSecond float64) {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	rl.rates[service] = &bucket{
		tokens:     requestsPerSecond, // Start with full bucket
		maxTokens:  requestsPerSecond,
		refillRate: requestsPerSecond,
		lastRefill: time.Now(),
	}
}

// Allow checks if a request is allowed for a service
func (rl *RateLimiter) Allow(service string) bool {
	rl.mu.RLock()
	bucket, ok := rl.rates[service]
	rl.mu.RUnlock()

	if !ok {
		return true // No limit set, allow
	}

	bucket.mu.Lock()
	defer bucket.mu.Unlock()

	// Refill tokens based on elapsed time
	now := time.Now()
	elapsed := now.Sub(bucket.lastRefill).Seconds()
	bucket.tokens += elapsed * bucket.refillRate
	if bucket.tokens > bucket.maxTokens {
		bucket.tokens = bucket.maxTokens
	}
	bucket.lastRefill = now

	// Check if we have tokens available
	if bucket.tokens >= 1 {
		bucket.tokens--
		return true
	}

	return false
}

// refillLoop periodically refills tokens for all buckets
func (rl *RateLimiter) refillLoop() {
	for {
		select {
		case <-rl.refresher.C:
			rl.mu.RLock()
			for _, bucket := range rl.rates {
				bucket.mu.Lock()
				now := time.Now()
				elapsed := now.Sub(bucket.lastRefill).Seconds()
				bucket.tokens += elapsed * bucket.refillRate
				if bucket.tokens > bucket.maxTokens {
					bucket.tokens = bucket.maxTokens
				}
				bucket.lastRefill = now
				bucket.mu.Unlock()
			}
			rl.mu.RUnlock()
		case <-rl.stopChan:
			rl.refresher.Stop()
			return
		}
	}
}

// Close stops the rate limiter
func (rl *RateLimiter) Close() {
	close(rl.stopChan)
}

// Wait blocks until a request is allowed
func (rl *RateLimiter) Wait(service string) {
	for !rl.Allow(service) {
		time.Sleep(100 * time.Millisecond)
	}
}

// GetRemainingTokens returns the number of remaining tokens for a service
func (rl *RateLimiter) GetRemainingTokens(service string) float64 {
	rl.mu.RLock()
	bucket, ok := rl.rates[service]
	rl.mu.RUnlock()

	if !ok {
		return -1 // No limit set
	}

	bucket.mu.Lock()
	defer bucket.mu.Unlock()

	now := time.Now()
	elapsed := now.Sub(bucket.lastRefill).Seconds()
	tokens := bucket.tokens + elapsed*bucket.refillRate
	if tokens > bucket.maxTokens {
		tokens = bucket.maxTokens
	}

	return tokens
}
