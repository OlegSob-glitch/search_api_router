package models

import "time"

// CacheEntry represents a cached search result
type CacheEntry struct {
	ID          int
	URL         string
	Header      string
	Snippet     string
	Content     string
	Source      string
	ExactQuery  *string // Nullable for backward compatibility with old cache entries
	Keywords    string
	ResultsJSON *string // Nullable for backward compatibility with old cache entries
	AccessCount int
	CreatedAt   time.Time
	ExpiresAt   time.Time
}

// IsExpired returns true if the cache entry has expired
func (c *CacheEntry) IsExpired() bool {
	return time.Now().After(c.ExpiresAt)
}

// IncrementAccessCount increments the access count for this entry
func (c *CacheEntry) IncrementAccessCount() {
	c.AccessCount++
}
