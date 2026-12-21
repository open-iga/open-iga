package repository

import (
	"testing"

	"github.com/open-iga/core/internal/domain"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAccountRepository_UpsertDiscoveredAccount(t *testing.T) {
	_, tenantId := createSystemWithTenant(t, "account-test-system")
	t.Cleanup(func() { deleteRows(t, "DELETE FROM account WHERE tenant_id = $1", tenantId) })

	listed := domain.ListedAccount{AccountID: "arn:grace", Email: "grace@acme.com", Enabled: true, Kind: domain.AccountKindHuman}
	first, err := repository.AccountRepository.UpsertDiscoveredAccount(t.Context(), tenantId, "iam-user", listed)
	require.NoError(t, err)

	listed.Enabled = false
	second, err := repository.AccountRepository.UpsertDiscoveredAccount(t.Context(), tenantId, "iam-user", listed)
	require.NoError(t, err)
	assert.Equal(t, first.Id, second.Id, "a run that finds the account again keeps one row")
	assert.False(t, second.Enabled, "a run saves the new state")

	service, err := repository.AccountRepository.UpsertDiscoveredAccount(t.Context(), tenantId, "iam-user",
		domain.ListedAccount{AccountID: "arn:deployer", Enabled: true, Kind: domain.AccountKindService})
	require.NoError(t, err)
	assert.Empty(t, service.Email, "an account without an email is saved too")
	assert.Equal(t, domain.AccountKindService, service.Kind)
}
