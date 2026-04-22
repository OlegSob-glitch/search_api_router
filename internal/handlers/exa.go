package handlers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"

	"search-api-router/pkg/models"
)

// ExaHandler handles requests to Exa API
type ExaHandler struct {
	apiBase    string
	httpClient *http.Client
}

// ExaRequest represents the request body for Exa API
type ExaRequest struct {
	Query       string   `json:"query"`
	Type        string   `json:"type,omitempty"`
	NumResults  int      `json:"numResults,omitempty"`
	IncludeText []string `json:"includeText,omitempty"`
}

// ExaResponse represents the response from Exa API
type ExaResponse struct {
	Results []ExaResult `json:"results"`
}

// ExaResult represents a single result from Exa
type ExaResult struct {
	ID          string  `json:"id"`
	URL         string  `json:"url"`
	Title       string  `json:"title"`
	Score       float64 `json:"score"`
	Text        string  `json:"text,omitempty"`
	PublishedAt string  `json:"publishedDate,omitempty"`
}

// NewExaHandler creates a new Exa handler
func NewExaHandler(apiBase string) *ExaHandler {
	return &ExaHandler{
		apiBase: apiBase,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

// Name returns the service name
func (h *ExaHandler) Name() string {
	return "exa"
}

// Search performs a search using Exa API
func (h *ExaHandler) Search(query string, token string) (*models.SearchResponse, *APIError) {
	reqBody := ExaRequest{
		Query:       query,
		Type:        "neural",
		NumResults:  10,
		IncludeText: []string{},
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

	var exaResp ExaResponse
	if err := json.NewDecoder(resp.Body).Decode(&exaResp); err != nil {
		return nil, &APIError{Type: ErrorTypeOther, Message: "failed to decode response: " + err.Error()}
	}

	// Convert to unified response
	results := make([]models.SearchResult, len(exaResp.Results))
	for i, r := range exaResp.Results {
		results[i] = models.SearchResult{
			URL:     r.URL,
			Title:   r.Title,
			Snippet: r.Title,
			Content: r.Text,
			Score:   r.Score,
		}
	}

	// Preserve raw response
	var rawResp map[string]interface{}
	_ = json.Unmarshal(jsonBody, &rawResp)

	return &models.SearchResponse{
		Service:     h.Name(),
		Query:       query,
		Results:     results,
		RawResponse: rawResp,
		FromCache:   false,
	}, nil
}

// HealthCheck performs a health check using Exa API
func (h *ExaHandler) HealthCheck(token string) (*HealthCheckResult, error) {
	reqBody := ExaRequest{
		Query:       "test query",
		Type:        "neural",
		NumResults:  1,
		IncludeText: []string{},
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
			Error:         fmt.Sprintf("exa API error (%d): %s", resp.StatusCode, string(body)),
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
