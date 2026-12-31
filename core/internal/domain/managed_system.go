package domain

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

var (
	ErrConnectorNotFound        = errors.New("connector not found")
	ErrConnectorNotOnboardable  = errors.New("connector cannot be onboarded")
	ErrMissingRequiredEnvVars   = errors.New("required env variables are not set on the core")
	ErrManagedSystemNameExists  = errors.New("managed system name already exists")
	ErrManagedSystemNotFound    = errors.New("managed system not found")
	ErrTenantNotFound           = errors.New("tenant not found")
	ErrEmptyOutput              = errors.New("connector returned an empty output")
	ErrUnknownOperation         = errors.New("unknown connector operation")
	ErrMissingOperationData     = errors.New("missing data for connector operation")
	ErrTenantNameExists         = errors.New("tenant name already exists in this managed system")
	ErrInvalidTenants           = errors.New("invalid tenants")
	ErrTenantEnvSuffixCollision = errors.New("tenant external ids collide when normalized for env vars")
)

type ManagedSystem struct {
	Id            string
	Name          string
	ConnectorUrl  string
	ConnectorHash string
	ConnectorSpec *ConnectorSpec
	CreatedAt     time.Time
}

type ManagedSystemTenant struct {
	Id              string
	ManagedSystemId string
	ExternalId      string
	Name            string
	CreatedAt       time.Time
}

// NewTenant is a tenant that is saved together with a new managed system.
type NewTenant struct {
	ExternalId string
	Name       string
}

// ValidateNewTenants checks that a new system gets at least one tenant, and that no two tenants share an external id, name, or normalized env var suffix.
func ValidateNewTenants(tenants []NewTenant) error {
	if len(tenants) == 0 {
		return fmt.Errorf("%w: a managed system needs at least one tenant", ErrInvalidTenants)
	}

	externalIds, names, suffixes := map[string]bool{}, map[string]bool{}, map[string]string{}
	for _, tenant := range tenants {
		if strings.TrimSpace(tenant.ExternalId) == "" || strings.TrimSpace(tenant.Name) == "" {
			return fmt.Errorf("%w: a tenant needs an external id and a name", ErrInvalidTenants)
		}

		if externalIds[tenant.ExternalId] || names[tenant.Name] {
			return fmt.Errorf("%w: tenant %q (%s) is given twice", ErrInvalidTenants, tenant.Name, tenant.ExternalId)
		}

		suffix := NormalizeTenantEnvSuffix(tenant.ExternalId)
		if existing, exists := suffixes[suffix]; exists {
			return fmt.Errorf("%w: %w: tenants %q and %q both normalize to %q", ErrInvalidTenants, ErrTenantEnvSuffixCollision, existing, tenant.ExternalId, suffix)
		}

		externalIds[tenant.ExternalId], names[tenant.Name], suffixes[suffix] = true, true, tenant.ExternalId
	}

	return nil
}

// CheckTenantEnvSuffixCollision returns ErrTenantEnvSuffixCollision when externalId normalizes
// to the same env var suffix as a different existing tenant in the same managed system.
func CheckTenantEnvSuffixCollision(existing []*ManagedSystemTenant, externalId string) error {
	suffix := NormalizeTenantEnvSuffix(externalId)
	for _, tenant := range existing {
		if tenant.ExternalId == externalId {
			continue
		}

		if NormalizeTenantEnvSuffix(tenant.ExternalId) == suffix {
			return fmt.Errorf("%w: tenant %q collides with existing tenant %q (both normalize to %q)", ErrTenantEnvSuffixCollision, externalId, tenant.ExternalId, suffix)
		}
	}

	return nil
}

// Account is an account on a system tenant, as account discovery finds it. Email is empty when the system has none.
type Account struct {
	Id         string
	TenantId   string
	Resource   string // the connector resource that holds it
	ExternalId string // its id in the target system
	Email      string
	Enabled    bool
	Kind       AccountKind
}

// EntitlementCatalog is one row of the catalog: something a connector resource of a tenant can grant, as found by discovery.
type EntitlementCatalog struct {
	Id              string
	ManagedSystemId string
	TenantId        string
	Resource        string // the connector resource that offers it
	ExternalId      string // its id in the target system, which grant and revoke send
	DisplayName     string
	Description     string
	Metadata        Metadata
}

// EntitlementSearch picks entitlements of the catalog; an empty field matches all.
type EntitlementSearch struct {
	// Query is part of the display name or of the external id, in any case.
	Query           string
	ManagedSystemId uuid.UUID
	TenantId        uuid.UUID
	Resource        string
	Limit           int32
	Offset          int32
}

// OperationRef is all a caller says about a call: which rows to use. Everything the connector
// receives is loaded from these rows.
type OperationRef struct {
	TenantId uuid.UUID
	// Cursor is the page to read; empty means the first page. Only discover and identity list use it.
	Cursor string
}
