package application

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/open-iga/core/internal/domain"
	"github.com/open-iga/core/internal/testutil"
	"github.com/stretchr/testify/assert"
	"go.uber.org/mock/gomock"
)

func setupConnectorServiceWithMocks(t *testing.T) (*ConnectorService, *testutil.MockConnectorRuntime, *testutil.MockManagedSystemRepository) {
	t.Helper()

	ctrl := gomock.NewController(t)
	t.Cleanup(ctrl.Finish)

	runtime := testutil.NewMockConnectorRuntime(ctrl)
	repo := testutil.NewMockManagedSystemRepository(ctrl)
	return NewConnectorService(runtime, repo, testutil.NewTestLogger()), runtime, repo
}

func TestConnectorService_ValidateByUrl(t *testing.T) {
	t.Run("returns an id and records success once validation completes", func(t *testing.T) {
		cs, runtime, _ := setupConnectorServiceWithMocks(t)
		spec := &domain.ConnectorSpec{Name: "aws"}
		runtime.EXPECT().ValidateConnectorByURL(gomock.Any(), "https://conn", "hash").Return(spec, nil)

		id := cs.ValidateByUrl(context.TODO(), "https://conn", "hash")
		assert.NotEmpty(t, id)

		// validation runs in a goroutine; wait for the terminal state
		assert.Eventually(t, func() bool {
			res, ok := cs.GetOnboardedConnectorDetails(context.TODO(), id)
			return ok && res.Status == domain.ConnectorValidationSuccess
		}, time.Second, 5*time.Millisecond)

		res, _ := cs.GetOnboardedConnectorDetails(context.TODO(), id)
		assert.Equal(t, spec, res.ConnectorSpec)
		assert.NoError(t, res.Error)
	})

	t.Run("records failure when validation errors", func(t *testing.T) {
		cs, runtime, _ := setupConnectorServiceWithMocks(t)
		runtime.EXPECT().ValidateConnectorByURL(gomock.Any(), gomock.Any(), gomock.Any()).Return(nil, errors.New("boom"))

		id := cs.ValidateByUrl(context.TODO(), "https://conn", "hash")

		assert.Eventually(t, func() bool {
			res, ok := cs.GetOnboardedConnectorDetails(context.TODO(), id)
			return ok && res.Status == domain.ConnectorValidationFailed
		}, time.Second, 5*time.Millisecond)

		res, _ := cs.GetOnboardedConnectorDetails(context.TODO(), id)
		assert.ErrorContains(t, res.Error, "boom")
		assert.Nil(t, res.ConnectorSpec)
	})
}

func TestConnectorService_ValidateLocal(t *testing.T) {
	t.Run("returns an id and records success with path and hash", func(t *testing.T) {
		cs, runtime, _ := setupConnectorServiceWithMocks(t)
		spec := &domain.ConnectorSpec{Name: "aws"}
		wasmData := []byte("wasm-bytes")
		runtime.EXPECT().ValidateLocalConnector(gomock.Any(), "/abs/aws.wasm", wasmData).Return(spec, []byte("{}"), "abc123", nil)

		id := cs.ValidateLocal(context.TODO(), "/abs/aws.wasm", wasmData)
		assert.NotEmpty(t, id)

		res, ok := cs.GetOnboardedConnectorDetails(context.TODO(), id)
		assert.True(t, ok)
		assert.Equal(t, domain.ConnectorValidationSuccess, res.Status)
		assert.Equal(t, "/abs/aws.wasm", res.ConnectorUrl)
		assert.Equal(t, "abc123", res.ConnectorHash)
		assert.Equal(t, spec, res.ConnectorSpec)
		assert.NoError(t, res.Error)
	})

	t.Run("records failure when local validation errors", func(t *testing.T) {
		cs, runtime, _ := setupConnectorServiceWithMocks(t)
		wasmData := []byte("bad-bytes")
		runtime.EXPECT().ValidateLocalConnector(gomock.Any(), "/abs/bad.wasm", wasmData).Return(nil, nil, "", errors.New("invalid module"))

		id := cs.ValidateLocal(context.TODO(), "/abs/bad.wasm", wasmData)
		assert.NotEmpty(t, id)

		res, ok := cs.GetOnboardedConnectorDetails(context.TODO(), id)
		assert.True(t, ok)
		assert.Equal(t, domain.ConnectorValidationFailed, res.Status)
		assert.Equal(t, "/abs/bad.wasm", res.ConnectorUrl)
		assert.Empty(t, res.ConnectorHash)
		assert.ErrorContains(t, res.Error, "invalid module")
		assert.Nil(t, res.ConnectorSpec)
	})
}

func TestConnectorService_LoadConnectorsOnStartup(t *testing.T) {
	t.Run("compiles connectors and skips ones with no spec", func(t *testing.T) {
		cs, runtime, repo := setupConnectorServiceWithMocks(t)
		required := true
		t.Setenv("OPEN_IGA_LOAD_ENV__TENANT_1", "set")

		okSpec := &domain.ConnectorSpec{
			Name:   "ok",
			Config: []domain.Config{{Name: "OPEN_IGA_LOAD_ENV", Required: &required}},
		}

		systems := []*domain.ManagedSystem{
			{Id: "ok-id", Name: "ok", ConnectorUrl: "https://ok", ConnectorHash: "h1", ConnectorSpec: okSpec},
			{Id: "no-spec-id", Name: "no-spec", ConnectorUrl: "https://ns", ConnectorHash: "h4", ConnectorSpec: nil},
		}

		repo.EXPECT().ListManagedSystems(gomock.Any()).Return(systems, nil)
		repo.EXPECT().ListManagedSystemTenants(gomock.Any(), "ok-id").Return([]*domain.ManagedSystemTenant{
			{Id: "t1", ManagedSystemId: "ok-id", ExternalId: "tenant-1"},
		}, nil)
		// no-spec is skipped before compile; only ok is compiled.
		runtime.EXPECT().CompileConnector(gomock.Any(), "https://ok", "h1", gomock.Any())

		assert.NoError(t, cs.LoadConnectorsOnStartup(context.TODO()))
	})

	t.Run("aggregates missing required env vars across all systems before compiling", func(t *testing.T) {
		cs, _, repo := setupConnectorServiceWithMocks(t)
		required := true
		awsSpec := &domain.ConnectorSpec{
			Name:   "aws",
			Config: []domain.Config{{Name: "OPEN_IGA_LOAD_AWS_ENV", Required: &required}},
		}
		gcpSpec := &domain.ConnectorSpec{
			Name:   "gcp",
			Config: []domain.Config{{Name: "OPEN_IGA_LOAD_GCP_ENV", Required: &required}},
		}
		repo.EXPECT().ListManagedSystems(gomock.Any()).Return([]*domain.ManagedSystem{
			{Id: "aws-id", Name: "aws", ConnectorUrl: "https://aws", ConnectorHash: "h1", ConnectorSpec: awsSpec},
			{Id: "gcp-id", Name: "gcp", ConnectorUrl: "https://gcp", ConnectorHash: "h2", ConnectorSpec: gcpSpec},
		}, nil)
		repo.EXPECT().ListManagedSystemTenants(gomock.Any(), "aws-id").Return([]*domain.ManagedSystemTenant{
			{Id: "t1", ManagedSystemId: "aws-id", ExternalId: "prod"},
		}, nil)
		repo.EXPECT().ListManagedSystemTenants(gomock.Any(), "gcp-id").Return([]*domain.ManagedSystemTenant{
			{Id: "t2", ManagedSystemId: "gcp-id", ExternalId: "eu-1"},
		}, nil)

		err := cs.LoadConnectorsOnStartup(context.TODO())

		assert.ErrorIs(t, err, domain.ErrMissingRequiredEnvVars)
		assert.ErrorContains(t, err, "OPEN_IGA_LOAD_AWS_ENV__PROD")
		assert.ErrorContains(t, err, "OPEN_IGA_LOAD_GCP_ENV__EU_1")
	})
}

func TestConnectorService_GetOnboardedConnectorDetails(t *testing.T) {
	t.Run("returns false for an unknown id", func(t *testing.T) {
		cs, _, _ := setupConnectorServiceWithMocks(t)

		res, ok := cs.GetOnboardedConnectorDetails(context.TODO(), "does-not-exist")

		assert.False(t, ok)
		assert.Nil(t, res)
	})

	t.Run("computes missing required env vars against the core environment on read", func(t *testing.T) {
		cs, _, _ := setupConnectorServiceWithMocks(t)
		required := true
		cs.onboardingResults["id"] = domain.ConnectorValidationResult{
			Status: domain.ConnectorValidationSuccess,
			ConnectorSpec: &domain.ConnectorSpec{
				Config: []domain.Config{{Name: "OPEN_IGA_TEST_UNSET_ENV", Required: &required}},
			},
		}

		res, ok := cs.GetOnboardedConnectorDetails(context.TODO(), "id")

		assert.True(t, ok)
		assert.Equal(t, []string{"OPEN_IGA_TEST_UNSET_ENV"}, res.ConnectorSpec.MissingRequiredEnvVars())
	})
}

func TestConnectorService_Execute_BuildsInputFromDB(t *testing.T) {
	service, runtime, systems := setupConnectorServiceWithMocks(t)
	tenantID := uuid.New()
	systems.EXPECT().GetManagedSystemByName(gomock.Any(), "aws").Return(&domain.ManagedSystem{Id: "ms1", ConnectorUrl: "u", ConnectorHash: "h"}, nil)
	systems.EXPECT().GetManagedSystemTenant(gomock.Any(), tenantID).Return(&domain.ManagedSystemTenant{Id: tenantID.String(), ManagedSystemId: "ms1", ExternalId: "acct-1"}, nil)
	runtime.EXPECT().Execute(gomock.Any(), "u", "h", domain.ConnectorInvocation{
		Kind: domain.EntitlementKind, ManagedResource: "iam-user", Type: "discover",
		Input:            json.RawMessage(`{"tenant":{"id":"acct-1"},"cursor":"p2"}`),
		TenantExternalId: "acct-1",
	}).Return([]byte(`{"entitlements":[{"entitlementId":"group-1","name":"Admins"}]}`), nil)

	output, err := service.Execute(context.Background(), "aws", "iam-user", domain.EntitlementKind, "discover", domain.OperationRef{TenantId: tenantID, Cursor: "p2"})

	assert.NoError(t, err)
	assert.Equal(t, domain.EntitlementDiscoverOutput{Entitlements: []domain.DiscoveredEntitlement{{EntitlementID: "group-1", Name: "Admins"}}}, output)
}

func TestConnectorService_Execute_RejectsTenantOfAnotherSystem(t *testing.T) {
	service, _, systems := setupConnectorServiceWithMocks(t)
	tenantID := uuid.New()
	systems.EXPECT().GetManagedSystemByName(gomock.Any(), "aws").Return(&domain.ManagedSystem{
		Id: "ms1",
	}, nil)
	systems.EXPECT().GetManagedSystemTenant(gomock.Any(), tenantID).Return(&domain.ManagedSystemTenant{ManagedSystemId: "other"}, nil)

	_, err := service.Execute(context.Background(), "aws", "iam-user", domain.AccountActionKind, "list", domain.OperationRef{TenantId: tenantID})

	assert.ErrorIs(t, err, domain.ErrTenantNotFound)
}

func TestConnectorService_Execute_CompilesAgainWhenTheConnectorIsNotCached(t *testing.T) {
	service, runtime, systems := setupConnectorServiceWithMocks(t)
	spec := &domain.ConnectorSpec{Name: "aws"}
	tenantID := uuid.New()
	systems.EXPECT().GetManagedSystemByName(gomock.Any(), "aws").Return(&domain.ManagedSystem{Id: "ms1", ConnectorUrl: "u", ConnectorHash: "h", ConnectorSpec: spec}, nil)
	systems.EXPECT().GetManagedSystemTenant(gomock.Any(), tenantID).Return(&domain.ManagedSystemTenant{Id: tenantID.String(), ManagedSystemId: "ms1"}, nil)

	gomock.InOrder(
		runtime.EXPECT().CompileConnector(gomock.Any(), "u", "h", spec),
		runtime.EXPECT().Execute(gomock.Any(), "u", "h", gomock.Any()).Return([]byte(`{"accounts":[]}`), nil),
	)

	_, err := service.Execute(context.Background(), "aws", "iam-user", domain.AccountActionKind, "list", domain.OperationRef{TenantId: tenantID})

	assert.NoError(t, err)
}
