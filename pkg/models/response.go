package models

// SearchResponse represents a unified search response from any service
type SearchResponse struct {
	Service     string                 `json:"service"`
	Query       string                 `json:"query"`
	Results     []SearchResult         `json:"results"`
	RawResponse map[string]interface{} `json:"raw_response,omitempty"`
	FromCache   bool                   `json:"from_cache"`
	RequestID   string                 `json:"request_id,omitempty"`
}

// SearchResult represents a single search result
type SearchResult struct {
	URL     string  `json:"url"`
	Title   string  `json:"title"`
	Snippet string  `json:"snippet"`
	Content string  `json:"content,omitempty"`
	Score   float64 `json:"score,omitempty"`
}

// ErrorResponse represents an error response
type ErrorResponse struct {
	Error        string   `json:"error"`
	Service      string   `json:"service,omitempty"`
	Message      string   `json:"message"`
	Alternatives []string `json:"alternatives,omitempty"`
}
