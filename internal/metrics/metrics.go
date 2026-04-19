package metrics

import (
	"sync"
	"time"

	"search-api-router/internal/database"
)

// MetricsService handles metrics collection and aggregation
type MetricsService struct {
	repo          *database.MetricsRepository
	retentionDays int
	mu            sync.RWMutex
	aggregated    map[string]*hourlyMetrics
}

// hourlyMetrics stores metrics aggregated by hour
type hourlyMetrics struct {
	timestamp    time.Time
	requestCount int
	cacheHits    int
	errorCount   int
	totalTimeMs  int
}

// NewMetricsService creates a new metrics service
func NewMetricsService(repo *database.MetricsRepository, retentionDays int) *MetricsService {
	return &MetricsService{
		repo:          repo,
		retentionDays: retentionDays,
		aggregated:    make(map[string]*hourlyMetrics),
	}
}

// Record records a metric
func (m *MetricsService) Record(service string, tokenID *int, cacheHit bool, responseTimeMs int, err error) error {
	return m.repo.RecordRequest(service, tokenID, cacheHit, responseTimeMs, nil)
}

// Aggregate aggregates metrics for the current hour
func (m *MetricsService) Aggregate(service string, cacheHit bool, responseTimeMs int, hasError bool) {
	m.mu.Lock()
	defer m.mu.Unlock()

	hourKey := time.Now().Truncate(time.Hour).Format(time.RFC3339)
	fullKey := service + "_" + hourKey

	if _, ok := m.aggregated[fullKey]; !ok {
		m.aggregated[fullKey] = &hourlyMetrics{
			timestamp: time.Now().Truncate(time.Hour),
		}
	}

	m.aggregated[fullKey].requestCount++
	if cacheHit {
		m.aggregated[fullKey].cacheHits++
	}
	if hasError {
		m.aggregated[fullKey].errorCount++
	}
	m.aggregated[fullKey].totalTimeMs += responseTimeMs
}

// GetSummary returns summary metrics
func (m *MetricsService) GetSummary(days int) ([]map[string]interface{}, error) {
	return m.repo.GetSummary(days)
}

// GetAggregated returns aggregated metrics for a service
func (m *MetricsService) GetAggregated(service string, days int) ([]map[string]interface{}, error) {
	return m.repo.GetAggregated(service, days)
}

// PurgeOld removes old metrics
func (m *MetricsService) PurgeOld() (int64, error) {
	return m.repo.PurgeOld(m.retentionDays)
}

// StartPurgeJob starts a background job to purge old metrics daily
func (m *MetricsService) StartPurgeJob() {
	ticker := time.NewTicker(24 * time.Hour)
	go func() {
		for range ticker.C {
			count, err := m.PurgeOld()
			if err != nil {
				// Log error
			} else {
				// Log success: purged %d metrics
				_ = count
			}
		}
	}()
}
