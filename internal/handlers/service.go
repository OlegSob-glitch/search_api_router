package handlers

import (
	"time"

	"search-api-router/pkg/models"
)

// HealthCheckResult contains the result of a health check including rate limit info
type HealthCheckResult struct {
	Healthy       bool      `json:"healthy"`
	Error         string    `json:"error,omitempty"`
	RateLimit     int       `json:"rate_limit,omitempty"`
	RateRemaining int       `json:"rate_remaining,omitempty"`
	RateReset     time.Time `json:"rate_reset,omitempty"`
}

// Service defines the interface for search service handlers
type Service interface {
	Name() string
	Search(query string, token string) (*models.SearchResponse, error)
	HealthCheck(token string) (*HealthCheckResult, error)
}
