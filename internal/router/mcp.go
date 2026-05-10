package router

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"search-api-router/internal/cache"
	"search-api-router/pkg/models"
)

// MCPServer handles MCP (Model Context Protocol) tool requests
type MCPServer struct {
	router *Router
	cache  *cache.CacheService
}

// NewMCPServer creates a new MCP server
func NewMCPServer(router *Router, cache *cache.CacheService) *MCPServer {
	return &MCPServer{
		router: router,
		cache:  cache,
	}
}

// Tool represents an MCP tool definition
type Tool struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	InputSchema json.RawMessage `json:"inputSchema"`
}

// ToolCall represents a tool call request
type ToolCall struct {
	Name      string                 `json:"name"`
	Arguments map[string]interface{} `json:"arguments"`
}

// ToolResponse represents a tool call response
type ToolResponse struct {
	Content []ToolContent `json:"content"`
	IsError bool          `json:"isError,omitempty"`
}

// ToolContent represents the content of a tool response
type ToolContent struct {
	Type string      `json:"type"`
	Text string      `json:"text,omitempty"`
	JSON interface{} `json:"json,omitempty"`
}

// GetTools returns the list of available tools
func (m *MCPServer) GetTools() []Tool {
	return []Tool{
		{
			Name:        "@tavily",
			Description: "Search the web using Tavily API. Best for general web searches with detailed content extraction.",
			InputSchema: json.RawMessage(`{
				"type": "object",
				"properties": {
					"query": {"type": "string", "description": "The search query"}
				},
				"required": ["query"]
			}`),
		},
		{
			Name:        "@exa",
			Description: "Search the web using Exa API. Neural search with semantic understanding.",
			InputSchema: json.RawMessage(`{
				"type": "object",
				"properties": {
					"query": {"type": "string", "description": "The search query"}
				},
				"required": ["query"]
			}`),
		},
		{
			Name:        "@brave",
			Description: "Search the web using Brave Search API. Fast and privacy-focused search.",
			InputSchema: json.RawMessage(`{
				"type": "object",
				"properties": {
					"query": {"type": "string", "description": "The search query"}
				},
				"required": ["query"]
			}`),
		},
		{
			Name:        "@context7",
			Description: "Search code documentation using Context7 API. Best for finding code and documentation.",
			InputSchema: json.RawMessage(`{
				"type": "object",
				"properties": {
					"query": {"type": "string", "description": "The search query"}
				},
				"required": ["query"]
			}`),
		},
		{
			Name:        "@read_cache",
			Description: "Search the local cache for previously cached search results. Returns cached entries matching the query.",
			InputSchema: json.RawMessage(`{
				"type": "object",
				"properties": {
					"query": {"type": "string", "description": "The search query to look up in cache"}
				},
				"required": ["query"]
			}`),
		},
	}
}

// HandleToolCall processes a tool call request
func (m *MCPServer) HandleToolCall(call ToolCall) *ToolResponse {
	startTime := time.Now()

	toolName := strings.ToLower(call.Name)
	query, ok := call.Arguments["query"].(string)
	if !ok || query == "" {
		return &ToolResponse{
			IsError: true,
			Content: []ToolContent{
				{Type: "text", Text: "Error: 'query' argument is required"},
			},
		}
	}

	switch toolName {
	case "@tavily", "tavily":
		return m.handleSearch("tavily", query, startTime)
	case "@exa", "exa":
		return m.handleSearch("exa", query, startTime)
	case "@brave", "brave":
		return m.handleSearch("brave", query, startTime)
	case "@context7", "context7":
		return m.handleSearch("context7", query, startTime)
	case "@read_cache", "read_cache":
		return m.handleCacheRead(query, startTime)
	default:
		return &ToolResponse{
			IsError: true,
			Content: []ToolContent{
				{Type: "text", Text: fmt.Sprintf("Error: Unknown tool '%s'", call.Name)},
			},
		}
	}
}

// handleSearch processes a search request
func (m *MCPServer) handleSearch(service, query string, startTime time.Time) *ToolResponse {
	// Check cache first
	cachedEntry, err := m.cache.Lookup(query, service)
	if err == nil && cachedEntry != nil {
		// Cache hit - decode results from JSON
		var results []models.SearchResult
		if cachedEntry.ResultsJSON != nil {
			if err := json.Unmarshal([]byte(*cachedEntry.ResultsJSON), &results); err != nil {
				fmt.Printf("[DEBUG] Cache Retrieve: JSON decode failed, using fallback\n")
				// Fallback to single result if JSON decode fails
				results = []models.SearchResult{
					{
						URL:     cachedEntry.URL,
						Title:   cachedEntry.Header,
						Snippet: cachedEntry.Snippet,
					},
				}
			} else {
				fmt.Printf("[DEBUG] Cache Retrieve: Successfully decoded %d results from cache (ID=%d)\n", len(results), cachedEntry.ID)
			}
		} else {
			fmt.Printf("[DEBUG] Cache Retrieve: No ResultsJSON stored, using fallback\n")
			// Fallback to single result if no JSON stored
			results = []models.SearchResult{
				{
					URL:     cachedEntry.URL,
					Title:   cachedEntry.Header,
					Snippet: cachedEntry.Snippet,
				},
			}
		}

		response := &models.SearchResponse{
			Service:   service,
			Query:     query,
			FromCache: true,
			Results:   results,
		}
		return m.formatSearchResponse(response, startTime)
	}

	// Perform search
	response, errorResp, err := m.router.Search(service, query)
	if err != nil || errorResp != nil {
		return &ToolResponse{
			IsError: true,
			Content: []ToolContent{
				{Type: "text", Text: fmt.Sprintf("Error: %s", errorResp.Message)},
			},
		}
	}

	// Store in cache
	_ = m.cache.Store(query, response)

	return m.formatSearchResponse(response, startTime)
}

// handleCacheRead processes a cache read request
func (m *MCPServer) handleCacheRead(query string, startTime time.Time) *ToolResponse {
	keywords := m.cache.ExtractKeywords(query)
	if len(keywords) == 0 {
		return &ToolResponse{
			IsError: true,
			Content: []ToolContent{
				{Type: "text", Text: "Error: Could not extract keywords from query"},
			},
		}
	}

	entries, err := m.cache.GetEntries()
	if err != nil {
		return &ToolResponse{
			IsError: true,
			Content: []ToolContent{
				{Type: "text", Text: fmt.Sprintf("Error: Failed to read cache: %v", err)},
			},
		}
	}

	// Filter entries by keywords
	var matching []*models.CacheEntry
	for _, entry := range entries {
		if entry.IsExpired() {
			continue
		}
		entryKeywords := strings.Split(entry.Keywords, ",")
		for _, kw := range keywords {
			for _, ek := range entryKeywords {
				if strings.Contains(strings.ToLower(ek), strings.ToLower(kw)) {
					matching = append(matching, entry)
					break
				}
			}
		}
	}

	if len(matching) == 0 {
		return &ToolResponse{
			Content: []ToolContent{
				{Type: "text", Text: "No cached entries found for this query"},
			},
		}
	}

	// Format response
	var results []string
	for _, entry := range matching {
		results = append(results, fmt.Sprintf(
			"URL: %s\nTitle: %s\nSnippet: %s\nSource: %s\nAccess Count: %d\nExpires: %s\n",
			entry.URL, entry.Header, entry.Snippet, entry.Source, entry.AccessCount, entry.ExpiresAt.Format(time.RFC3339),
		))
	}

	return &ToolResponse{
		Content: []ToolContent{
			{Type: "text", Text: fmt.Sprintf("Found %d cached entries:\n\n%s", len(matching), strings.Join(results, "\n"))},
		},
	}
}

// formatSearchResponse formats a search response as a tool response
func (m *MCPServer) formatSearchResponse(response *models.SearchResponse, startTime time.Time) *ToolResponse {
	var results []string
	for _, r := range response.Results {
		cacheStatus := ""
		if response.FromCache {
			cacheStatus = " [from cache]"
		}
		results = append(results, fmt.Sprintf(
			"URL: %s\nTitle: %s\nSnippet: %s%s\n",
			r.URL, r.Title, r.Snippet, cacheStatus,
		))
	}

	responseTime := time.Since(startTime).Milliseconds()
	prefix := ""
	if response.FromCache {
		prefix = fmt.Sprintf("[Cache Hit - %dms] ", responseTime)
	}

	return &ToolResponse{
		Content: []ToolContent{
			{
				Type: "text",
				Text: fmt.Sprintf("%sFound %d results for '%s' using %s:\n\n%s",
					prefix, len(response.Results), response.Query, response.Service, strings.Join(results, "\n")),
			},
		},
	}
}

// HandleHTTP handles HTTP requests for MCP tool calls
func (m *MCPServer) HandleHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var call ToolCall
	if err := json.NewDecoder(r.Body).Decode(&call); err != nil {
		http.Error(w, "Invalid JSON", http.StatusBadRequest)
		return
	}

	response := m.HandleToolCall(call)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

// HandleSSE handles Server-Sent Events for streaming responses
// This follows the standard MCP protocol:
// 1. Client connects via GET to establish SSE connection
// 2. Server sends endpoint URL for message submission
// 3. Client sends tool calls via POST to the endpoint
func (m *MCPServer) HandleSSE(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("Access-Control-Allow-Origin", "*")

	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "Streaming not supported", http.StatusInternalServerError)
		return
	}

	// Build the full endpoint URL including scheme and host
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	endpointURL := fmt.Sprintf("%s://%s/tools", scheme, r.Host)

	// Send endpoint event with the full message endpoint URL
	// This follows the MCP protocol specification
	fmt.Fprintf(w, "event: endpoint\ndata: {\"url\": \"%s\"}\n\n", endpointURL)
	flusher.Flush()

	// Keep connection open - clients will POST to the endpoint for tool calls
	// This allows the server to stream responses back if needed
	select {}
}

// mustMarshalJSON marshals JSON or panics
func mustMarshalJSON(v interface{}) string {
	data, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(data)
}
