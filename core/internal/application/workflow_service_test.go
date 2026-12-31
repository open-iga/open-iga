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

func TestWorkflowService_StartWorkflow(t *testing.T) {
	ctx := context.Background()
	tenantId, awsTenantId := uuid.New(), uuid.New()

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

	t.Run("identity-drift refuses to start without an identity source system", func(t *testing.T) {
		svc, mocks := setupWorkflowService(t)
		mocks.discovery.EXPECT().ListTargets(ctx, domain.IdentityKind, "list").Return(nil, nil)

		_, err := svc.StartWorkflow(ctx, "identity-drift")

		assert.ErrorIs(t, err, domain.ErrNoIdentitySource)
	})

	t.Run("identity-drift refuses to start without a system with accounts", func(t *testing.T) {
		svc, mocks := setupWorkflowService(t)
		mocks.discovery.EXPECT().ListTargets(ctx, domain.IdentityKind, "list").Return([]domain.DiscoveryTarget{
			{SystemId: "system-3", SystemName: "personio", TenantId: tenantId, TenantName: "acme", Resource: "employee"},
		}, nil)
		mocks.discovery.EXPECT().ListTargets(ctx, domain.AccountActionKind, "list").Return(nil, nil)

		_, err := svc.StartWorkflow(ctx, "identity-drift")

		assert.ErrorIs(t, err, domain.ErrNoAccountSystem)
	})

	t.Run("fails for a workflow that is not built in or not public", func(t *testing.T) {
		svc, _ := setupWorkflowService(t)

		for _, name := range []string{"onboarding", "discovery", "identity-sync", "account-discovery"} {
			_, err := svc.StartWorkflow(ctx, name)
			assert.ErrorIs(t, err, domain.ErrWorkflowNotFound, name)
		}
	})
}

func TestWorkflowService_GetRun(t *testing.T) {
	t.Run("returns a run of the named workflow", func(t *testing.T) {
		svc, mocks := setupWorkflowService(t)
		mocks.engine.EXPECT().Get(gomock.Any(), "run-1").Return(domain.WorkflowRunState{Id: "run-1", Name: "identity-drift"}, nil)

		state, err := svc.GetRun(context.Background(), "identity-drift", "run-1")

		require.NoError(t, err)
		assert.Equal(t, "run-1", state.Id)
	})

	t.Run("treats a run of another workflow as not found", func(t *testing.T) {
		svc, mocks := setupWorkflowService(t)
		mocks.engine.EXPECT().Get(gomock.Any(), "run-1").Return(domain.WorkflowRunState{Id: "run-1", Name: "discovery"}, nil)

		_, err := svc.GetRun(context.Background(), "identity-drift", "run-1")

		assert.ErrorIs(t, err, domain.ErrWorkflowRunNotFound)
	})

	t.Run("treats a run of a workflow that is not public as not found", func(t *testing.T) {
		svc, _ := setupWorkflowService(t)

		_, err := svc.GetRun(context.Background(), "discovery", "run-1")

		assert.ErrorIs(t, err, domain.ErrWorkflowRunNotFound)
	})
}

func TestWorkflowService_LaunchEngine(t *testing.T) {
	ctx := context.Background()

	t.Run("workflow runs are refused until the engine has launched", func(t *testing.T) {
		svc, mocks := setupWorkflowService(t)
		svc.engineReady = make(chan struct{}) // the helper opens it; here the engine has not launched
		mocks.engine.EXPECT().Launch(ctx, gomock.Any(), gomock.Any(), domain.ListWorkflowTypes(), gomock.Any()).Return(nil)

		_, err := svc.StartWorkflow(ctx, "identity-drift")
		assert.ErrorIs(t, err, domain.ErrWorkflowEngineNotReady)
		_, err = svc.GetRun(ctx, "identity-drift", "run-1")
		assert.ErrorIs(t, err, domain.ErrWorkflowEngineNotReady)

		require.NoError(t, svc.LaunchEngine(ctx))
		assert.NoError(t, svc.isEngineReady())
	})

	t.Run("one failed launch attempt returns an error and leaves the engine not ready", func(t *testing.T) {
		svc, mocks := setupWorkflowService(t)
		svc.engineReady = make(chan struct{})
		mocks.engine.EXPECT().Launch(ctx, gomock.Any(), gomock.Any(), domain.ListWorkflowTypes(), gomock.Any()).Return(errors.New("database down"))

		err := svc.LaunchEngine(ctx)

		require.ErrorContains(t, err, "database down")
		assert.ErrorIs(t, svc.isEngineReady(), domain.ErrWorkflowEngineNotReady)
	})

	t.Run("a failed launch is tried again until it works", func(t *testing.T) {
		svc, mocks := setupWorkflowService(t)
		svc.engineReady = make(chan struct{})
		svc.engineLaunchRetryInterval = time.Millisecond
		gomock.InOrder(
			mocks.engine.EXPECT().Launch(ctx, gomock.Any(), gomock.Any(), domain.ListWorkflowTypes(), gomock.Any()).Return(errors.New("database down")),
			mocks.engine.EXPECT().Launch(ctx, gomock.Any(), gomock.Any(), domain.ListWorkflowTypes(), gomock.Any()).Return(nil),
		)

		svc.LaunchEngineWithRetry(ctx)
		assert.NoError(t, svc.isEngineReady())
	})
}

func TestWorkflowService_GetWorkflow(t *testing.T) {
	ctx := context.Background()

	t.Run("returns identity-drift, which has no schedule", func(t *testing.T) {
		svc, _ := setupWorkflowService(t)

		spec, err := svc.GetWorkflow(ctx, "identity-drift")

		require.NoError(t, err)
		assert.Equal(t, domain.WorkflowTypeSpec{Feature: domain.FeatureIdentityDrift, Action: "", Kind: "", DefaultCron: "", Public: true}, spec)
	})

	t.Run("fails for a workflow that is not built in or not public", func(t *testing.T) {
		svc, _ := setupWorkflowService(t)

		for _, name := range []string{"onboarding", "discovery"} {
			_, err := svc.GetWorkflow(ctx, name)
			assert.ErrorIs(t, err, domain.ErrWorkflowNotFound, name)
		}
	})
}
