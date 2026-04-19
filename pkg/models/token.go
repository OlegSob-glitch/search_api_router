package models

import "time"

// HealthStatus constants
const (
	HealthStatusUntested = "untested"
	HealthStatusActive   = "active"
	HealthStatusInactive = "inactive"
	HealthStatusError    = "error"
)

// Token represents an API token for a search service
type Token struct {
	ID            int
	Service       string
	Token         string
	MonthlyLimit  int
	UsedThisMonth int
	LastUsed      *time.Time
	IsActive      bool
	HealthStatus  string
	CreatedAt     time.Time
}

// RemainingQuota returns the remaining quota for this token
func (t *Token) RemainingQuota() int {
	return t.MonthlyLimit - t.UsedThisMonth
}

// IsExhausted returns true if the token has no remaining quota
func (t *Token) IsExhausted() bool {
	return t.RemainingQuota() <= 0
}
