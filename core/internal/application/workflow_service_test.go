package application

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/open-iga/core/internal/domain"
	"github.com/open-iga/core/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

type workflowMocks struct {
	engine           *testutil.MockWorkflowEngine
	connectorService *testutil.MockConnectorService
	discovery        *testutil.MockDiscoveryService
	entitlement      *testutil.MockEntitlementCatalogRepository
	identity         *testutil.MockIdentityRepository
	account          *testutil.MockAccountRepository
}

func setupWorkflowService(t *testing.T) (*WorkflowService, workflowMocks) {
	ctrl := gomock.NewController(t)
	mocks := workflowMocks{
		engine:           testutil.NewMockWorkflowEngine(ctrl),
		connectorService: testutil.NewMockConnectorService(ctrl),
		discovery:        testutil.NewMockDiscoveryService(ctrl),
		entitlement:      testutil.NewMockEntitlementCatalogRepository(ctrl),
		identity:         testutil.NewMockIdentityRepository(ctrl),
		account:          testutil.NewMockAccountRepository(ctrl),
	}
	svc := NewWorkflowService(testutil.NewTestLogger(), mocks.engine, mocks.connectorService, mocks.discovery, mocks.entitlement, mocks.identity, mocks.account)
	close(svc.engineReady)
	return svc, mocks
}

func TestWorkflowService_StartDiscovery(t *testing.T) {
	ctx := context.Background()
	tenantId, awsTenantId := uuid.New(), uuid.New()

	t.Run("starts one discovery step per target", func(t *testing.T) {
		svc, mocks := setupWorkflowService(t)
		mocks.discovery.EXPECT().ListTargets(ctx, domain.EntitlementKind, "discover").Return([]domain.DiscoveryTarget{
			{SystemId: "system-1", SystemName: "keycloak", TenantId: tenantId, TenantName: "realm-a", Resource: "role"},
			{SystemId: "system-2", SystemName: "aws", TenantId: awsTenantId, TenantName: "production", Resource: "iam-user"},
		}, nil)
		mocks.engine.EXPECT().Start(ctx, gomock.Any(), domain.WorkflowRun{Type: domain.WorkflowTypeDiscovery, Steps: []domain.WorkflowStep{
			{Name: "system-1-" + tenantId.String() + "-role", System: "keycloak", TenantId: tenantId, Resource: "role", Kind: domain.EntitlementKind, Action: "discover"},
			{Name: "system-2-" + awsTenantId.String() + "-iam-user", System: "aws", TenantId: awsTenantId, Resource: "iam-user", Kind: domain.EntitlementKind, Action: "discover"},
		}}).Return(nil)

		runId, err := svc.StartWorkflow(ctx, "discovery")

		require.NoError(t, err)
		assert.NotEmpty(t, runId)
	})

	t.Run("identity-sync starts one list step per source target", func(t *testing.T) {
		svc, mocks := setupWorkflowService(t)
		mocks.discovery.EXPECT().ListTargets(ctx, domain.IdentityKind, "list").Return([]domain.DiscoveryTarget{
			{SystemId: "system-3", SystemName: "personio", TenantId: tenantId, TenantName: "acme", Resource: "employee"},
		}, nil)
		mocks.engine.EXPECT().Start(ctx, gomock.Any(), domain.WorkflowRun{Type: domain.WorkflowTypeIdentitySync, Steps: []domain.WorkflowStep{
			{Name: "system-3-" + tenantId.String() + "-employee", System: "personio", TenantId: tenantId, Resource: "employee", Kind: domain.IdentityKind, Action: "list"},
		}}).Return(nil)

		runId, err := svc.StartWorkflow(ctx, "identity-sync")

		require.NoError(t, err)
		assert.NotEmpty(t, runId)
	})

	t.Run("identity-drift syncs the HR source and discovers the accounts of all sinks", func(t *testing.T) {
		svc, mocks := setupWorkflowService(t)
		mocks.discovery.EXPECT().ListTargets(ctx, domain.IdentityKind, "list").Return([]domain.DiscoveryTarget{
			{SystemId: "system-3", SystemName: "personio", TenantId: tenantId, TenantName: "acme", Resource: "employee"},
		}, nil)
		mocks.discovery.EXPECT().ListTargets(ctx, domain.AccountActionKind, "list").Return([]domain.DiscoveryTarget{
			{SystemId: "system-2", SystemName: "aws", TenantId: awsTenantId, TenantName: "production", Resource: "iam-user"},
		}, nil)
		mocks.engine.EXPECT().Start(ctx, gomock.Any(), domain.WorkflowRun{Type: domain.WorkflowTypeIdentityDrift, Steps: []domain.WorkflowStep{
			{Name: "system-3-" + tenantId.String() + "-employee", System: "personio", TenantId: tenantId, Resource: "employee", Kind: domain.IdentityKind, Action: "list"},
			{Name: "system-2-" + awsTenantId.String() + "-iam-user", System: "aws", TenantId: awsTenantId, Resource: "iam-user", Kind: domain.AccountActionKind, Action: "list"},
		}}).Return(nil)

		runId, err := svc.StartWorkflow(ctx, "identity-drift")

		require.NoError(t, err)
		assert.NotEmpty(t, runId)
	})

	t.Run("identity-drift refuses a second identity source system", func(t *testing.T) {
		svc, mocks := setupWorkflowService(t)
		mocks.discovery.EXPECT().ListTargets(ctx, domain.IdentityKind, "list").Return([]domain.DiscoveryTarget{
			{SystemId: "system-3", SystemName: "personio", TenantId: tenantId, TenantName: "acme", Resource: "employee"},
			{SystemId: "system-4", SystemName: "workday", TenantId: awsTenantId, TenantName: "acme", Resource: "worker"},
		}, nil)

		_, err := svc.StartWorkflow(ctx, "identity-drift")

		assert.ErrorIs(t, err, domain.ErrMultipleIdentitySources)
	})

	t.Run("starts nothing when there is no target", func(t *testing.T) {
		svc, mocks := setupWorkflowService(t)
		mocks.discovery.EXPECT().ListTargets(ctx, domain.EntitlementKind, "discover").Return(nil, nil)

		runId, err := svc.StartWorkflow(ctx, "discovery")

		require.NoError(t, err)
		assert.Empty(t, runId)
	})

	t.Run("fails for a workflow that is not built in", func(t *testing.T) {
		svc, _ := setupWorkflowService(t)

		_, err := svc.StartWorkflow(ctx, "onboarding")
		assert.ErrorIs(t, err, domain.ErrWorkflowNotFound)
	})
}

func TestWorkflowService_GetRun(t *testing.T) {
	svc, mocks := setupWorkflowService(t)
	mocks.engine.EXPECT().Get(gomock.Any(), "run-1").Return(domain.WorkflowRunState{Id: "run-1", Name: "discovery"}, nil).Times(2)

	state, err := svc.GetRun(context.Background(), "discovery", "run-1")
	require.NoError(t, err)
	assert.Equal(t, "run-1", state.Id)

	_, err = svc.GetRun(context.Background(), "identity-sync", "run-1")
	assert.ErrorIs(t, err, domain.ErrWorkflowRunNotFound)
}

func TestWorkflowService_LaunchEngine(t *testing.T) {
	ctx := context.Background()

	t.Run("workflow runs are refused until the engine has launched", func(t *testing.T) {
		svc, mocks := setupWorkflowService(t)
		svc.engineReady = make(chan struct{}) // the helper opens it; here the engine has not launched
		mocks.engine.EXPECT().Launch(ctx, gomock.Any(), gomock.Any(), domain.ListWorkflowTypes(), gomock.Any()).Return(nil)

		_, err := svc.StartWorkflow(ctx, "discovery")
		assert.ErrorIs(t, err, domain.ErrWorkflowEngineNotReady)
		_, err = svc.GetRun(ctx, "discovery", "run-1")
		assert.ErrorIs(t, err, domain.ErrWorkflowEngineNotReady)

		svc.LaunchEngine(ctx)
		assert.NoError(t, svc.isEngineReady())
	})

	t.Run("a failed launch is tried again until it works", func(t *testing.T) {
		svc, mocks := setupWorkflowService(t)
		svc.engineReady = make(chan struct{})
		svc.engineLaunchRetryInterval = time.Millisecond
		gomock.InOrder(
			mocks.engine.EXPECT().Launch(ctx, gomock.Any(), gomock.Any(), domain.ListWorkflowTypes(), gomock.Any()).Return(errors.New("database down")),
			mocks.engine.EXPECT().Launch(ctx, gomock.Any(), gomock.Any(), domain.ListWorkflowTypes(), gomock.Any()).Return(nil),
		)

		svc.LaunchEngine(ctx)
		assert.NoError(t, svc.isEngineReady())
	})
}

func TestWorkflowService_GetWorkflow(t *testing.T) {
	ctx := context.Background()
	svc, _ := setupWorkflowService(t)

	spec, err := svc.GetWorkflow(ctx, "discovery")
	require.NoError(t, err)
	assert.Equal(t, domain.WorkflowTypeSpec{Action: "discover", Kind: domain.EntitlementKind, DefaultCron: "0 0 0 * * *"}, spec)

	_, err = svc.GetWorkflow(ctx, "onboarding")
	assert.ErrorIs(t, err, domain.ErrWorkflowNotFound)
}
