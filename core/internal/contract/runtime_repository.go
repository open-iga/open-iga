package contract

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/open-iga/core/internal/domain"
)

type IdentityRepository interface {
	FindOrCreateWithRole(ctx context.Context, user *domain.OauthUser, role string) (*domain.Identity, error)
	GetRolesByIdentityId(ctx context.Context, identityId uuid.UUID) (*domain.IdentityRole, error)
	UpsertRoleByIdentityId(ctx context.Context, identityId uuid.UUID, role string) (*domain.IdentityRole, error)
	HasAdmin(ctx context.Context) (bool, error)
	GetIdentityById(ctx context.Context, identityId uuid.UUID) (*domain.Identity, error)
	// SaveSourceIdentity saves a person of a source tenant and links it to an identity; repeating it only refreshes the rows.
	// It returns domain.ErrIdentityLinkedToOtherSourcePerson when a new person has the email of another person of the tenant.
	SaveSourceIdentity(ctx context.Context, tenantId uuid.UUID, person domain.SourceIdentity) error
}

type SessionRepository interface {
	Create(ctx context.Context, identity *domain.Identity) (*domain.Session, error)
	FindBySessionId(ctx context.Context, sessionId string) (*domain.Identity, *domain.Session, error)
	DeactivateBySessionId(ctx context.Context, sessionId string) (*domain.Session, error)
	DeactivateByIdentityId(ctx context.Context, identityId uuid.UUID) (*domain.Session, error)
	FindActiveSessionByIdentityId(ctx context.Context, identityId uuid.UUID) (*domain.Session, error)
}

type ManagedSystemRepository interface {
	// CreateManagedSystem saves the system together with its tenants; either all are saved or none.
	CreateManagedSystem(ctx context.Context, name string, connectorUrl string, connectorHash string, spec *domain.ConnectorSpec, tenants []domain.NewTenant) (*domain.ManagedSystem, error)
	GetManagedSystem(ctx context.Context, managedSystemID string) (*domain.ManagedSystem, error)
	GetManagedSystemByName(ctx context.Context, name string) (*domain.ManagedSystem, error)
	ListManagedSystems(ctx context.Context) ([]*domain.ManagedSystem, error)
	CreateManagedSystemTenant(ctx context.Context, managedSystemID string, externalID string, name string) (tenant *domain.ManagedSystemTenant, created bool, err error)
	GetManagedSystemTenant(ctx context.Context, tenantId uuid.UUID) (*domain.ManagedSystemTenant, error)
	ListManagedSystemTenants(ctx context.Context, managedSystemID string) ([]*domain.ManagedSystemTenant, error)
}

type AccountRepository interface {
	// UpsertDiscoveredAccount saves what account discovery found for a resource of a tenant; repeating it updates the row.
	UpsertDiscoveredAccount(ctx context.Context, tenantId uuid.UUID, resource string, listed domain.ListedAccount) (*domain.Account, error)
	// ListIdentityDrift lists the enabled human accounts seen since seenSince whose owner left the HR source or that have no owner.
	// Rows that a sync or discovery did not find since seenSince count as gone.
	ListIdentityDrift(ctx context.Context, seenSince time.Time) ([]domain.IdentityDriftFinding, error)
}

type EntitlementCatalogRepository interface {
	// SearchEntitlementCatalog returns one page, sorted by display name, and the number of entitlements that match in all.
	SearchEntitlementCatalog(ctx context.Context, search domain.EntitlementSearch) (entitlements []*domain.EntitlementCatalog, total int64, err error)
	// UpsertEntitlementCatalog saves what discovery found for a resource of a tenant; repeating it updates the row.
	UpsertEntitlementCatalog(ctx context.Context, tenantId uuid.UUID, resource string, discovered domain.DiscoveredEntitlement) (*domain.EntitlementCatalog, error)
}

type Repository struct {
	AccountRepository            AccountRepository
	EntitlementCatalogRepository EntitlementCatalogRepository
	IdentityRepository           IdentityRepository
	SessionRepository            SessionRepository
	ManagedSystemRepository      ManagedSystemRepository
}
