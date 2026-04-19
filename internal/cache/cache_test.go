package cache

import (
	"testing"
)

func TestExtractKeywords(t *testing.T) {
	// Create cache service with nil repo (we only test keyword extraction)
	cache := &CacheService{
		repo:            nil,
		keywordCount:    3,
		retentionMonths: 3,
	}

	tests := []struct {
		name     string
		query    string
		expected int
	}{
		{"simple query", "go programming tutorial", 3},
		{"with stop words", "the quick brown fox", 3},
		{"short query", "go", 1},
		{"empty query", "", 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			keywords := cache.ExtractKeywords(tt.query)
			if len(keywords) != tt.expected {
				t.Errorf("Expected %d keywords, got %d (got: %v)", tt.expected, len(keywords), keywords)
			}
		})
	}
}
