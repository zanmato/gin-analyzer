package common

import "time"

// Metadata represents common metadata used across packages
type Metadata struct {
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	Version   int       `json:"version"`
}

// Status represents a common status enum
type Status int

const (
	StatusActive Status = iota
	StatusInactive
	StatusPending
)