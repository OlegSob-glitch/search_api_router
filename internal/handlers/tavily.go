package handlers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"search-api-router/pkg/models"
)

// TavilyHandler handles requests to Tavily API
type TavilyHandler struct {
	apiBase    string
	httpClient *http.Client
}

// TavilyRequest represents the request body for Tavily API
type TavilyRequest struct {
	Query          string `json:"query"`
	SearchDepth    string `json:"search_depth,omitempty"`
	MaxResults     int    `json:"max_results,omitempty"`
	IncludeContent bool   `json:"include_content,omitempty"`
}

// TavilyResponse represents the response from Tavily API
type TavilyResponse struct {
	Query          string         `json:"query"`
	Answers        []string       `json:"answers,omitempty"`
	Images         []string       `json:"images,omitempty"`
	Results        []TavilyResult `json:"results"`
	RelatedQueries []string       `json:"related_queries,omitempty"`
}

// TavilyResult represents a single result from Tavily
type TavilyResult struct {
	Title   string  `json:"title"`
	URL     string  `json:"url"`
	Score   float64 `json:"score"`
	Content string  `json:"content,omitempty"`
}

// NewTavilyHandler creates a new Tavily handler
func NewTavilyHandler(apiBase string) *TavilyHandler {
	return &TavilyHandler{
		apiBase: apiBase,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

// Name returns the service name
func (h *TavilyHandler) Name() string {
	return "tavily"
}

// Search performs a search using Tavily API
func (h *TavilyHandler) Search(query string, token string) (*models.SearchResponse, *APIError) {
	reqBody := TavilyRequest{
		Query:          query,
		SearchDepth:    "basic",
		MaxResults:     10,
		IncludeContent: true,
	}

	jsonBody, err := json.Marshal(reqBody)
	if err != nil {
		return nil, &APIError{Type: ErrorTypeOther, Message: "failed to marshal request: " + err.Error()}
	}

	url := h.apiBase + "/search"
	req, err := http.NewRequest("POST", url, bytes.NewBuffer(jsonBody))
	if err != nil {
		return nil, &APIError{Type: ErrorTypeOther, Message: "failed to create request: " + err.Error()}
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)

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

	var tavilyResp TavilyResponse
	if err := json.NewDecoder(resp.Body).Decode(&tavilyResp); err != nil {
		return nil, &APIError{Type: ErrorTypeOther, Message: "failed to decode response: " + err.Error()}
	}

	// Convert to unified response
	results := make([]models.SearchResult, len(tavilyResp.Results))
	for i, r := range tavilyResp.Results {
		results[i] = models.SearchResult{
			URL:     r.URL,
			Title:   r.Title,
			Snippet: r.Title, // Use title as snippet if content is not available
			Content: r.Content,
			Score:   r.Score,
		}
	}

	// Preserve raw response
	rawResp := make(map[string]interface{})
	json.NewDecoder(bytes.NewBuffer(jsonBody)).Decode(&rawResp) // This is just a placeholder
	_ = json.Unmarshal(jsonBody, &rawResp)

	return &models.SearchResponse{
		Service:     h.Name(),
		Query:       query,
		Results:     results,
		RawResponse: rawResp,
		FromCache:   false,
	}, nil
}

// HealthCheck performs a health check using Tavily API
func (h *TavilyHandler) HealthCheck(token string) (*HealthCheckResult, error) {
	// Trim whitespace from token
	token = strings.TrimSpace(token)

	// Validate token format - Tavily tokens must start with "tvly-"
	if !strings.HasPrefix(token, "tvly-") {
		return &HealthCheckResult{
			Healthy: false,
			Error:   "invalid Tavily token: token must start with 'tvly-' prefix",
		}, nil
	}

	reqBody := TavilyRequest{
		Query:          "test query",
		SearchDepth:    "basic",
		MaxResults:     1,
		IncludeContent: false,
	}

	jsonBody, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	url := h.apiBase + "/search"
	req, err := http.NewRequest("POST", url, bytes.NewBuffer(jsonBody))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := h.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to execute request: %w", err)
	}
	defer resp.Body.Close()

	// Extract rate limit headers if available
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
			Error:         fmt.Sprintf("tavily API error (%d): %s", resp.StatusCode, string(body)),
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
