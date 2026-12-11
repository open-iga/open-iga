package application

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/open-iga/core/internal/domain"
	"github.com/open-iga/core/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

type discoveryMocks struct {
	managedSystem *testutil.MockManagedSystemRepository
}

func setupDiscoveryService(t *testing.T) (*DiscoveryService, discoveryMocks) {
	ctrl := gomock.NewController(t)
	mocks := discoveryMocks{
		managedSystem: testutil.NewMockManagedSystemRepository(ctrl),
	}

	return NewDiscoveryService(mocks.managedSystem, testutil.NewMockEntitlementCatalogRepository(ctrl)), mocks
}

func buildTenant(id uuid.UUID, name string) *domain.ManagedSystemTenant {
	return &domain.ManagedSystemTenant{Id: id.String(), ManagedSystemId: "system-1", Name: name}
}

func TestDiscoveryService_ListTargets(t *testing.T) {
	ctx := context.Background()
	firstTenantId, secondTenantId, awsTenantId := uuid.New(), uuid.New(), uuid.New()

	t.Run("a multi-tenant system gives one target per tenant and resource, a single-tenant system one per resource", func(t *testing.T) {
		svc, mocks := setupDiscoveryService(t)
		multiTenant := &domain.ManagedSystem{Id: "system-1", Name: "keycloak", ConnectorSpec: &domain.ConnectorSpec{
			Entitlements: map[string]domain.UserEntitlements{"role": {Discover: &domain.Operation{}}, "group": {Discover: &domain.Operation{}}},
		}}
		singleTenant := &domain.ManagedSystem{Id: "system-2", Name: "aws", ConnectorSpec: &domain.ConnectorSpec{
			Entitlements: map[string]domain.UserEntitlements{"iam-user": {Discover: &domain.Operation{}}},
		}}
		mocks.managedSystem.EXPECT().ListManagedSystems(ctx).Return([]*domain.ManagedSystem{multiTenant, singleTenant}, nil)
		mocks.managedSystem.EXPECT().ListManagedSystemTenants(ctx, "system-1").Return([]*domain.ManagedSystemTenant{buildTenant(firstTenantId, "realm-a"), buildTenant(secondTenantId, "realm-b")}, nil)
		mocks.managedSystem.EXPECT().ListManagedSystemTenants(ctx, "system-2").Return([]*domain.ManagedSystemTenant{buildTenant(awsTenantId, "production")}, nil)

		targets, err := svc.ListTargets(ctx, domain.EntitlementKind, "discover")

		require.NoError(t, err)
		assert.Equal(t, []domain.DiscoveryTarget{
			{SystemId: "system-1", SystemName: "keycloak", TenantId: firstTenantId, TenantName: "realm-a", Resource: "group"},
			{SystemId: "system-1", SystemName: "keycloak", TenantId: secondTenantId, TenantName: "realm-b", Resource: "group"},
			{SystemId: "system-1", SystemName: "keycloak", TenantId: firstTenantId, TenantName: "realm-a", Resource: "role"},
			{SystemId: "system-1", SystemName: "keycloak", TenantId: secondTenantId, TenantName: "realm-b", Resource: "role"},
			{SystemId: "system-2", SystemName: "aws", TenantId: awsTenantId, TenantName: "production", Resource: "iam-user"},
		}, targets)
	})

	t.Run("identity targets come only from the identity resources of source systems", func(t *testing.T) {
		svc, mocks := setupDiscoveryService(t)
		source := &domain.ManagedSystem{Id: "system-3", Name: "personio", ConnectorSpec: &domain.ConnectorSpec{
			Identities: map[string]domain.IdentityOperations{"employee": {List: &domain.Operation{}}},
		}}
		sink := &domain.ManagedSystem{Id: "system-2", Name: "aws", ConnectorSpec: &domain.ConnectorSpec{
			Entitlements: map[string]domain.UserEntitlements{"iam-user": {Discover: &domain.Operation{}}},
		}}
		mocks.managedSystem.EXPECT().ListManagedSystems(ctx).Return([]*domain.ManagedSystem{source, sink}, nil)
		mocks.managedSystem.EXPECT().ListManagedSystemTenants(ctx, "system-3").Return([]*domain.ManagedSystemTenant{buildTenant(firstTenantId, "acme")}, nil)

		targets, err := svc.ListTargets(ctx, domain.IdentityKind, "list")

		require.NoError(t, err)
		assert.Equal(t, []domain.DiscoveryTarget{
			{SystemId: "system-3", SystemName: "personio", TenantId: firstTenantId, TenantName: "acme", Resource: "employee"},
		}, targets)
	})

	t.Run("a resource that does not declare the action is skipped", func(t *testing.T) {
		svc, mocks := setupDiscoveryService(t)
		grantOnly := &domain.ManagedSystem{Id: "system-1", Name: "aws", ConnectorSpec: &domain.ConnectorSpec{
			Entitlements: map[string]domain.UserEntitlements{"iam-user": {Grant: &domain.Operation{}}},
		}}
		mocks.managedSystem.EXPECT().ListManagedSystems(ctx).Return([]*domain.ManagedSystem{grantOnly}, nil)

		targets, err := svc.ListTargets(ctx, domain.EntitlementKind, "discover")

		require.NoError(t, err)
		assert.Empty(t, targets)
	})

	t.Run("a system without a connector spec is skipped", func(t *testing.T) {
		svc, mocks := setupDiscoveryService(t)
		mocks.managedSystem.EXPECT().ListManagedSystems(ctx).Return([]*domain.ManagedSystem{{Id: "system-1", Name: "broken"}}, nil)

		targets, err := svc.ListTargets(ctx, domain.EntitlementKind, "discover")

		require.NoError(t, err)
		assert.Empty(t, targets)
	})
}
