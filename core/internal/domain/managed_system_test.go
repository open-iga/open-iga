package domain

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidateNewTenants_RejectsEnvSuffixCollisions(t *testing.T) {
	t.Run("rejects punctuation collision a-b vs a_b", func(t *testing.T) {
		err := ValidateNewTenants([]NewTenant{
			{ExternalId: "a-b", Name: "Tenant A"},
			{ExternalId: "a_b", Name: "Tenant B"},
		})

		require.Error(t, err)
		assert.ErrorIs(t, err, ErrInvalidTenants)
		assert.ErrorIs(t, err, ErrTenantEnvSuffixCollision)
		assert.ErrorContains(t, err, `"a-b"`)
		assert.ErrorContains(t, err, `"a_b"`)
	})

	t.Run("rejects case collision Prod vs prod", func(t *testing.T) {
		err := ValidateNewTenants([]NewTenant{
			{ExternalId: "Prod", Name: "Production"},
			{ExternalId: "prod", Name: "Prod Lower"},
		})

		require.Error(t, err)
		assert.ErrorIs(t, err, ErrInvalidTenants)
		assert.ErrorIs(t, err, ErrTenantEnvSuffixCollision)
		assert.ErrorContains(t, err, `"Prod"`)
		assert.ErrorContains(t, err, `"prod"`)
	})

	t.Run("accepts distinct normalized suffixes", func(t *testing.T) {
		err := ValidateNewTenants([]NewTenant{
			{ExternalId: "prod-us", Name: "Prod US"},
			{ExternalId: "prod-eu", Name: "Prod EU"},
		})

		require.NoError(t, err)
	})
}

func TestCheckTenantEnvSuffixCollision(t *testing.T) {
	existing := []*ManagedSystemTenant{
		{Id: "t1", ExternalId: "a_b", Name: "Tenant A"},
		{Id: "t2", ExternalId: "Prod", Name: "Production"},
	}

	t.Run("rejects a-b against existing a_b", func(t *testing.T) {
		err := CheckTenantEnvSuffixCollision(existing, "a-b")
		require.Error(t, err)
		assert.ErrorIs(t, err, ErrTenantEnvSuffixCollision)
		assert.ErrorContains(t, err, `"a-b"`)
		assert.ErrorContains(t, err, `"a_b"`)
	})

	t.Run("rejects prod against existing Prod", func(t *testing.T) {
		err := CheckTenantEnvSuffixCollision(existing, "prod")
		require.Error(t, err)
		assert.ErrorIs(t, err, ErrTenantEnvSuffixCollision)
		assert.ErrorContains(t, err, `"prod"`)
		assert.ErrorContains(t, err, `"Prod"`)
	})

	t.Run("allows exact same externalId for idempotent re-add", func(t *testing.T) {
		assert.NoError(t, CheckTenantEnvSuffixCollision(existing, "a_b"))
	})

	t.Run("allows non-colliding externalId", func(t *testing.T) {
		assert.NoError(t, CheckTenantEnvSuffixCollision(existing, "staging"))
	})
}
