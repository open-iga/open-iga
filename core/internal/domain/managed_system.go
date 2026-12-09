package domain

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

var (
	ErrConnectorNotFound       = errors.New("connector not found")
	ErrConnectorNotOnboardable = errors.New("connector cannot be onboarded")
	ErrMissingRequiredEnvVars  = errors.New("required env variables are not set on the core")
	ErrManagedSystemNameExists = errors.New("managed system name already exists")
	ErrManagedSystemNotFound   = errors.New("managed system not found")
	ErrTenantNotFound          = errors.New("tenant not found")
	ErrAccountNotFound         = errors.New("account not found")
	ErrAccountConflict         = errors.New("the identity already has another account on this system")
	ErrEntitlementNotFound     = errors.New("entitlement not found")
	ErrEmptyOutput             = errors.New("connector returned an empty output")
	ErrUnknownOperation        = errors.New("unknown connector operation")
	ErrMissingOperationData    = errors.New("missing data for connector operation")
	ErrTenantNameExists        = errors.New("tenant name already exists in this managed system")
	ErrInvalidTenants          = errors.New("invalid tenants")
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

// ValidateNewTenants checks that a new system gets at least one tenant, and that no two tenants share an external id or a name.
func ValidateNewTenants(tenants []NewTenant) error {
	if len(tenants) == 0 {
		return fmt.Errorf("%w: a managed system needs at least one tenant", ErrInvalidTenants)
	}

	externalIds, names := map[string]bool{}, map[string]bool{}
	for _, tenant := range tenants {
		if strings.TrimSpace(tenant.ExternalId) == "" || strings.TrimSpace(tenant.Name) == "" {
			return fmt.Errorf("%w: a tenant needs an external id and a name", ErrInvalidTenants)
		}

		if externalIds[tenant.ExternalId] || names[tenant.Name] {
			return fmt.Errorf("%w: tenant %q (%s) is given twice", ErrInvalidTenants, tenant.Name, tenant.ExternalId)
		}

		externalIds[tenant.ExternalId], names[tenant.Name] = true, true
	}

	return nil
}

// Account is an identity's managed account on a system tenant. ExternalId is empty until it is provisioned.
type Account struct {
	Id         string
	TenantId   string
	IdentityId string
	ExternalId string
	Enabled    bool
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
	TenantId      uuid.UUID
	IdentityId    uuid.UUID
	EntitlementId uuid.UUID
	// Cursor is the page to read; empty means the first page. Only discover and identity list use it.
	Cursor string
}

// needsExistingAccount is false for the operations does not require account level permissions
func needsExistingAccount(kind ConnectorKind, action string) bool {
	switch kind {
	case AccountActionKind:
		return action != "create" && action != "list"
	case EntitlementKind:
		return action != "discover"
	case IdentityKind:
		return false
	}
	return true
}

// NeedsAccount is true when the ref has a identity id and the operation require account level info;
// both account and entitlement operation requires account level info, excpet a few in both
func (r OperationRef) NeedsAccount(kind ConnectorKind, action string) bool {
	return r.IdentityId != uuid.Nil && needsExistingAccount(kind, action)
}

// NeedsEntitlement is true when the ref names an entitlement and the operation grants or revokes it.
func (r OperationRef) NeedsEntitlement(kind ConnectorKind, action string) bool {
	return r.EntitlementId != uuid.Nil && needsEntitlement(kind, action)
}

// needsEntitlement is true for the operations that grant or revoke one.
func needsEntitlement(kind ConnectorKind, action string) bool {
	return kind == EntitlementKind && (action == "grant" || action == "revoke")
}
