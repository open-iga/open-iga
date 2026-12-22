package application

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/open-iga/core/internal/domain"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func buildDiscoverStep(tenantId uuid.UUID) domain.WorkflowStep {
	return domain.WorkflowStep{Name: "discover-aws", System: "aws", TenantId: tenantId, Resource: "iam-user", Kind: domain.EntitlementKind, Action: "discover"}
}

func TestWorkflowService_ExecuteConnectorOperation(t *testing.T) {
	ctx := context.Background()
	tenantId := uuid.New()

	t.Run("discover reads every page of the resource on the tenant", func(t *testing.T) {
		svc, mocks := setupWorkflowService(t)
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

		require.NoError(t, svc.ExecuteConnectorOperation(ctx, buildDiscoverStep(tenantId)))
	})

	t.Run("identity list saves every person of every page, skipping people without an email or with a taken email", func(t *testing.T) {
		svc, mocks := setupWorkflowService(t)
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

		step := domain.WorkflowStep{Name: "sync-personio", System: "personio", TenantId: tenantId, Resource: "employee", Kind: domain.IdentityKind, Action: "list"}
		require.NoError(t, svc.ExecuteConnectorOperation(ctx, step))
	})

	t.Run("account list saves every account of every page, also an account without an email", func(t *testing.T) {
		svc, mocks := setupWorkflowService(t)
		grace := domain.ListedAccount{AccountID: "arn:grace", Email: "grace@acme.com", Enabled: true, Kind: domain.AccountKindHuman}
		deployer := domain.ListedAccount{AccountID: "arn:deployer", Enabled: true, Kind: domain.AccountKindService}
		mocks.connectorService.EXPECT().
			Execute(ctx, "aws", "iam-user", domain.AccountActionKind, "list", domain.OperationRef{TenantId: tenantId, Cursor: ""}).
			Return(domain.AccountListOutput{Accounts: []domain.ListedAccount{grace}, NextCursor: "p2"}, nil)
		mocks.connectorService.EXPECT().
			Execute(ctx, "aws", "iam-user", domain.AccountActionKind, "list", domain.OperationRef{TenantId: tenantId, Cursor: "p2"}).
			Return(domain.AccountListOutput{Accounts: []domain.ListedAccount{deployer}}, nil)
		mocks.account.EXPECT().UpsertDiscoveredAccount(ctx, tenantId, "iam-user", grace).Return(&domain.Account{}, nil)
		mocks.account.EXPECT().UpsertDiscoveredAccount(ctx, tenantId, "iam-user", deployer).Return(&domain.Account{}, nil)

		step := domain.WorkflowStep{Name: "list-aws", System: "aws", TenantId: tenantId, Resource: "iam-user", Kind: domain.AccountActionKind, Action: "list"}
		require.NoError(t, svc.ExecuteConnectorOperation(ctx, step))
	})

	t.Run("discover stops when the connector repeats a cursor", func(t *testing.T) {
		svc, mocks := setupWorkflowService(t)
		mocks.connectorService.EXPECT().Execute(ctx, "aws", "iam-user", domain.EntitlementKind, "discover", gomock.Any()).
			Return(domain.EntitlementDiscoverOutput{NextCursor: "p2"}, nil).Times(2)

		require.ErrorIs(t, svc.ExecuteConnectorOperation(ctx, buildDiscoverStep(tenantId)), errCursorRepeated)
	})

	t.Run("a failed connector saves nothing", func(t *testing.T) {
		svc, mocks := setupWorkflowService(t)
		mocks.connectorService.EXPECT().Execute(ctx, "aws", "iam-user", domain.EntitlementKind, "discover", gomock.Any()).Return(nil, errors.New("boom"))

		require.Error(t, svc.ExecuteConnectorOperation(ctx, buildDiscoverStep(tenantId)))
	})
}

func TestWorkflowService_FinishWorkflowRun(t *testing.T) {
	ctx := context.Background()
	startedAt := time.Date(2026, 12, 22, 8, 0, 0, 0, time.UTC)

	t.Run("a drift run reports the accounts whose owner left or that have no owner", func(t *testing.T) {
		svc, mocks := setupWorkflowService(t)
		leaver := domain.IdentityDriftFinding{Type: domain.IdentityDriftOwnerLeft, System: "aws", Tenant: "production", Resource: "iam-user", ExternalId: "arn:grace", Email: "grace@acme.com"}
		mocks.account.EXPECT().ListIdentityDrift(ctx, startedAt).Return([]domain.IdentityDriftFinding{leaver}, nil)

		output, err := svc.FinishWorkflowRun(ctx, domain.WorkflowRun{Type: domain.WorkflowTypeIdentityDrift, Steps: nil}, startedAt)

		require.NoError(t, err)
		var report domain.IdentityDriftReport
		require.NoError(t, json.Unmarshal(output, &report))
		assert.Equal(t, []domain.IdentityDriftFinding{leaver}, report.Findings)
		assert.False(t, report.DetectedAt.IsZero())
	})

	t.Run("another run has no output", func(t *testing.T) {
		svc, _ := setupWorkflowService(t)

		output, err := svc.FinishWorkflowRun(ctx, domain.WorkflowRun{Type: domain.WorkflowTypeDiscovery, Steps: nil}, startedAt)

		require.NoError(t, err)
		assert.Nil(t, output)
	})
}
