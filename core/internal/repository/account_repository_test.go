package repository

import (
	"testing"

	"github.com/open-iga/core/internal/domain"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAccountRepository_UpsertAccount(t *testing.T) {
	SetupIdentity(t)
	_, tenantId := createSystemWithTenant(t, "account-test-system")
	t.Cleanup(func() { deleteRows(t, "DELETE FROM account WHERE identity_id = $1", identity.Id) })

	first, err := repository.AccountRepository.UpsertAccount(t.Context(), tenantId, identity.Id, "arn-1")
	require.NoError(t, err)
	assert.Equal(t, "arn-1", first.ExternalId)

	second, err := repository.AccountRepository.UpsertAccount(t.Context(), tenantId, identity.Id, "arn-1")
	require.NoError(t, err)
	assert.Equal(t, first.Id, second.Id, "saving the same account again keeps one account")

	_, err = repository.AccountRepository.UpsertAccount(t.Context(), tenantId, identity.Id, "arn-2")
	assert.ErrorIs(t, err, domain.ErrAccountConflict, "another account id is never written over the stored one")

	loaded, err := repository.AccountRepository.GetAccount(t.Context(), tenantId, identity.Id)
	require.NoError(t, err)
	assert.Equal(t, "arn-1", loaded.ExternalId)
}
