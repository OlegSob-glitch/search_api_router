package router

import (
	"math"
	"math/rand"
	"time"
)

// RetryConfig holds retry configuration
type RetryConfig struct {
	MaxRetries    int
	InitialDelay  time.Duration
	MaxDelay      time.Duration
	BackoffFactor float64
	JitterFactor  float64
}

// DefaultRetryConfig returns default retry configuration
func DefaultRetryConfig() RetryConfig {
	return RetryConfig{
		MaxRetries:    3,
		InitialDelay:  1 * time.Second,
		MaxDelay:      30 * time.Second,
		BackoffFactor: 2.0,
		JitterFactor:  0.1,
	}
}

// CalculateDelay calculates the delay for a retry attempt with exponential backoff and jitter
func (c *RetryConfig) CalculateDelay(attempt int) time.Duration {
	// Exponential backoff
	delay := float64(c.InitialDelay) * math.Pow(c.BackoffFactor, float64(attempt))

	// Add jitter
	jitter := delay * c.JitterFactor * (2*rand.Float64() - 1)
	delay += jitter

	// Cap at max delay
	if delay > float64(c.MaxDelay) {
		delay = float64(c.MaxDelay)
	}

	return time.Duration(delay)
}

// ShouldRetry determines if a retry should be attempted
func (c *RetryConfig) ShouldRetry(attempt int) bool {
	return attempt < c.MaxRetries
}

// RetryFunc is a function that may fail and needs retry
type RetryFunc func() error

// Retry executes a function with retry logic
func Retry(fn RetryFunc, config RetryConfig) error {
	var lastErr error

	for attempt := 0; ; attempt++ {
		err := fn()
		if err == nil {
			return nil
		}
		lastErr = err

		if !config.ShouldRetry(attempt) {
			break
		}

		delay := config.CalculateDelay(attempt)
		time.Sleep(delay)
	}

	return lastErr
}
