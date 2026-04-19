package models

import "time"

// Session represents a web panel session
type Session struct {
	ID           int
	SessionToken string
	CreatedAt    time.Time
	LastActivity time.Time
}
