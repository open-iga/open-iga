package application

import (
	"context"
	"errors"
	"testing"

	"github.com/open-iga/core/internal/domain"
	"github.com/open-iga/core/internal/testutil"
	"github.com/stretchr/testify/assert"
	"go.uber.org/mock/gomock"
)

func setupManagedSystemServiceWithMocks(t *testing.T) (*ManagedSystemService, *ConnectorService, *testutil.MockManagedSystemRepository, *testutil.MockConnectorRuntime) {
	t.Helper()

	ctrl := gomock.NewController(t)
	t.Cleanup(ctrl.Finish)

	repo := testutil.NewMockManagedSystemRepository(ctrl)
	runtime := testutil.NewMockConnectorRuntime(ctrl)
	connectorService := NewConnectorService(runtime, repo, testutil.NewTestLogger())
	svc := NewManagedSystemService(testutil.NewTestLogger(), connectorService, repo)

	return svc, connectorService, repo, runtime
}

// seedConnector records a validation result directly so Onboard can read it.
func seedConnector(cs *ConnectorService, id string, result domain.ConnectorValidationResult) {
	cs.mu.Lock()
	cs.onboardingResults[id] = result
	cs.mu.Unlock()
}

func TestManagedSystemService_Onboard(t *testing.T) {
	tenants := []domain.NewTenant{{ExternalId: "123456789012", Name: "Production"}}

	t.Run("refuses a system without tenants, duplicate tenants, or colliding normalized suffixes", func(t *testing.T) {
		svc, _, _, _ := setupManagedSystemServiceWithMocks(t)

		_, err := svc.Onboard(context.TODO(), "ok-id", nil)
		assert.ErrorIs(t, err, domain.ErrInvalidTenants)

		_, err = svc.Onboard(context.TODO(), "ok-id", append(tenants, domain.NewTenant{ExternalId: "123456789012", Name: "Staging"}))
		assert.ErrorIs(t, err, domain.ErrInvalidTenants)

		_, err = svc.Onboard(context.TODO(), "ok-id", []domain.NewTenant{
			{ExternalId: "a-b", Name: "Tenant A"},
			{ExternalId: "a_b", Name: "Tenant B"},
		})
		assert.ErrorIs(t, err, domain.ErrInvalidTenants)
		assert.ErrorIs(t, err, domain.ErrTenantEnvSuffixCollision)
	})

	t.Run("returns ErrConnectorNotFound for an unknown connector", func(t *testing.T) {
		svc, _, _, _ := setupManagedSystemServiceWithMocks(t)

		ms, err := svc.Onboard(context.TODO(), "unknown", tenants)

		assert.Nil(t, ms)
		assert.ErrorIs(t, err, domain.ErrConnectorNotFound)
	})

	t.Run("returns ErrConnectorNotOnboardable when the connector has not passed validation", func(t *testing.T) {
		svc, cs, _, _ := setupManagedSystemServiceWithMocks(t)
		seedConnector(cs, "pending-id", domain.ConnectorValidationResult{Status: domain.ConnectorValidationPending})

		ms, err := svc.Onboard(context.TODO(), "pending-id", tenants)

		assert.Nil(t, ms)
		assert.ErrorIs(t, err, domain.ErrConnectorNotOnboardable)
	})

	t.Run("returns ErrMissingRequiredEnvVars when a required env var is not set on the core", func(t *testing.T) {
		svc, cs, _, _ := setupManagedSystemServiceWithMocks(t)
		required := true
		seedConnector(cs, "missing-env-id", domain.ConnectorValidationResult{
			Status:        domain.ConnectorValidationSuccess,
			ConnectorUrl:  "https://conn",
			ConnectorHash: "hash",
			ConnectorSpec: &domain.ConnectorSpec{
				Name:   "aws",
				Config: []domain.Config{{Name: "OPEN_IGA_TEST_UNSET_ENV", Required: &required}},
			},
		})

		ms, err := svc.Onboard(context.TODO(), "missing-env-id", tenants)

		assert.Nil(t, ms)
		assert.ErrorIs(t, err, domain.ErrMissingRequiredEnvVars)
	})

	t.Run("onboards when the required env var is set on the core", func(t *testing.T) {
		svc, cs, repo, rt := setupManagedSystemServiceWithMocks(t)
		t.Setenv("OPEN_IGA_TEST_SET_ENV", "value")
		required := true
		spec := &domain.ConnectorSpec{
			Name:   "aws",
			Config: []domain.Config{{Name: "OPEN_IGA_TEST_SET_ENV", Required: &required}},
		}
		seedConnector(cs, "set-env-id", domain.ConnectorValidationResult{
			Status:        domain.ConnectorValidationSuccess,
			ConnectorUrl:  "https://conn",
			ConnectorHash: "hash",
			ConnectorSpec: spec,
		})
		want := &domain.ManagedSystem{Id: "ms-2", Name: "aws"}
		repo.EXPECT().CreateManagedSystem(gomock.Any(), "aws", "https://conn", "hash", spec, tenants).Return(want, nil)
		rt.EXPECT().CompileConnector(gomock.Any(), "https://conn", "hash", spec)

		ms, err := svc.Onboard(context.TODO(), "set-env-id", tenants)

		assert.NoError(t, err)
		assert.Equal(t, want, ms)
	})

	t.Run("onboards when the required env var is set via tenant-scoped env var", func(t *testing.T) {
		svc, cs, repo, rt := setupManagedSystemServiceWithMocks(t)
		t.Setenv("OPEN_IGA_TEST_SCOPED_ENV__123456789012", "tenant-value")
		required := true
		spec := &domain.ConnectorSpec{
			Name:   "aws",
			Config: []domain.Config{{Name: "OPEN_IGA_TEST_SCOPED_ENV", Required: &required}},
		}
		seedConnector(cs, "scoped-env-id", domain.ConnectorValidationResult{
			Status:        domain.ConnectorValidationSuccess,
			ConnectorUrl:  "https://conn",
			ConnectorHash: "hash",
			ConnectorSpec: spec,
		})
		want := &domain.ManagedSystem{Id: "ms-3", Name: "aws"}
		repo.EXPECT().CreateManagedSystem(gomock.Any(), "aws", "https://conn", "hash", spec, tenants).Return(want, nil)
		rt.EXPECT().CompileConnector(gomock.Any(), "https://conn", "hash", spec)

		ms, err := svc.Onboard(context.TODO(), "scoped-env-id", tenants)

		assert.NoError(t, err)
		assert.Equal(t, want, ms)
	})

	t.Run("creates a managed system when the connector passed validation", func(t *testing.T) {
		svc, cs, repo, rt := setupManagedSystemServiceWithMocks(t)
		seedConnector(cs, "ok-id", domain.ConnectorValidationResult{
			Status:        domain.ConnectorValidationSuccess,
			ConnectorUrl:  "https://conn",
			ConnectorHash: "hash",
			ConnectorSpec: &domain.ConnectorSpec{Name: "aws"},
		})
		want := &domain.ManagedSystem{Id: "ms-1", Name: "aws"}
		repo.EXPECT().CreateManagedSystem(gomock.Any(), "aws", "https://conn", "hash", &domain.ConnectorSpec{Name: "aws"}, tenants).Return(want, nil)
		rt.EXPECT().CompileConnector(gomock.Any(), "https://conn", "hash", gomock.Any())

		ms, err := svc.Onboard(context.TODO(), "ok-id", tenants)

		assert.NoError(t, err)
		assert.Equal(t, want, ms)
	})

	t.Run("propagates repository errors", func(t *testing.T) {
		svc, cs, repo, _ := setupManagedSystemServiceWithMocks(t)
		seedConnector(cs, "ok-id", domain.ConnectorValidationResult{
			Status:        domain.ConnectorValidationSuccess,
			ConnectorUrl:  "https://conn",
			ConnectorHash: "hash",
			ConnectorSpec: &domain.ConnectorSpec{Name: "aws"},
		})
		repo.EXPECT().CreateManagedSystem(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any()).Return(nil, errors.New("db down"))

		ms, err := svc.Onboard(context.TODO(), "ok-id", tenants)

		assert.Nil(t, ms)
		assert.ErrorContains(t, err, "db down")
	})
}

func TestManagedSystemService_OnboardTenant(t *testing.T) {
	required := true
	spec := &domain.ConnectorSpec{
		Name:   "aws",
		Config: []domain.Config{{Name: "OPEN_IGA_TENANT_TOKEN", Required: &required}},
	}
	ms := &domain.ManagedSystem{Id: "ms-1", Name: "aws", ConnectorSpec: spec}
	existing := []*domain.ManagedSystemTenant{
		{Id: "t-1", ManagedSystemId: "ms-1", ExternalId: "a_b", Name: "Tenant A"},
		{Id: "t-2", ManagedSystemId: "ms-1", ExternalId: "Prod", Name: "Production"},
	}

	t.Run("creates tenant when config is present and no suffix collision", func(t *testing.T) {
		svc, _, repo, _ := setupManagedSystemServiceWithMocks(t)
		t.Setenv("OPEN_IGA_TENANT_TOKEN__STAGING", "secret")
		want := &domain.ManagedSystemTenant{Id: "t-3", ManagedSystemId: "ms-1", ExternalId: "staging", Name: "Staging"}

		repo.EXPECT().GetManagedSystem(gomock.Any(), "ms-1").Return(ms, nil)
		repo.EXPECT().ListManagedSystemTenants(gomock.Any(), "ms-1").Return(existing, nil)
		repo.EXPECT().CreateManagedSystemTenant(gomock.Any(), "ms-1", "staging", "Staging").Return(want, true, nil)

		got, created, err := svc.OnboardTenant(context.TODO(), "ms-1", "staging", "Staging")

		assert.NoError(t, err)
		assert.True(t, created)
		assert.Equal(t, want, got)
	})

	t.Run("rejects punctuation suffix collision a-b vs a_b", func(t *testing.T) {
		svc, _, repo, _ := setupManagedSystemServiceWithMocks(t)
		repo.EXPECT().GetManagedSystem(gomock.Any(), "ms-1").Return(ms, nil)
		repo.EXPECT().ListManagedSystemTenants(gomock.Any(), "ms-1").Return(existing, nil)

		got, created, err := svc.OnboardTenant(context.TODO(), "ms-1", "a-b", "Tenant B")

		assert.Nil(t, got)
		assert.False(t, created)
		assert.ErrorIs(t, err, domain.ErrTenantEnvSuffixCollision)
	})

	t.Run("rejects case suffix collision prod vs Prod", func(t *testing.T) {
		svc, _, repo, _ := setupManagedSystemServiceWithMocks(t)
		repo.EXPECT().GetManagedSystem(gomock.Any(), "ms-1").Return(ms, nil)
		repo.EXPECT().ListManagedSystemTenants(gomock.Any(), "ms-1").Return(existing, nil)

		got, created, err := svc.OnboardTenant(context.TODO(), "ms-1", "prod", "Prod Lower")

		assert.Nil(t, got)
		assert.False(t, created)
		assert.ErrorIs(t, err, domain.ErrTenantEnvSuffixCollision)
	})

	t.Run("rejects new tenant with missing required config before inserting", func(t *testing.T) {
		svc, _, repo, _ := setupManagedSystemServiceWithMocks(t)
		repo.EXPECT().GetManagedSystem(gomock.Any(), "ms-1").Return(ms, nil)
		repo.EXPECT().ListManagedSystemTenants(gomock.Any(), "ms-1").Return(existing, nil)

		got, created, err := svc.OnboardTenant(context.TODO(), "ms-1", "dev", "Dev")

		assert.Nil(t, got)
		assert.False(t, created)
		assert.ErrorIs(t, err, domain.ErrMissingRequiredEnvVars)
		assert.ErrorContains(t, err, "OPEN_IGA_TENANT_TOKEN__DEV")
	})

	t.Run("keeps idempotent behavior when re-adding an existing tenant", func(t *testing.T) {
		svc, _, repo, _ := setupManagedSystemServiceWithMocks(t)
		repo.EXPECT().GetManagedSystem(gomock.Any(), "ms-1").Return(ms, nil)
		repo.EXPECT().ListManagedSystemTenants(gomock.Any(), "ms-1").Return(existing, nil)
		repo.EXPECT().CreateManagedSystemTenant(gomock.Any(), "ms-1", "Prod", "Production").Return(existing[1], false, nil)

		got, created, err := svc.OnboardTenant(context.TODO(), "ms-1", "Prod", "Production")

		assert.NoError(t, err)
		assert.False(t, created)
		assert.Equal(t, existing[1], got)
	})
}

func TestManagedSystemService_ListManagedSystems(t *testing.T) {
	t.Run("returns the managed systems from the repository", func(t *testing.T) {
		svc, _, repo, _ := setupManagedSystemServiceWithMocks(t)
		want := []*domain.ManagedSystem{{Id: "a", Name: "aws"}, {Id: "b", Name: "gcp"}}
		repo.EXPECT().ListManagedSystems(gomock.Any()).Return(want, nil)

		got, err := svc.ListManagedSystems(context.TODO())

		assert.NoError(t, err)
		assert.Equal(t, want, got)
	})

	t.Run("propagates repository errors", func(t *testing.T) {
		svc, _, repo, _ := setupManagedSystemServiceWithMocks(t)
		repo.EXPECT().ListManagedSystems(gomock.Any()).Return(nil, errors.New("db down"))

		got, err := svc.ListManagedSystems(context.TODO())

		assert.Nil(t, got)
		assert.ErrorContains(t, err, "db down")
	})
}
