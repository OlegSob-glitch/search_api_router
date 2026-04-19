package router

import (
	"sync"
	"time"
)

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
