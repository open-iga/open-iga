package repository

import (
	"testing"
	"time"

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

func TestAccountRepository_ListIdentityDrift(t *testing.T) {
	SetupIdentity(t)
	_, hrTenantId := createSystemWithTenant(t, "drift-hr")
	_, awsTenantId := createSystemWithTenant(t, "drift-aws")
	emails := []string{"alice@acme.com", "bob@acme.com", "dave@acme.com"}
	t.Cleanup(func() {
		deleteRows(t, "DELETE FROM account WHERE tenant_id = $1", awsTenantId)
		deleteRows(t, "DELETE FROM identity_source WHERE tenant_id = $1", hrTenantId)
		deleteRows(t, "DELETE FROM identity WHERE email = ANY($1)", emails)
	})
	savePerson := func(t *testing.T, id, email string, status domain.SourceIdentityStatus) {
		person := domain.SourceIdentity{IdentityID: id, Status: status, Email: email, Firstname: id, Lastname: "", ManagerID: "", Metadata: nil}
		require.NoError(t, repository.IdentityRepository.SaveSourceIdentity(t.Context(), hrTenantId, person))
	}
	saveAccount := func(t *testing.T, id, email string, enabled bool, kind domain.AccountKind) {
		listed := domain.ListedAccount{AccountID: id, Email: email, Enabled: enabled, Kind: kind}
		_, err := repository.AccountRepository.UpsertDiscoveredAccount(t.Context(), awsTenantId, "iam-user", listed)
		require.NoError(t, err)
	}

	t.Run("lists the enabled human accounts whose owner left or that have no owner", func(t *testing.T) {
		savePerson(t, "dave", "dave@acme.com", domain.SourceIdentityActive)
		saveAccount(t, "arn:deleted", "nobody@acme.com", true, domain.AccountKindHuman)
		var seenSince time.Time
		require.NoError(t, conn.QueryRow(t.Context(), "SELECT clock_timestamp()").Scan(&seenSince))

		savePerson(t, "alice", "alice@acme.com", domain.SourceIdentityActive)
		savePerson(t, "bob", "bob@acme.com", domain.SourceIdentityInactive)
		saveAccount(t, "arn:alice", "Alice@Acme.com", true, domain.AccountKindHuman)
		saveAccount(t, "arn:bob", "bob@acme.com", true, domain.AccountKindHuman)
		saveAccount(t, "arn:bob-disabled", "bob@acme.com", false, domain.AccountKindHuman)
		saveAccount(t, "arn:dave", "dave@acme.com", true, domain.AccountKindHuman)
		saveAccount(t, "arn:console-admin", mockOauthUser.Email, true, domain.AccountKindHuman)
		saveAccount(t, "arn:no-email", "", true, domain.AccountKindHuman)
		saveAccount(t, "arn:deployer", "", true, domain.AccountKindService)

		findings, err := repository.AccountRepository.ListIdentityDrift(t.Context(), seenSince)

		require.NoError(t, err)
		finding := func(driftType domain.IdentityDriftType, id, email string) domain.IdentityDriftFinding {
			return domain.IdentityDriftFinding{Type: driftType, System: "drift-aws", Tenant: "Tenant 1", Resource: "iam-user", ExternalId: id, Email: email}
		}
		assert.ElementsMatch(t, []domain.IdentityDriftFinding{
			finding(domain.IdentityDriftOwnerLeft, "arn:bob", "bob@acme.com"),
			finding(domain.IdentityDriftOwnerLeft, "arn:dave", "dave@acme.com"),
			finding(domain.IdentityDriftNoOwner, "arn:console-admin", mockOauthUser.Email),
			finding(domain.IdentityDriftNoOwner, "arn:no-email", ""),
		}, findings, "alice is active in any case, disabled and service accounts are ignored, an account the run did not see is gone, and dave was not seen in HR since the run started")
	})
}
