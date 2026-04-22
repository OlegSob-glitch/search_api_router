package router

import (
	"encoding/json"
	"fmt"
	"log"
	"sync"
	"sync/atomic"
	"time"

	"search-api-router/internal/database"
	"search-api-router/internal/handlers"
	"search-api-router/pkg/models"
)

// Global request counter for tracking parallel requests
var requestCounter uint64

// Router handles routing search requests to appropriate services
type Router struct {
	tokenRepo    *database.TokenRepository
	cacheRepo    *database.CacheRepository
	metricsRepo  *database.MetricsRepository
	services     map[string]handlers.Service
	serviceNames map[string][]string
	mu           sync.RWMutex
}

// NewRouter creates a new router
func NewRouter(
	tokenRepo *database.TokenRepository,
	cacheRepo *database.CacheRepository,
	metricsRepo *database.MetricsRepository,
) *Router {
	r := &Router{
		tokenRepo:    tokenRepo,
		cacheRepo:    cacheRepo,
		metricsRepo:  metricsRepo,
		services:     make(map[string]handlers.Service),
		serviceNames: make(map[string][]string),
	}

	// Register service handlers
	r.registerServices()

	return r
}

// registerServices registers all available service handlers
func (r *Router) registerServices() {
	// Services will be registered with their handlers
	// This is a placeholder - actual handlers will be set via SetService
	r.serviceNames["tavily"] = []string{"exa", "brave", "context7"}
	r.serviceNames["exa"] = []string{"tavily", "brave", "context7"}
	r.serviceNames["brave"] = []string{"tavily", "exa", "context7"}
	r.serviceNames["context7"] = []string{"tavily", "exa", "brave"}
}

// SetService sets a service handler
func (r *Router) SetService(name string, service handlers.Service) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.services[name] = service
}

// GetService returns a service handler by name
func (r *Router) GetService(name string) (handlers.Service, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	service, ok := r.services[name]
	return service, ok
}

// GetTokenWithMostQuota returns the token with the most remaining quota for a service
func (r *Router) GetTokenWithMostQuota(service string) (*models.Token, error) {
	return r.tokenRepo.GetWithMostQuota(service)
}

// Search performs a search using the specified service with token fallback support
func (r *Router) Search(serviceName, query string) (*models.SearchResponse, *models.ErrorResponse, error) {
	// Generate unique request ID for tracking parallel requests
	reqID := atomic.AddUint64(&requestCounter, 1)
	startTime := time.Now()
	log.Printf("[REQUEST-%d] START service=%s query=%s timestamp=%s", reqID, serviceName, query[:min(len(query), 50)], time.Now().Format("15:04:05.000"))

	r.mu.RLock()
	service, ok := r.services[serviceName]
	r.mu.RUnlock()

	if !ok {
		log.Printf("[REQUEST-%d] ERROR service_not_found service=%s", reqID, serviceName)
		return nil, &models.ErrorResponse{
			Error:   "service_not_found",
			Message: fmt.Sprintf("Service %s is not available", serviceName),
		}, nil
	}

	// Get all available tokens for this service
	allTokens, err := r.tokenRepo.GetByService(serviceName)
	if err != nil {
		log.Printf("[REQUEST-%d] ERROR failed_to_get_tokens service=%s err=%v", reqID, serviceName, err)
		return nil, &models.ErrorResponse{
			Error:   "internal_error",
			Message: "Failed to retrieve tokens",
		}, err
	}

	// Filter tokens by health status (exclude rate_limit and free_limit_out)
	availableTokens := make([]*models.Token, 0)
	for _, token := range allTokens {
		if token.HealthStatus == models.HealthStatusActive || token.HealthStatus == models.HealthStatusUntested {
			availableTokens = append(availableTokens, token)
		}
	}

	if len(availableTokens) == 0 {
		// All tokens are unhealthy - return appropriate error
		rateLimitedCount := 0
		quotaExceededCount := 0
		for _, token := range allTokens {
			if token.HealthStatus == models.HealthStatusRateLimit {
				rateLimitedCount++
			}
			if token.HealthStatus == models.HealthStatusFreeLimitOut {
				quotaExceededCount++
			}
		}

		if rateLimitedCount > 0 {
			log.Printf("[REQUEST-%d] ERROR all_tokens_rate_limited service=%s count=%d", reqID, serviceName, rateLimitedCount)
			return nil, &models.ErrorResponse{
				Error:   "rate_limit_exceeded",
				Service: serviceName,
				Message: fmt.Sprintf("All %s tokens are rate-limited. Retry after 60 seconds.", serviceName),
			}, nil
		}

		if quotaExceededCount > 0 {
			log.Printf("[REQUEST-%d] ERROR all_tokens_quota_exceeded service=%s count=%d", reqID, serviceName, quotaExceededCount)
			return nil, &models.ErrorResponse{
				Error:   "quota_exhausted",
				Service: serviceName,
				Message: fmt.Sprintf("All %s tokens have exhausted their monthly quota. Try an alternative service.", serviceName),
			}, nil
		}

		log.Printf("[REQUEST-%d] ERROR no_available_token service=%s", reqID, serviceName)
		return nil, &models.ErrorResponse{
			Error:        "no_available_token",
			Message:      fmt.Sprintf("No available token for %s", serviceName),
			Alternatives: r.getAlternatives(serviceName),
		}, nil
	}

	// Try each available token with fallback
	var lastAPIError *handlers.APIError
	var originalTokenID *int
	fallbackUsed := false

	for i, token := range availableTokens {
		if i > 0 {
			fallbackUsed = true
			originalTokenID = &availableTokens[0].ID
			log.Printf("[REQUEST-%d] FALLBACK service=%s attempt=%d token_id=%d", reqID, serviceName, i+1, token.ID)
		}

		// Atomically select and increment token
		selectedToken, err := r.tokenRepo.SelectAndIncrementToken(serviceName)
		if err != nil {
			log.Printf("[REQUEST-%d] ERROR select_token_failed service=%s token_id=%d err=%v", reqID, serviceName, token.ID, err)
			continue
		}

		log.Printf("[REQUEST-%d] TOKEN_SELECTED service=%s token_id=%d quota_after=%d",
			reqID, serviceName, selectedToken.ID, selectedToken.MonthlyLimit-selectedToken.UsedThisMonth)

		// Perform search
		response, apiErr := service.Search(query, selectedToken.Token)
		responseTime := int(time.Since(startTime).Milliseconds())

		if apiErr != nil {
			lastAPIError = apiErr

			// Update token health status based on error type
			if apiErr.Type == handlers.ErrorTypeRateLimit {
				log.Printf("[REQUEST-%d] RATE_LIMIT service=%s token_id=%d retry_after=%d",
					reqID, serviceName, selectedToken.ID, apiErr.RetryAfter)
				r.tokenRepo.UpdateTokenHealthStatus(selectedToken.ID, models.HealthStatusRateLimit, apiErr.RetryAfter)
				r.tokenRepo.IncrementFailureCount(selectedToken.ID)

				// Record metric
				status := "rate_limit"
				_ = r.metricsRepo.RecordRequestWithStatus(serviceName, &selectedToken.ID, false, responseTime, &status, &apiErr.HTTPStatus, &apiErr.RetryAfter, false, nil)

				// Try next token
				continue
			}

			if apiErr.Type == handlers.ErrorTypeQuotaExceeded {
				log.Printf("[REQUEST-%d] QUOTA_EXCEEDED service=%s token_id=%d",
					reqID, serviceName, selectedToken.ID)
				r.tokenRepo.UpdateTokenHealthStatus(selectedToken.ID, models.HealthStatusFreeLimitOut, 0)
				r.tokenRepo.SyncTokenCounter(selectedToken.ID, selectedToken.MonthlyLimit)

				// Record metric
				status := "quota_exceeded"
				_ = r.metricsRepo.RecordRequestWithStatus(serviceName, &selectedToken.ID, false, responseTime, &status, &apiErr.HTTPStatus, nil, false, nil)

				// Try next token
				continue
			}

			// Other error - record and continue
			status := "error"
			_ = r.metricsRepo.RecordRequestWithStatus(serviceName, &selectedToken.ID, false, responseTime, &status, &apiErr.HTTPStatus, nil, false, nil)
			log.Printf("[REQUEST-%d] ERROR search_failed service=%s token_id=%d err=%v",
				reqID, serviceName, selectedToken.ID, apiErr.Message)
			continue
		}

		// Success!
		// If token was previously rate_limited, restore to active
		if selectedToken.HealthStatus == models.HealthStatusRateLimit {
			r.tokenRepo.UpdateTokenHealthStatus(selectedToken.ID, models.HealthStatusActive, 0)
			log.Printf("[REQUEST-%d] TOKEN_RECOVERED service=%s token_id=%d", reqID, serviceName, selectedToken.ID)
		}

		// Calculate request cost based on service and response
		// Default cost is 1, but some services charge based on results returned
		requestCost := 1
		switch serviceName {
		case "tavily":
			// Tavily charges based on max_results (default 10 in handler)
			requestCost = 10
		case "exa":
			// Exa charges based on numResults (default 10 in handler)
			requestCost = 10
		case "context7":
			// Context7 charges based on limit (default 10 in handler)
			requestCost = 10
		case "brave":
			// Brave charges per query regardless of count
			requestCost = 1
		}

		// Update token usage by calculated cost (instead of 1)
		// Note: SelectAndIncrementToken already incremented by 1, so we need to adjust
		if requestCost > 1 {
			_ = r.tokenRepo.UpdateUsage(selectedToken.ID, requestCost-1)
			log.Printf("[REQUEST-%d] COST_ADJUSTED service=%s token_id=%d cost=%d",
				reqID, serviceName, selectedToken.ID, requestCost)
		}

		// Record success metric
		status := "success"
		fallbackFromTokenID := originalTokenID
		_ = r.metricsRepo.RecordRequestWithStatus(serviceName, &selectedToken.ID, false, responseTime, &status, nil, nil, fallbackUsed, fallbackFromTokenID)

		log.Printf("[REQUEST-%d] COMPLETE service=%s token_id=%d duration_ms=%d results=%d fallback=%v",
			reqID, serviceName, selectedToken.ID, responseTime, len(response.Results), fallbackUsed)

		return response, nil, nil
	}

	// All tokens failed
	if lastAPIError != nil {
		if lastAPIError.Type == handlers.ErrorTypeRateLimit {
			log.Printf("[REQUEST-%d] ERROR all_tokens_rate_limited service=%s", reqID, serviceName)
			return nil, &models.ErrorResponse{
				Error:   "rate_limit_exceeded",
				Service: serviceName,
				Message: fmt.Sprintf("All %s tokens are rate-limited. Retry after %d seconds.", serviceName, lastAPIError.RetryAfter),
			}, nil
		}

		if lastAPIError.Type == handlers.ErrorTypeQuotaExceeded {
			log.Printf("[REQUEST-%d] ERROR all_tokens_quota_exceeded service=%s", reqID, serviceName)
			return nil, &models.ErrorResponse{
				Error:   "quota_exhausted",
				Service: serviceName,
				Message: fmt.Sprintf("All %s tokens have exhausted their monthly quota. Try an alternative service.", serviceName),
			}, nil
		}
	}

	log.Printf("[REQUEST-%d] ERROR all_tokens_failed service=%s", reqID, serviceName)
	return nil, &models.ErrorResponse{
		Error:   "all_tokens_failed",
		Service: serviceName,
		Message: "All tokens for this service failed",
	}, nil
}

// min returns the minimum of two integers
func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// getAlternatives returns alternative services for a given service
func (r *Router) getAlternatives(serviceName string) []string {
	return r.serviceNames[serviceName]
}

// GetAllServices returns all registered service names
func (r *Router) GetAllServices() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()

	services := make([]string, 0, len(r.services))
	for name := range r.services {
		services = append(services, name)
	}
	return services
}

// CalculateRequestCost calculates the API cost based on request parameters
// Different APIs count requests differently based on limit/max_results/numResults parameters
func CalculateRequestCost(service string, requestBody []byte) int {
	var req map[string]interface{}
	if err := json.Unmarshal(requestBody, &req); err != nil {
		return 1 // Default to 1 if parsing fails
	}

	// Check for various limit parameter names
	switch service {
	case "tavily":
		if maxResults, ok := req["max_results"].(float64); ok && maxResults > 0 {
			return int(maxResults)
		}
	case "exa":
		if numResults, ok := req["numResults"].(float64); ok && numResults > 0 {
			return int(numResults)
		}
	case "brave":
		// Brave uses query params, not body
		return 1
	case "context7":
		if limit, ok := req["limit"].(float64); ok && limit > 0 {
			return int(limit)
		}
	default:
		// Generic check for "limit" parameter
		if limit, ok := req["limit"].(float64); ok && limit > 0 {
			return int(limit)
		}
	}

	return 1 // Default to 1
}

// UpdateTokenUsageByCost updates token usage by a calculated cost
func (r *Router) UpdateTokenUsageByCost(tokenID int, cost int) error {
	return r.tokenRepo.UpdateUsage(tokenID, cost)
}
