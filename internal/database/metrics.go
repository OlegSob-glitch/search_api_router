package database

import (
	"database/sql"
	"time"

	"search-api-router/pkg/models"
)

// Metric represents a metrics record
type Metric struct {
	ID                  int
	Timestamp           time.Time
	Service             string
	TokenID             *int
	RequestCount        int
	CacheHit            bool
	ResponseTimeMs      *int
	Error               *string
	RequestStatus       *string
	ResponseCode        *int
	RetryAfter          *int
	FallbackUsed        bool
	FallbackFromTokenID *int
}

// MetricsRepository handles metrics-related database operations
type MetricsRepository struct {
	db *sql.DB
}

// NewMetricsRepository creates a new metrics repository
func NewMetricsRepository(db *sql.DB) *MetricsRepository {
	return &MetricsRepository{db: db}
}

// Create inserts a new metric record
func (r *MetricsRepository) Create(metric *Metric) error {
	query := `
		INSERT INTO metrics (timestamp, service, token_id, request_count, cache_hit, response_time_ms, error, request_status, response_code, retry_after, fallback_used, fallback_from_token_id)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`
	result, err := r.db.Exec(query,
		metric.Timestamp,
		metric.Service,
		metric.TokenID,
		metric.RequestCount,
		metric.CacheHit,
		metric.ResponseTimeMs,
		metric.Error,
		metric.RequestStatus,
		metric.ResponseCode,
		metric.RetryAfter,
		metric.FallbackUsed,
		metric.FallbackFromTokenID,
	)
	if err != nil {
		return err
	}

	id, err := result.LastInsertId()
	if err != nil {
		return err
	}
	metric.ID = int(id)

	return nil
}

// GetByService retrieves metrics for a specific service within a time range
func (r *MetricsRepository) GetByService(service string, startTime, endTime time.Time) ([]*Metric, error) {
	query := `
		SELECT id, timestamp, service, token_id, request_count, cache_hit, response_time_ms, error
		FROM metrics
		WHERE service = ? AND timestamp BETWEEN ? AND ?
		ORDER BY timestamp DESC
	`
	rows, err := r.db.Query(query, service, startTime, endTime)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var metrics []*Metric
	for rows.Next() {
		metric := &Metric{}
		err := rows.Scan(
			&metric.ID,
			&metric.Timestamp,
			&metric.Service,
			&metric.TokenID,
			&metric.RequestCount,
			&metric.CacheHit,
			&metric.ResponseTimeMs,
			&metric.Error,
		)
		if err != nil {
			return nil, err
		}
		metrics = append(metrics, metric)
	}
	return metrics, rows.Err()
}

// GetAggregated retrieves aggregated metrics grouped by hour
func (r *MetricsRepository) GetAggregated(service string, days int) ([]map[string]interface{}, error) {
	query := `
		SELECT 
			strftime('%Y-%m-%d %H:00:00', timestamp) as hour,
			COUNT(*) as total_requests,
			SUM(request_count) as total_count,
			SUM(CASE WHEN cache_hit = 1 THEN 1 ELSE 0 END) as cache_hits,
			AVG(response_time_ms) as avg_response_time,
			SUM(CASE WHEN error IS NOT NULL THEN 1 ELSE 0 END) as error_count
		FROM metrics
		WHERE service = ? AND timestamp >= datetime('now', '-' || ? || ' days')
		GROUP BY hour
		ORDER BY hour DESC
	`
	rows, err := r.db.Query(query, service, days)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var results []map[string]interface{}
	for rows.Next() {
		result := make(map[string]interface{})
		var hour string
		var totalRequests, totalCount, cacheHits, errorCount int
		var avgResponseTime sql.NullFloat64
		err := rows.Scan(
			&hour,
			&totalRequests,
			&totalCount,
			&cacheHits,
			&avgResponseTime,
			&errorCount,
		)
		if err != nil {
			return nil, err
		}
		result["hour"] = hour
		result["total_requests"] = totalRequests
		result["total_count"] = totalCount
		result["cache_hits"] = cacheHits
		if avgResponseTime.Valid {
			result["avg_response_time"] = avgResponseTime.Float64
		} else {
			result["avg_response_time"] = 0
		}
		result["error_count"] = errorCount
		results = append(results, result)
	}
	return results, rows.Err()
}

// GetSummary retrieves summary statistics for all services
func (r *MetricsRepository) GetSummary(days int) ([]map[string]interface{}, error) {
	query := `
		SELECT 
			service,
			COUNT(*) as total_requests,
			SUM(CASE WHEN cache_hit = 1 THEN 1 ELSE 0 END) as cache_hits,
			AVG(response_time_ms) as avg_response_time,
			SUM(CASE WHEN error IS NOT NULL THEN 1 ELSE 0 END) as error_count
		FROM metrics
		WHERE timestamp >= datetime('now', '-' || ? || ' days')
		GROUP BY service
	`
	rows, err := r.db.Query(query, days)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var results []map[string]interface{}
	for rows.Next() {
		result := make(map[string]interface{})
		var service string
		var totalRequests, cacheHits, errorCount int
		var avgResponseTime sql.NullFloat64
		err := rows.Scan(
			&service,
			&totalRequests,
			&cacheHits,
			&avgResponseTime,
			&errorCount,
		)
		if err != nil {
			return nil, err
		}
		result["service"] = service
		result["total_requests"] = totalRequests
		result["cache_hits"] = cacheHits
		if avgResponseTime.Valid {
			result["avg_response_time"] = avgResponseTime.Float64
		} else {
			result["avg_response_time"] = 0
		}
		result["error_count"] = errorCount
		results = append(results, result)
	}
	return results, rows.Err()
}

// PurgeOld removes metrics older than the specified days
func (r *MetricsRepository) PurgeOld(days int) (int64, error) {
	query := `DELETE FROM metrics WHERE timestamp < datetime('now', '-' || ? || ' days')`
	result, err := r.db.Exec(query, days)
	if err != nil {
		return 0, err
	}
	return result.RowsAffected()
}

// RecordRequest creates a metric record for a request (legacy method)
func (r *MetricsRepository) RecordRequest(service string, tokenID *int, cacheHit bool, responseTimeMs int, err *models.ErrorResponse) error {
	var errorStr *string
	if err != nil {
		s := err.Error
		errorStr = &s
	}

	metric := &Metric{
		Timestamp:      time.Now(),
		Service:        service,
		TokenID:        tokenID,
		RequestCount:   1,
		CacheHit:       cacheHit,
		ResponseTimeMs: &responseTimeMs,
		Error:          errorStr,
	}

	return r.Create(metric)
}

// RecordRequestWithStatus creates a metric record with request status information
func (r *MetricsRepository) RecordRequestWithStatus(
	service string,
	tokenID *int,
	cacheHit bool,
	responseTimeMs int,
	requestStatus *string,
	responseCode *int,
	retryAfter *int,
	fallbackUsed bool,
	fallbackFromTokenID *int,
) error {
	metric := &Metric{
		Timestamp:           time.Now(),
		Service:             service,
		TokenID:             tokenID,
		RequestCount:        1,
		CacheHit:            cacheHit,
		ResponseTimeMs:      &responseTimeMs,
		RequestStatus:       requestStatus,
		ResponseCode:        responseCode,
		RetryAfter:          retryAfter,
		FallbackUsed:        fallbackUsed,
		FallbackFromTokenID: fallbackFromTokenID,
	}

	return r.Create(metric)
}

// GetRecentRequestLogs retrieves recent request logs with all details
func (r *MetricsRepository) GetRecentRequestLogs(limit int) ([]map[string]interface{}, error) {
	query := `
		SELECT
			id, timestamp, service, token_id, request_count, cache_hit, response_time_ms, error,
			request_status, response_code, retry_after, fallback_used, fallback_from_token_id
		FROM metrics
		ORDER BY timestamp DESC
		LIMIT ?
	`
	rows, err := r.db.Query(query, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var logs []map[string]interface{}
	for rows.Next() {
		log := make(map[string]interface{})
		var id int
		var timestamp string
		var service, requestStatus sql.NullString
		var tokenID, requestCount, responseTimeMs, responseCode, retryAfter, fallbackFromTokenID sql.NullInt64
		var cacheHit, fallbackUsed bool
		var errorStr sql.NullString

		err := rows.Scan(
			&id,
			&timestamp,
			&service,
			&tokenID,
			&requestCount,
			&cacheHit,
			&responseTimeMs,
			&errorStr,
			&requestStatus,
			&responseCode,
			&retryAfter,
			&fallbackUsed,
			&fallbackFromTokenID,
		)
		if err != nil {
			return nil, err
		}

		log["id"] = id
		log["timestamp"] = timestamp
		log["service"] = service.String
		log["token_id"] = tokenID.Int64
		log["request_status"] = requestStatus.String
		log["response_time_ms"] = responseTimeMs.Int64
		log["fallback_used"] = fallbackUsed

		if responseCode.Valid {
			log["response_code"] = responseCode.Int64
		} else {
			log["response_code"] = "-"
		}

		if errorStr.Valid {
			log["error"] = errorStr.String
		} else {
			log["error"] = "-"
		}

		if fallbackFromTokenID.Valid {
			log["fallback_from_token_id"] = fallbackFromTokenID.Int64
		} else {
			log["fallback_from_token_id"] = "-"
		}

		logs = append(logs, log)
	}
	return logs, rows.Err()
}
