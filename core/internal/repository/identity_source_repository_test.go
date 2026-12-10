package repository

import (
	"testing"

	"github.com/google/uuid"
	"github.com/open-iga/core/internal/domain"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestIdentityRepository_SaveSourceIdentity(t *testing.T) {
	SetupIdentity(t)
	_, tenantId := createSystemWithTenant(t, "identity-source-test-system")
	t.Cleanup(func() {
		deleteRows(t, "DELETE FROM identity_source WHERE tenant_id = $1", tenantId)
		deleteRows(t, "DELETE FROM identity WHERE email = $1", "grace@example.com")
	})
	grace := domain.SourceIdentity{IdentityID: "4711", Status: domain.SourceIdentityActive, Email: "grace@example.com", Firstname: "Grace", Lastname: "Hopper", ManagerID: "4200"}

	t.Run("a new person creates an identity and links it", func(t *testing.T) {
		require.NoError(t, repository.IdentityRepository.SaveSourceIdentity(t.Context(), tenantId, grace))

		identityId, status := getIdentitySource(t, tenantId, "4711")
		assert.Equal(t, "active", status)
		assert.Equal(t, "Grace", getIdentityFirstName(t, identityId))
	})

	t.Run("the same person again keeps the identity and updates the source data", func(t *testing.T) {
		require.NoError(t, repository.IdentityRepository.SaveSourceIdentity(t.Context(), tenantId, grace))
		firstIdentityId, _ := getIdentitySource(t, tenantId, "4711")
		leaver := grace
		leaver.Status = domain.SourceIdentityInactive
		leaver.Firstname = "Grace B."

		require.NoError(t, repository.IdentityRepository.SaveSourceIdentity(t.Context(), tenantId, leaver))

		identityId, status := getIdentitySource(t, tenantId, "4711")
		assert.Equal(t, firstIdentityId, identityId)
		assert.Equal(t, "inactive", status)
		assert.Equal(t, "Grace B.", getIdentityFirstName(t, identityId))
	})

	t.Run("a person with the email of a signed-in identity is linked to it", func(t *testing.T) {
		person := domain.SourceIdentity{IdentityID: "4712", Status: domain.SourceIdentityActive, Email: identity.Email, Firstname: "Ada", Lastname: "Lovelace"}

		require.NoError(t, repository.IdentityRepository.SaveSourceIdentity(t.Context(), tenantId, person))

		identityId, _ := getIdentitySource(t, tenantId, "4712")
		assert.Equal(t, identity.Id, identityId)
	})

	t.Run("a second person with the email of a linked identity is refused", func(t *testing.T) {
		require.NoError(t, repository.IdentityRepository.SaveSourceIdentity(t.Context(), tenantId, grace))
		rehire := grace
		rehire.IdentityID = "5000"

		err := repository.IdentityRepository.SaveSourceIdentity(t.Context(), tenantId, rehire)

		assert.ErrorIs(t, err, domain.ErrIdentityLinkedToOtherSourcePerson)
	})
}

func getIdentitySource(t *testing.T, tenantId uuid.UUID, externalId string) (identityId uuid.UUID, status string) {
	t.Helper()

	err := conn.QueryRow(t.Context(), "SELECT identity_id, status FROM identity_source WHERE tenant_id = $1 AND external_id = $2", tenantId, externalId).Scan(&identityId, &status)
	require.NoError(t, err)

	return identityId, status
}

func getIdentityFirstName(t *testing.T, identityId uuid.UUID) string {
	t.Helper()

	var firstName string
	require.NoError(t, conn.QueryRow(t.Context(), "SELECT first_name FROM identity WHERE id = $1", identityId).Scan(&firstName))

	return firstName
}
