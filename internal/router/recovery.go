package router

import (
	"log"
	"sync"
	"time"

	"search-api-router/internal/database"
	"search-api-router/internal/handlers"
	"search-api-router/pkg/models"
)

// DailyRecoveryChecker handles daily recovery checks for tokens with free_limit_out status
type DailyRecoveryChecker struct {
	tokenRepo *database.TokenRepository
	services  map[string]handlers.Service
	mu        sync.RWMutex
	stopChan  chan struct{}
	ticker    *time.Ticker
}

// NewDailyRecoveryChecker creates a new recovery checker
func NewDailyRecoveryChecker(
	tokenRepo *database.TokenRepository,
) *DailyRecoveryChecker {
	return &DailyRecoveryChecker{
		tokenRepo: tokenRepo,
		services:  make(map[string]handlers.Service),
		stopChan:  make(chan struct{}),
	}
}

// SetService sets a service handler for recovery checks
func (c *DailyRecoveryChecker) SetService(name string, service handlers.Service) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.services[name] = service
}

// GetService returns a service handler by name
func (c *DailyRecoveryChecker) GetService(name string) (handlers.Service, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	service, ok := c.services[name]
	return service, ok
}

// GetTokensNeedingRecovery returns tokens that need recovery check
func (c *DailyRecoveryChecker) GetTokensNeedingRecovery(service string) ([]*models.Token, error) {
	// Use default 24 hour interval
	intervalHours := 24
	return c.tokenRepo.GetTokensNeedingRecovery(service, intervalHours)
}

// CheckTokenRecovery performs a recovery check on a single token
func (c *DailyRecoveryChecker) CheckTokenRecovery(token *models.Token) bool {
	service, ok := c.services[token.Service]
	if !ok {
		log.Printf("[RECOVERY] ERROR service_not_found service=%s token_id=%d", token.Service, token.ID)
		return false
	}

	log.Printf("[RECOVERY] CHECK service=%s token_id=%d", token.Service, token.ID)

	// Perform a minimal test search
	response, apiErr := service.Search("test", token.Token)
	if apiErr != nil {
		log.Printf("[RECOVERY] FAILED service=%s token_id=%d err=%v", token.Service, token.ID, apiErr.Message)
		// Update last_recovery_check but keep status unchanged
		_ = c.tokenRepo.UpdateLastRecoveryCheck(token.ID)
		return false
	}

	// Recovery successful!
	log.Printf("[RECOVERY] SUCCESS service=%s token_id=%d results=%d", token.Service, token.ID, len(response.Results))

	// Reset counters and restore to active
	_ = c.tokenRepo.SyncTokenCounter(token.ID, 0)
	_ = c.tokenRepo.UpdateTokenHealthStatus(token.ID, models.HealthStatusActive, 0)
	_ = c.tokenRepo.UpdateLastRecoveryCheck(token.ID)
	_ = c.tokenRepo.ResetFailureCount(token.ID)

	return true
}

// RunRecoveryCheck performs recovery checks for all tokens of a service
func (c *DailyRecoveryChecker) RunRecoveryCheck(service string) {
	tokens, err := c.GetTokensNeedingRecovery(service)
	if err != nil {
		log.Printf("[RECOVERY] ERROR failed_to_get_tokens service=%s err=%v", service, err)
		return
	}

	if len(tokens) == 0 {
		log.Printf("[RECOVERY] INFO no_tokens_needing_recovery service=%s", service)
		return
	}

	log.Printf("[RECOVERY] START service=%s tokens_to_check=%d", service, len(tokens))

	successCount := 0
	for i, token := range tokens {
		if c.CheckTokenRecovery(token) {
			successCount++
		}

		// Space out requests (1 second between each)
		if i < len(tokens)-1 {
			select {
			case <-time.After(1 * time.Second):
			case <-c.stopChan:
				log.Printf("[RECOVERY] STOPPED service=%s", service)
				return
			}
		}
	}

	log.Printf("[RECOVERY] COMPLETE service=%s success=%d total=%d", service, successCount, len(tokens))
}

// StartRecoveryJob starts the background recovery job
func (c *DailyRecoveryChecker) StartRecoveryJob(interval time.Duration) {
	c.ticker = time.NewTicker(interval)
	go func() {
		for {
			select {
			case <-c.ticker.C:
				c.runAllRecoveryChecks()
			case <-c.stopChan:
				c.ticker.Stop()
				log.Printf("[RECOVERY] Job stopped")
				return
			}
		}
	}()
	log.Printf("[RECOVERY] Job started with interval=%v", interval)
}

// runAllRecoveryChecks runs recovery checks for all services
func (c *DailyRecoveryChecker) runAllRecoveryChecks() {
	c.mu.RLock()
	services := make([]string, 0, len(c.services))
	for name := range c.services {
		services = append(services, name)
	}
	c.mu.RUnlock()

	for _, service := range services {
		c.RunRecoveryCheck(service)
	}
}

// Stop stops the recovery job
func (c *DailyRecoveryChecker) Stop() {
	close(c.stopChan)
	if c.ticker != nil {
		c.ticker.Stop()
	}
}
