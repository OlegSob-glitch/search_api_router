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

// Context7Handler handles requests to Context7 API
type Context7Handler struct {
	apiBase    string
	httpClient *http.Client
}

// Context7Request represents the request body for Context7 API
type Context7Request struct {
	Query string   `json:"query"`
	Repos []string `json:"repos,omitempty"`
	Limit int      `json:"limit,omitempty"`
}

// Context7Response represents the response from Context7 API
type Context7Response struct {
	Results []Context7Result `json:"results"`
}

// Context7Result represents a single result from Context7
type Context7Result struct {
	Repository string  `json:"repository"`
	Path       string  `json:"path"`
	Line       int     `json:"line"`
	Content    string  `json:"content"`
	Score      float64 `json:"score"`
}

// NewContext7Handler creates a new Context7 handler
func NewContext7Handler(apiBase string) *Context7Handler {
	return &Context7Handler{
		apiBase: apiBase,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

// Name returns the service name
func (h *Context7Handler) Name() string {
	return "context7"
}

// Search performs a search using Context7 API
func (h *Context7Handler) Search(query string, token string) (*models.SearchResponse, *APIError) {
	fmt.Printf("[DEBUG] Context7 Search: Starting search for query='%s'\n", query)
	// Step 1: Search for libraries matching the query
	searchURL := fmt.Sprintf("%s/api/v2/libs/search?libraryName=%s&query=%s",
		h.apiBase,
		url.QueryEscape(query),
		url.QueryEscape(query),
	)

	req, err := http.NewRequest("GET", searchURL, nil)
	if err != nil {
		return nil, &APIError{Type: ErrorTypeOther, Message: "failed to create request: " + err.Error()}
	}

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

	var searchResp struct {
		Results []struct {
			ID    string `json:"id"`
			Title string `json:"title"`
		} `json:"results"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&searchResp); err != nil {
		return nil, &APIError{Type: ErrorTypeOther, Message: "failed to decode search response: " + err.Error()}
	}

	fmt.Printf("[DEBUG] Context7 Search: Step 1 returned %d library matches\n", len(searchResp.Results))

	if len(searchResp.Results) == 0 {
		fmt.Printf("[DEBUG] Context7 Search: No library matches found, returning empty results\n")
		return &models.SearchResponse{
			Service:   h.Name(),
			Query:     query,
			Results:   []models.SearchResult{},
			FromCache: false,
		}, nil
	}

	// Step 2: Get documentation context for the best match
	fmt.Printf("[DEBUG] Context7 Search: Best match ID=%s Title=%s\n", searchResp.Results[0].ID, searchResp.Results[0].Title)
	bestMatch := searchResp.Results[0]
	contextURL := fmt.Sprintf("%s/api/v2/context?libraryId=%s&query=%s&type=json",
		h.apiBase,
		url.QueryEscape(bestMatch.ID),
		url.QueryEscape(query),
	)

	req2, err := http.NewRequest("GET", contextURL, nil)
	if err != nil {
		return nil, &APIError{Type: ErrorTypeOther, Message: "failed to create context request: " + err.Error()}
	}

	req2.Header.Set("Authorization", "Bearer "+token)

	resp2, err := h.httpClient.Do(req2)
	if err != nil {
		return nil, &APIError{Type: ErrorTypeOther, Message: "failed to execute context request: " + err.Error()}
	}
	defer resp2.Body.Close()

	if resp2.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp2.Body)
		// Build headers map for classification
		headers := make(map[string]string)
		for k, v := range resp2.Header {
			if len(v) > 0 {
				headers[k] = v[0]
			}
		}
		return nil, ClassifyAPIError(resp2.StatusCode, body, headers)
	}

	var contextResp struct {
		CodeSnippets []struct {
			CodeTitle string `json:"codeTitle"`
			CodeList  []struct {
				Code string `json:"code"`
			} `json:"codeList"`
		} `json:"codeSnippets"`
		InfoSnippets []struct {
			Content string `json:"content"`
		} `json:"infoSnippets"`
	}

	if err := json.NewDecoder(resp2.Body).Decode(&contextResp); err != nil {
		return nil, &APIError{Type: ErrorTypeOther, Message: "failed to decode context response: " + err.Error()}
	}

	fmt.Printf("[DEBUG] Context7 Search: Step 2 returned %d code snippets, %d info snippets\n",
		len(contextResp.CodeSnippets), len(contextResp.InfoSnippets))

	// Convert to unified response
	var results []models.SearchResult

	for _, snippet := range contextResp.CodeSnippets {
		for _, code := range snippet.CodeList {
			results = append(results, models.SearchResult{
				URL:     "",
				Title:   snippet.CodeTitle,
				Snippet: truncateString(code.Code, 500),
				Content: code.Code,
				Score:   1.0,
			})
		}
	}

	for _, info := range contextResp.InfoSnippets {
		results = append(results, models.SearchResult{
			URL:     "",
			Title:   "Documentation",
			Snippet: truncateString(info.Content, 500),
			Content: info.Content,
			Score:   1.0,
		})
	}

	fmt.Printf("[DEBUG] Context7 Search: Total results=%d, returning response\n", len(results))

	return &models.SearchResponse{
		Service:   h.Name(),
		Query:     query,
		Results:   results,
		FromCache: false,
	}, nil
}

// truncateString truncates a string to the specified length
func truncateString(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}

// HealthCheck performs a health check using Context7 API
func (h *Context7Handler) HealthCheck(token string) (*HealthCheckResult, error) {
	// Use a simple search query to verify the API is accessible
	url := fmt.Sprintf("%s/api/v2/libs/search?libraryName=react&query=test", h.apiBase)
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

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
			Error:         fmt.Sprintf("context7 API error (%d): %s", resp.StatusCode, string(body)),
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
