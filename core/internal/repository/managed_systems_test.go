package repository

import (
	"testing"

	"github.com/google/uuid"
	"github.com/open-iga/core/internal/domain"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// createSystemWithTenant onboards a system with one tenant and removes both after the test.
func createSystemWithTenant(t *testing.T, name string) (managedSystemId string, tenantId uuid.UUID) {
	t.Helper()

	managedSystem, err := repository.ManagedSystemRepository.CreateManagedSystem(t.Context(), name, "https://example.com/c.wasm", "hash", &domain.ConnectorSpec{Type: domain.SinkConnector},
		[]domain.NewTenant{{ExternalId: "tenant-1", Name: "Tenant 1"}})
	require.NoError(t, err)
	t.Cleanup(func() {
		deleteRows(t, "DELETE FROM managed_system_tenant WHERE managed_system_id = $1", managedSystem.Id)
		deleteRows(t, "DELETE FROM managed_system WHERE id = $1", managedSystem.Id)
	})

	tenants, err := repository.ManagedSystemRepository.ListManagedSystemTenants(t.Context(), managedSystem.Id)
	require.NoError(t, err)
	require.Len(t, tenants, 1)

	return managedSystem.Id, uuid.MustParse(tenants[0].Id)
}

func TestManagedSystemRepository_CreateManagedSystem(t *testing.T) {
	t.Run("saves the system with its tenants", func(t *testing.T) {
		managedSystemId, _ := createSystemWithTenant(t, "create-test-system")

		tenants, err := repository.ManagedSystemRepository.ListManagedSystemTenants(t.Context(), managedSystemId)
		require.NoError(t, err)
		assert.Equal(t, "tenant-1", tenants[0].ExternalId)
		assert.Equal(t, "Tenant 1", tenants[0].Name)
	})

	t.Run("saves nothing when a tenant cannot be saved", func(t *testing.T) {
		_, err := repository.ManagedSystemRepository.CreateManagedSystem(t.Context(), "rollback-test-system", "https://example.com/c.wasm", "hash", &domain.ConnectorSpec{Type: domain.SinkConnector},
			[]domain.NewTenant{{ExternalId: "tenant-1", Name: "Tenant"}, {ExternalId: "tenant-2", Name: "Tenant"}})
		require.Error(t, err)

		_, err = repository.ManagedSystemRepository.GetManagedSystemByName(t.Context(), "rollback-test-system")
		assert.ErrorIs(t, err, domain.ErrManagedSystemNotFound)
	})
}
