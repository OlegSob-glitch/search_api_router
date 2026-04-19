package cache

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	"search-api-router/internal/database"
	"search-api-router/pkg/models"
)

// CacheService handles caching operations
type CacheService struct {
	repo            *database.CacheRepository
	keywordCount    int
	retentionMonths int
}

// NewCacheService creates a new cache service
func NewCacheService(repo *database.CacheRepository, keywordCount, retentionMonths int) *CacheService {
	return &CacheService{
		repo:            repo,
		keywordCount:    keywordCount,
		retentionMonths: retentionMonths,
	}
}

// ExtractKeywords extracts keywords from a query string
func (c *CacheService) ExtractKeywords(query string) []string {
	// Convert to lowercase
	query = strings.ToLower(query)

	// Remove common stop words
	stopWords := map[string]bool{
		"the": true, "a": true, "an": true, "and": true, "or": true,
		"but": true, "if": true, "else": true, "when": true,
		"what": true, "where": true, "who": true, "which": true, "how": true,
		"why": true, "is": true, "are": true, "was": true, "were": true,
		"be": true, "been": true, "being": true, "have": true, "has": true,
		"had": true, "do": true, "does": true, "did": true, "will": true,
		"would": true, "could": true, "should": true, "may": true, "might": true,
		"must": true, "shall": true, "can": true, "need": true, "dare": true,
		"ought": true, "used": true, "to": true, "of": true, "in": true,
		"for": true, "on": true, "with": true, "at": true, "by": true,
		"from": true, "as": true, "into": true, "through": true, "during": true,
		"before": true, "after": true, "above": true, "below": true, "between": true,
		"under": true, "again": true, "further": true, "once": true,
		"here": true, "there": true, "all": true, "each": true, "few": true,
		"more": true, "most": true, "other": true, "some": true, "such": true,
		"no": true, "nor": true, "not": true, "only": true, "own": true,
		"same": true, "so": true, "than": true, "too": true, "very": true,
		"just": true, "also": true, "now": true,
	}

	// Split into words and filter
	words := strings.Fields(query)
	keywords := make([]string, 0, c.keywordCount)

	for _, word := range words {
		// Remove punctuation
		word = regexp.MustCompile(`[^\w]`).ReplaceAllString(word, "")

		// Skip empty words and stop words
		if word == "" || stopWords[word] {
			continue
		}

		// Skip very short words
		if len(word) < 2 {
			continue
		}

		keywords = append(keywords, word)

		if len(keywords) >= c.keywordCount {
			break
		}
	}

	return keywords
}

// Lookup checks if a query result exists in cache
// Uses hybrid approach: exact match first, then keyword match
func (c *CacheService) Lookup(query, source string) (*models.CacheEntry, error) {
	fmt.Printf("[DEBUG] Cache Lookup: Starting lookup for query='%s', source='%s'\n", query, source)
	// Step 1: Try exact match first (fastest, most accurate)
	exactEntry, err := c.repo.GetByExactQuery(query, source)
	if err == nil && exactEntry != nil {
		// Exact match found - update access count and expiry
		newExpiresAt := time.Now().AddDate(0, c.retentionMonths, 0)
		_ = c.repo.UpdateAccessCountAndExpires(exactEntry.ID, newExpiresAt)
		fmt.Printf("[DEBUG] Cache Lookup: Exact match found (ID=%d)\n", exactEntry.ID)
		return exactEntry, nil
	}
	fmt.Printf("[DEBUG] Cache Lookup: No exact match found\n")

	// Step 2: Fall back to keyword match
	keywords := c.ExtractKeywords(query)
	if len(keywords) == 0 {
		fmt.Printf("[DEBUG] Cache Lookup: No keywords extracted\n")
		return nil, nil
	}
	fmt.Printf("[DEBUG] Cache Lookup: Trying keyword match with keywords=[%s]\n", strings.Join(keywords, ","))

	entries, err := c.repo.GetByKeywords(keywords)
	if err != nil {
		return nil, err
	}
	fmt.Printf("[DEBUG] Cache Lookup: Found %d entries by keyword\n", len(entries))

	// Find matching entry from the same source
	for _, entry := range entries {
		if entry.Source == source && !entry.IsExpired() {
			// Keyword match found - update access count and expiry
			newExpiresAt := time.Now().AddDate(0, c.retentionMonths, 0)
			_ = c.repo.UpdateAccessCountAndExpires(entry.ID, newExpiresAt)
			fmt.Printf("[DEBUG] Cache Lookup: Keyword match found (ID=%d, source=%s)\n", entry.ID, entry.Source)
			return entry, nil
		}
	}

	fmt.Printf("[DEBUG] Cache Lookup: No matching entry found\n")
	return nil, nil
}

// Store saves a search response to cache
func (c *CacheService) Store(query string, response *models.SearchResponse) error {
	if response == nil || len(response.Results) == 0 {
		fmt.Printf("[DEBUG] Cache Store: Skipping - no results to store for query='%s'\n", query)
		return nil
	}

	keywords := c.ExtractKeywords(query)
	keywordsStr := strings.Join(keywords, ",")

	// Calculate expiry
	expiresAt := time.Now().AddDate(0, c.retentionMonths, 0)

	// Encode all results as JSON
	resultsJSON, err := json.Marshal(response.Results)
	if err != nil {
		return err
	}

	// Create cache entry with all results
	exactQuery := query // Store exact query for hybrid caching
	resultsJSONStr := string(resultsJSON)
	entry := &models.CacheEntry{
		URL:         response.Results[0].URL,
		Header:      response.Results[0].Title,
		Snippet:     response.Results[0].Snippet,
		Content:     response.Query, // Store the query as content reference
		Source:      response.Service,
		ExactQuery:  &exactQuery,
		Keywords:    keywordsStr,
		ResultsJSON: &resultsJSONStr,
		AccessCount: 0,
		ExpiresAt:   expiresAt,
	}

	err = c.repo.Create(entry)
	if err != nil {
		fmt.Printf("[DEBUG] Cache Store: Error storing entry for query='%s': %v\n", query, err)
		return err
	}
	fmt.Printf("[DEBUG] Cache Store: Stored %d results for query='%s' (service=%s, keywords=%s, JSON size=%d bytes)\n",
		len(response.Results), query, response.Service, keywordsStr, len(resultsJSONStr))
	return nil
}

// Cleanup removes expired cache entries
func (c *CacheService) Cleanup() (int64, error) {
	return c.repo.CleanupExpired()
}

// GetEntries returns all cache entries
func (c *CacheService) GetEntries() ([]*models.CacheEntry, error) {
	return c.repo.GetAll()
}

// DeleteEntry removes a specific cache entry
func (c *CacheService) DeleteEntry(id int) error {
	return c.repo.Delete(id)
}

// Count returns the number of cache entries
func (c *CacheService) Count() (int64, error) {
	return c.repo.Count()
}
