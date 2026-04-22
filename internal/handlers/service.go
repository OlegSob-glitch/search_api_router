package handlers

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"search-api-router/pkg/models"
)

// ErrorType represents the type of API error
type ErrorType int

const (
	ErrorTypeOther ErrorType = iota
	ErrorTypeRateLimit
	ErrorTypeQuotaExceeded
)

// APIError represents a classified API error
type APIError struct {
	Type       ErrorType
	HTTPStatus int
	RetryAfter int
	Message    string
}

// ClassifyAPIError classifies an error based on HTTP status code and response body
func ClassifyAPIError(httpStatus int, responseBody []byte, headers map[string]string) *APIError {
	err := &APIError{
		HTTPStatus: httpStatus,
		Type:       ErrorTypeOther,
	}

	// Extract Retry-After header
	if retryAfter := headers["Retry-After"]; retryAfter != "" {
		if seconds, parseErr := strconv.Atoi(retryAfter); parseErr == nil {
			err.RetryAfter = seconds
		}
	}

	// Check for rate limit (HTTP 429)
	if httpStatus == http.StatusTooManyRequests {
		err.Type = ErrorTypeRateLimit
		err.Message = "Rate limit exceeded"
		if err.RetryAfter == 0 {
			err.RetryAfter = 60 // Default to 60 seconds if not provided
		}
		return err
	}

	// Check for quota exhaustion (HTTP 402/403 with quota-related message)
	if httpStatus == http.StatusPaymentRequired || httpStatus == http.StatusForbidden {
		bodyStr := strings.ToLower(string(responseBody))
		if strings.Contains(bodyStr, "quota") || strings.Contains(bodyStr, "limit") ||
			strings.Contains(bodyStr, "exceed") || strings.Contains(bodyStr, "upgrade") {
			err.Type = ErrorTypeQuotaExceeded
			err.Message = "Monthly quota exhausted"
			return err
		}
	}

	// Default error message
	err.Message = "API request failed"
	return err
}

// GetRetryAfter extracts Retry-After header value in seconds
func GetRetryAfter(headers map[string]string) int {
	if retryAfter := headers["Retry-After"]; retryAfter != "" {
		if seconds, err := strconv.Atoi(retryAfter); err == nil {
			return seconds
		}
	}
	return 60 // Default to 60 seconds
}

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
	Search(query string, token string) (*models.SearchResponse, *APIError)
	HealthCheck(token string) (*HealthCheckResult, error)
}
