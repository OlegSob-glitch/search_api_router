package handlers

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"search-api-router/pkg/models"
)

// BraveHandler handles requests to Brave Search API
type BraveHandler struct {
	apiBase    string
	httpClient *http.Client
}

// BraveResponse represents the response from Brave API
type BraveResponse struct {
	WebResults BraveWebResults `json:"web"`
}

// BraveWebResults contains web search results
type BraveWebResults struct {
	Queries []string      `json:"queries,omitempty"`
	Results []BraveResult `json:"results"`
}

// BraveResult represents a single result from Brave
type BraveResult struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	URL         string `json:"url"`
	Description string `json:"description,omitempty"`
	SiteName    string `json:"site_name,omitempty"`
}

// NewBraveHandler creates a new Brave handler
func NewBraveHandler(apiBase string) *BraveHandler {
	return &BraveHandler{
		apiBase: apiBase,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

// Name returns the service name
func (h *BraveHandler) Name() string {
	return "brave"
}

// Search performs a search using Brave Search API
func (h *BraveHandler) Search(query string, token string) (*models.SearchResponse, *APIError) {
	apiURL := h.apiBase + "/res/v1/web/search"

	params := url.Values{}
	params.Set("q", query)
	params.Set("count", "10")
	params.Set("category", "web")

	reqURL := apiURL + "?" + params.Encode()

	req, err := http.NewRequest("GET", reqURL, nil)
	if err != nil {
		return nil, &APIError{Type: ErrorTypeOther, Message: "failed to create request: " + err.Error()}
	}

	req.Header.Set("Accept", "application/json")
	req.Header.Set("X-Subscription-Token", token)

	resp, err := h.httpClient.Do(req)
	if err != nil {
		return nil, &APIError{Type: ErrorTypeOther, Message: "failed to execute request: " + err.Error()}
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		// Build headers map for classification
		headers := make(map[string]string)
		for k, v := range resp.Header {
			if len(v) > 0 {
				headers[k] = v[0]
			}
		}
		return nil, ClassifyAPIError(resp.StatusCode, body, headers)
	}

	var braveResp BraveResponse
	if err := json.NewDecoder(resp.Body).Decode(&braveResp); err != nil {
		return nil, &APIError{Type: ErrorTypeOther, Message: "failed to decode response: " + err.Error()}
	}

	// Convert to unified response
	results := make([]models.SearchResult, len(braveResp.WebResults.Results))
	for i, r := range braveResp.WebResults.Results {
		results[i] = models.SearchResult{
			URL:     r.URL,
			Title:   r.Title,
			Snippet: r.Description,
			Content: r.Description,
		}
	}

	return &models.SearchResponse{
		Service:   h.Name(),
		Query:     query,
		Results:   results,
		FromCache: false,
	}, nil
}

// HealthCheck performs a health check using Brave Search API
func (h *BraveHandler) HealthCheck(token string) (*HealthCheckResult, error) {
	apiURL := h.apiBase + "/res/v1/web/search"

	params := url.Values{}
	params.Set("q", "test query")
	params.Set("count", "1")
	params.Set("category", "web")

	reqURL := apiURL + "?" + params.Encode()

	req, err := http.NewRequest("GET", reqURL, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Accept", "application/json")
	req.Header.Set("X-Subscription-Token", token)

	resp, err := h.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to execute request: %w", err)
	}
	defer resp.Body.Close()

	// Extract rate limit headers (Brave provides these)
	rateLimit := 0
	rateRemaining := 0
	rateReset := time.Time{}

	if rl := resp.Header.Get("X-RateLimit-Limit"); rl != "" {
		rateLimit, _ = strconv.Atoi(rl)
	}
	if rr := resp.Header.Get("X-RateLimit-Remaining"); rr != "" {
		rateRemaining, _ = strconv.Atoi(rr)
	}
	if rreset := resp.Header.Get("X-RateLimit-Reset"); rreset != "" {
		if resetUnix, err := strconv.ParseInt(rreset, 10, 64); err == nil {
			rateReset = time.Unix(resetUnix, 0)
		}
	}

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return &HealthCheckResult{
			Healthy:       false,
			Error:         fmt.Sprintf("brave API error (%d): %s", resp.StatusCode, string(body)),
			RateLimit:     rateLimit,
			RateRemaining: rateRemaining,
			RateReset:     rateReset,
		}, nil
	}

	return &HealthCheckResult{
		Healthy:       true,
		RateLimit:     rateLimit,
		RateRemaining: rateRemaining,
		RateReset:     rateReset,
	}, nil
}
