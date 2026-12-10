package application

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/open-iga/core/internal/domain"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestWorkflowService_ExecuteConnectorOperation(t *testing.T) {
	ctx := context.Background()
	identityId, tenantId, entitlementId := uuid.New(), uuid.New(), uuid.New()

	t.Run("create runs the operation on the only tenant and saves the account", func(t *testing.T) {
		svc, mocks := setupWorkflowService(t)
		mocks.managedSystem.EXPECT().GetManagedSystemByName(ctx, "aws").Return(buildAwsSystem(), nil)
		mocks.managedSystem.EXPECT().ListManagedSystemTenants(ctx, "system-1").Return([]*domain.ManagedSystemTenant{buildTenant(tenantId, "main")}, nil)
		mocks.connectorService.EXPECT().
			Execute(ctx, "aws", "iam-user", domain.AccountActionKind, "create", domain.OperationRef{TenantId: tenantId, IdentityId: identityId, EntitlementId: uuid.Nil}).
			Return(domain.AccountCreateOutput{AccountID: "arn-1", Created: true, Metadata: nil}, nil)
		mocks.account.EXPECT().UpsertAccount(ctx, tenantId, identityId, "arn-1").Return(&domain.Account{}, nil)

		require.NoError(t, svc.ExecuteConnectorOperation(ctx, buildCreateStep("create-aws"), identityId))
	})

	t.Run("discover reads every page of the resource on the tenant", func(t *testing.T) {
		svc, mocks := setupWorkflowService(t)
		mocks.managedSystem.EXPECT().GetManagedSystemByName(ctx, "aws").Return(buildAwsSystem(), nil)
		mocks.managedSystem.EXPECT().ListManagedSystemTenants(ctx, "system-1").Return([]*domain.ManagedSystemTenant{buildTenant(tenantId, "main")}, nil)
		admin := domain.DiscoveredEntitlement{EntitlementID: "role-admin", Name: "Admin"}
		reader := domain.DiscoveredEntitlement{EntitlementID: "role-reader", Name: "Reader"}
		mocks.connectorService.EXPECT().
			Execute(ctx, "aws", "iam-user", domain.EntitlementKind, "discover", domain.OperationRef{TenantId: tenantId, Cursor: ""}).
			Return(domain.EntitlementDiscoverOutput{Entitlements: []domain.DiscoveredEntitlement{admin}, NextCursor: "p2"}, nil)
		mocks.connectorService.EXPECT().
			Execute(ctx, "aws", "iam-user", domain.EntitlementKind, "discover", domain.OperationRef{TenantId: tenantId, Cursor: "p2"}).
			Return(domain.EntitlementDiscoverOutput{Entitlements: []domain.DiscoveredEntitlement{reader}}, nil)
		mocks.entitlement.EXPECT().UpsertEntitlementCatalog(ctx, tenantId, "iam-user", admin).Return(&domain.EntitlementCatalog{}, nil)
		mocks.entitlement.EXPECT().UpsertEntitlementCatalog(ctx, tenantId, "iam-user", reader).Return(&domain.EntitlementCatalog{}, nil)

		require.NoError(t, svc.ExecuteConnectorOperation(ctx, buildDiscoverStep("discover-aws"), uuid.Nil))
	})

	t.Run("identity list saves every person of every page, skipping people without an email or with a taken email", func(t *testing.T) {
		svc, mocks := setupWorkflowService(t)
		personio := &domain.ManagedSystem{Id: "system-1", Name: "personio", ConnectorSpec: &domain.ConnectorSpec{
			Identities: map[string]domain.IdentityOperations{"employee": {List: &domain.Operation{}}},
		}}
		mocks.managedSystem.EXPECT().GetManagedSystemByName(ctx, "personio").Return(personio, nil)
		mocks.managedSystem.EXPECT().ListManagedSystemTenants(ctx, "system-1").Return([]*domain.ManagedSystemTenant{buildTenant(tenantId, "acme")}, nil)
		grace := domain.SourceIdentity{IdentityID: "4711", Status: domain.SourceIdentityActive, Email: "grace@acme.com"}
		newHire := domain.SourceIdentity{IdentityID: "4712", Status: domain.SourceIdentityPending}
		rehire := domain.SourceIdentity{IdentityID: "4713", Status: domain.SourceIdentityActive, Email: "grace@acme.com"}
		alan := domain.SourceIdentity{IdentityID: "4714", Status: domain.SourceIdentityInactive, Email: "alan@acme.com"}
		mocks.connectorService.EXPECT().
			Execute(ctx, "personio", "employee", domain.IdentityKind, "list", domain.OperationRef{TenantId: tenantId, Cursor: ""}).
			Return(domain.IdentityListOutput{Identities: []domain.SourceIdentity{grace, newHire, rehire}, NextCursor: "p2"}, nil)
		mocks.connectorService.EXPECT().
			Execute(ctx, "personio", "employee", domain.IdentityKind, "list", domain.OperationRef{TenantId: tenantId, Cursor: "p2"}).
			Return(domain.IdentityListOutput{Identities: []domain.SourceIdentity{alan}}, nil)
		mocks.identity.EXPECT().SaveSourceIdentity(ctx, tenantId, grace).Return(nil)
		mocks.identity.EXPECT().SaveSourceIdentity(ctx, tenantId, rehire).Return(domain.ErrIdentityLinkedToOtherSourcePerson)
		mocks.identity.EXPECT().SaveSourceIdentity(ctx, tenantId, alan).Return(nil)

		step := domain.WorkflowStep{Name: "sync-personio", Operation: domain.WorkflowOperation{System: "personio", Resource: "employee", Kind: domain.IdentityKind, Action: "list"}}
		require.NoError(t, svc.ExecuteConnectorOperation(ctx, step, uuid.Nil))
	})

	t.Run("discover stops when the connector repeats a cursor", func(t *testing.T) {
		svc, mocks := setupWorkflowService(t)
		mocks.managedSystem.EXPECT().GetManagedSystemByName(ctx, "aws").Return(buildAwsSystem(), nil)
		mocks.managedSystem.EXPECT().ListManagedSystemTenants(ctx, "system-1").Return([]*domain.ManagedSystemTenant{buildTenant(tenantId, "main")}, nil)
		mocks.connectorService.EXPECT().Execute(ctx, "aws", "iam-user", domain.EntitlementKind, "discover", gomock.Any()).
			Return(domain.EntitlementDiscoverOutput{NextCursor: "p2"}, nil).Times(2)

		require.ErrorIs(t, svc.ExecuteConnectorOperation(ctx, buildDiscoverStep("discover-aws"), uuid.Nil), errCursorRepeated)
	})

	t.Run("a failed connector saves no account", func(t *testing.T) {
		svc, mocks := setupWorkflowService(t)
		mocks.managedSystem.EXPECT().GetManagedSystemByName(ctx, "aws").Return(buildAwsSystem(), nil)
		mocks.managedSystem.EXPECT().ListManagedSystemTenants(ctx, "system-1").Return([]*domain.ManagedSystemTenant{buildTenant(tenantId, "main")}, nil)
		mocks.connectorService.EXPECT().Execute(ctx, "aws", "iam-user", domain.AccountActionKind, "create", gomock.Any()).Return(nil, errors.New("boom"))

		require.Error(t, svc.ExecuteConnectorOperation(ctx, buildCreateStep("create-aws"), identityId))
	})

	t.Run("grant runs the operation with the entitlement and its tenant, saving nothing", func(t *testing.T) {
		svc, mocks := setupWorkflowService(t)
		otherTenantId := uuid.New()
		mocks.managedSystem.EXPECT().GetManagedSystemByName(ctx, "aws").Return(buildAwsSystem(), nil)
		mocks.entitlement.EXPECT().GetEntitlementCatalog(ctx, entitlementId, "system-1", "iam-user").Return(&domain.EntitlementCatalog{Id: entitlementId.String(), TenantId: tenantId.String(), Resource: "iam-user"}, nil)
		mocks.managedSystem.EXPECT().ListManagedSystemTenants(ctx, "system-1").
			Return([]*domain.ManagedSystemTenant{buildTenant(otherTenantId, "other"), buildTenant(tenantId, "main")}, nil)
		mocks.connectorService.EXPECT().
			Execute(ctx, "aws", "iam-user", domain.EntitlementKind, "grant", domain.OperationRef{TenantId: tenantId, IdentityId: identityId, EntitlementId: entitlementId}).
			Return(domain.EntitlementGrantOutput{}, nil)

		require.NoError(t, svc.ExecuteConnectorOperation(ctx, buildGrantStep("grant-admin", entitlementId), identityId))
	})

	t.Run("a named tenant picks one of several", func(t *testing.T) {
		svc, mocks := setupWorkflowService(t)
		otherTenantId := uuid.New()
		step := buildCreateStep("create-aws")
		step.Operation.Tenant = "main"
		mocks.managedSystem.EXPECT().GetManagedSystemByName(ctx, "aws").Return(buildAwsSystem(), nil)
		mocks.managedSystem.EXPECT().ListManagedSystemTenants(ctx, "system-1").
			Return([]*domain.ManagedSystemTenant{buildTenant(otherTenantId, "other"), buildTenant(tenantId, "main")}, nil)
		mocks.connectorService.EXPECT().
			Execute(ctx, "aws", "iam-user", domain.AccountActionKind, "create", domain.OperationRef{TenantId: tenantId, IdentityId: identityId, EntitlementId: uuid.Nil}).
			Return(domain.AccountCreateOutput{AccountID: "arn-1", Created: true, Metadata: nil}, nil)
		mocks.account.EXPECT().UpsertAccount(ctx, tenantId, identityId, "arn-1").Return(&domain.Account{}, nil)

		require.NoError(t, svc.ExecuteConnectorOperation(ctx, step, identityId))
	})
}
