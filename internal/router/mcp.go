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

// JSONRPCRequest represents a JSON-RPC request
type JSONRPCRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      *int64          `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

// JSONRPCResponse represents a JSON-RPC response
type JSONRPCResponse struct {
	JSONRPC string      `json:"jsonrpc"`
	ID      *int64      `json:"id,omitempty"`
	Result  interface{} `json:"result,omitempty"`
	Error   *RPCError   `json:"error,omitempty"`
}

// RPCError represents a JSON-RPC error
type RPCError struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data,omitempty"`
}

// InitializeParams represents params for initialize request
type InitializeParams struct {
	ProtocolVersion string                 `json:"protocolVersion"`
	Capabilities    map[string]interface{} `json:"capabilities"`
	ClientInfo      ClientInfo             `json:"clientInfo"`
}

// ClientInfo represents client implementation details
type ClientInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// InitializeResult represents the response to initialize request
type InitializeResult struct {
	ProtocolVersion string             `json:"protocolVersion"`
	Capabilities    ServerCapabilities `json:"capabilities"`
	ServerInfo      ServerInfo         `json:"serverInfo"`
}

// ServerCapabilities represents server capabilities
type ServerCapabilities struct {
	Tools *ToolCapability `json:"tools"`
}

// ToolCapability represents tools capability
type ToolCapability struct {
	ListChanged bool `json:"listChanged"`
}

// ServerInfo represents server implementation details
type ServerInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// ToolsListResult represents the response to tools/list
type ToolsListResult struct {
	Tools []Tool `json:"tools"`
}

// ToolCallParams represents params for tools/call
type ToolCallParams struct {
	Name      string                 `json:"name"`
	Arguments map[string]interface{} `json:"arguments"`
}

// ToolCallResult represents the result of tools/call
type ToolCallResult struct {
	Content []ToolContent `json:"content"`
	IsError bool          `json:"isError,omitempty"`
}

// ToolContent represents the content of a tool response
type ToolContent struct {
	Type string      `json:"type"`
	Text string      `json:"text,omitempty"`
	JSON interface{} `json:"json,omitempty"`
}

// ToolCall represents a tool call request (legacy type for internal use)
type ToolCall struct {
	Name      string                 `json:"name"`
	Arguments map[string]interface{} `json:"arguments"`
}

// ToolResponse represents a tool call response (legacy type for internal use)
type ToolResponse struct {
	Content []ToolContent `json:"content"`
	IsError bool          `json:"isError,omitempty"`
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

// HandleHTTP handles HTTP requests for MCP JSON-RPC protocol
func (m *MCPServer) HandleHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req JSONRPCRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		m.sendJSONRPCError(w, nil, -32700, "Parse error", nil)
		return
	}

	switch req.Method {
	case "initialize":
		m.handleInitialize(w, &req)
	case "notifications/initialized":
		// Acknowledge initialized notification - return 202 with no body
		w.WriteHeader(http.StatusAccepted)
	case "tools/list":
		m.handleToolsList(w, &req)
	case "tools/call":
		m.handleToolsCall(w, &req)
	default:
		m.sendJSONRPCError(w, req.ID, -32601, fmt.Sprintf("Method not found: %s", req.Method), nil)
	}
}

// handleInitialize processes the initialize request
func (m *MCPServer) handleInitialize(w http.ResponseWriter, req *JSONRPCRequest) {
	var params InitializeParams
	if len(req.Params) > 0 {
		if err := json.Unmarshal(req.Params, &params); err != nil {
			m.sendJSONRPCError(w, req.ID, -32602, "Invalid params", nil)
			return
		}
	}

	// Determine protocol version to return
	protocolVersion := "2024-11-05"
	if params.ProtocolVersion != "" {
		protocolVersion = params.ProtocolVersion
	}

	result := InitializeResult{
		ProtocolVersion: protocolVersion,
		Capabilities: ServerCapabilities{
			Tools: &ToolCapability{
				ListChanged: true,
			},
		},
		ServerInfo: ServerInfo{
			Name:    "search-api-router",
			Version: "1.0.0",
		},
	}

	m.sendJSONRPCResponse(w, req.ID, result)
}

// handleToolsList processes tools/list request
func (m *MCPServer) handleToolsList(w http.ResponseWriter, req *JSONRPCRequest) {
	tools := m.GetTools()
	result := ToolsListResult{
		Tools: tools,
	}
	m.sendJSONRPCResponse(w, req.ID, result)
}

// handleToolsCall processes tools/call request
func (m *MCPServer) handleToolsCall(w http.ResponseWriter, req *JSONRPCRequest) {
	var params ToolCallParams
	if err := json.Unmarshal(req.Params, &params); err != nil {
		m.sendJSONRPCError(w, req.ID, -32602, "Invalid params", nil)
		return
	}

	call := ToolCall{
		Name:      params.Name,
		Arguments: params.Arguments,
	}
	response := m.HandleToolCall(call)

	result := ToolCallResult{
		Content: response.Content,
		IsError: response.IsError,
	}

	m.sendJSONRPCResponse(w, req.ID, result)
}

// sendJSONRPCResponse sends a successful JSON-RPC response
func (m *MCPServer) sendJSONRPCResponse(w http.ResponseWriter, id *int64, result interface{}) {
	resp := JSONRPCResponse{
		JSONRPC: "2.0",
		ID:      id,
		Result:  result,
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
}

// sendJSONRPCError sends a JSON-RPC error response
func (m *MCPServer) sendJSONRPCError(w http.ResponseWriter, id *int64, code int, message string, data interface{}) {
	resp := JSONRPCResponse{
		JSONRPC: "2.0",
		ID:      id,
		Error: &RPCError{
			Code:    code,
			Message: message,
		},
	}
	if data != nil {
		if dataBytes, err := json.Marshal(data); err == nil {
			resp.Error.Data = dataBytes
		}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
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

	// Send endpoint event with the message endpoint URL
	// MCP clients will POST tool calls to this endpoint
	// For SSE transport, Roo Code expects full URL
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	messageURL := fmt.Sprintf("%s://%s/message", scheme, r.Host)
	fmt.Fprintf(w, "event: endpoint\ndata: %s\n\n", messageURL)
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
