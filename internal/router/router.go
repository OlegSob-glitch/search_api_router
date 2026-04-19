package router

import (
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

// Search performs a search using the specified service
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

	// Atomically select token with most remaining quota and increment usage
	// This prevents race conditions in parallel requests
	token, err := r.tokenRepo.SelectAndIncrementToken(serviceName)
	if err != nil {
		// Check if it's an exhaustion error
		if tokenExhaustedErr := r.checkTokenExhaustion(serviceName); tokenExhaustedErr != nil {
			log.Printf("[REQUEST-%d] ERROR token_exhausted service=%s err=%v", reqID, serviceName, tokenExhaustedErr)
			return nil, &models.ErrorResponse{
				Error:        "token_exhausted",
				Service:      serviceName,
				Message:      fmt.Sprintf("All %s tokens exhausted for this month", serviceName),
				Alternatives: r.getAlternatives(serviceName),
			}, nil
		}

		log.Printf("[REQUEST-%d] ERROR no_available_token service=%s err=%v", reqID, serviceName, err)
		return nil, &models.ErrorResponse{
			Error:        "no_available_token",
			Message:      fmt.Sprintf("No available token for %s", serviceName),
			Alternatives: r.getAlternatives(serviceName),
		}, nil
	}

	log.Printf("[REQUEST-%d] TOKEN_ATOMIC service=%s token_id=%d quota_after=%d",
		reqID, serviceName, token.ID, token.MonthlyLimit-token.UsedThisMonth)

	// Perform search
	response, err := service.Search(query, token.Token)
	if err != nil {
		// Record error metric
		_ = r.metricsRepo.RecordRequest(serviceName, &token.ID, false, int(time.Since(startTime).Milliseconds()), &models.ErrorResponse{
			Error:   "search_error",
			Message: err.Error(),
		})

		log.Printf("[REQUEST-%d] ERROR search_failed service=%s token_id=%d err=%v duration_ms=%d",
			reqID, serviceName, token.ID, err, time.Since(startTime).Milliseconds())

		return nil, &models.ErrorResponse{
			Error:   "search_failed",
			Service: serviceName,
			Message: err.Error(),
		}, err
	}

	// Record success metric
	responseTime := int(time.Since(startTime).Milliseconds())
	_ = r.metricsRepo.RecordRequest(serviceName, &token.ID, false, responseTime, nil)

	log.Printf("[REQUEST-%d] COMPLETE service=%s token_id=%d duration_ms=%d results=%d",
		reqID, serviceName, token.ID, responseTime, len(response.Results))

	return response, nil, nil
}

// checkTokenExhaustion checks if all tokens for a service are exhausted
func (r *Router) checkTokenExhaustion(serviceName string) error {
	tokens, err := r.tokenRepo.GetByService(serviceName)
	if err != nil {
		return err
	}

	for _, token := range tokens {
		if !token.IsExhausted() {
			return nil // At least one token has quota
		}
	}

	return fmt.Errorf("all tokens exhausted")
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
