package domain

import (
	"errors"
	"time"
)

var (
	ErrMultipleIdentitySources = errors.New("identity drift supports only one identity source system")
	ErrNoIdentitySource        = errors.New("identity drift needs an identity source system: add a source connector, for example Personio")
	ErrNoAccountSystem         = errors.New("identity drift needs at least one system with accounts: add a sink connector, for example AWS")
)

// IdentityDriftType says why an account is drift.
type IdentityDriftType string

const (
	// IdentityDriftOwnerLeft is an account whose owner is inactive in the HR source, or the last sync did not find.
	IdentityDriftOwnerLeft IdentityDriftType = "owner_left"
	// IdentityDriftNoOwner is an account whose email matches no person of the HR source.
	IdentityDriftNoOwner IdentityDriftType = "no_owner"
)

// IdentityDriftFinding is one enabled human account that has drift.
type IdentityDriftFinding struct {
	Type       IdentityDriftType `json:"type"`
	System     string            `json:"system"`
	Tenant     string            `json:"tenant"`
	Resource   string            `json:"resource"`
	ExternalId string            `json:"externalId"`
	Email      string            `json:"email"`
}

// IdentityDriftReport is the output of a drift run.
type IdentityDriftReport struct {
	DetectedAt time.Time              `json:"detectedAt"`
	Findings   []IdentityDriftFinding `json:"findings"`
}
