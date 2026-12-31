package domain

import (
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMissingRequiredEnvVars(t *testing.T) {
	required, optional := true, false
	spec := ConnectorSpec{
		Config: []Config{
			{Name: "OPEN_IGA_TEST_ENDPOINT", Required: &required},
			{Name: "OPEN_IGA_TEST_REGION", Required: &optional},
			{Name: "OPEN_IGA_TEST_TOKEN", Required: &required},
			{Name: "OPEN_IGA_TEST_EMPTY", Required: &required},
		},
	}

	t.Setenv("OPEN_IGA_TEST_TOKEN", "set")
	t.Setenv("OPEN_IGA_TEST_EMPTY", "")

	got := spec.MissingRequiredEnvVars()

	if !slices.Equal(got, []string{"OPEN_IGA_TEST_ENDPOINT", "OPEN_IGA_TEST_EMPTY"}) {
		t.Fatalf("expected ENDPOINT and EMPTY missing, got %v", got)
	}

	t.Run("operation-level config", func(t *testing.T) {
		spec := ConnectorSpec{Actions: map[string]AccountActions{
			"user": {Create: &Operation{Config: []Config{
				{Name: "OPEN_IGA_TEST_ROLE_ARN", Required: &required},
				{Name: "OPEN_IGA_TEST_ROLE_OPT", Required: &optional},
			}}},
		}}
		if got := spec.MissingRequiredEnvVars(); !slices.Equal(got, []string{"OPEN_IGA_TEST_ROLE_ARN"}) {
			t.Fatalf("expected ROLE_ARN missing, got %v", got)
		}
	})
}

func TestConfigRejectsDefaultOnRequiredConfig(t *testing.T) {
	required, optional, pageSize := true, false, "50"

	assert.ErrorContains(t, Config{Name: "PAGE_SIZE", Description: "x", Required: &required, Default: &pageSize}.Validate(), "a required config cannot have a default")
	assert.NoError(t, Config{Name: "PAGE_SIZE", Description: "x", Required: &optional, Default: &pageSize}.Validate())
}

func TestConfigRejectsAppEnvKey(t *testing.T) {
	required := true
	if err := (Config{Name: "DATABASE_URL", Description: "x", Required: &required}).Validate(); err == nil {
		t.Fatal("expected app env key to be rejected")
	}
	if err := (Config{Name: "AWS_REGION", Description: "x", Required: &required}).Validate(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestConfigRejectsDoubleUnderscoreAndTrailingUnderscore(t *testing.T) {
	required := true

	assert.ErrorContains(t, Config{Name: "A__B", Description: "x", Required: &required}.Validate(), `cannot contain "__" or end with "_"`)
	assert.ErrorContains(t, Config{Name: "A_", Description: "x", Required: &required}.Validate(), `cannot contain "__" or end with "_"`)
	assert.NoError(t, Config{Name: "A_B_C", Description: "x", Required: &required}.Validate())
}

func TestValidateRejectsUndeclaredEndpointVars(t *testing.T) {
	t.Run("rejects undeclared endpoint var", func(t *testing.T) {
		manifest := strings.Replace(
			sourceManifest,
			`"url": "https://api.personio.de/v2/persons"`,
			`"url": "https://{{UNDECLARED_HOST}}/v2/persons"`,
			1,
		)

		_, err := NewConnectorSpec([]byte(manifest))
		require.Error(t, err)
		assert.ErrorContains(t, err, `references undeclared config "UNDECLARED_HOST"`)
	})

	t.Run("accepts endpoint var declared in top-level config", func(t *testing.T) {
		manifest := strings.Replace(
			sourceManifest,
			`"url": "https://api.personio.de/v2/persons"`,
			`"url": "https://api.personio.de/{{PERSONIO_CLIENT_ID}}/persons"`,
			1,
		)

		_, err := NewConnectorSpec([]byte(manifest))
		require.NoError(t, err)
	})

	t.Run("accepts endpoint var declared in operation config", func(t *testing.T) {
		manifest := strings.Replace(
			sourceManifest,
			`"url": "https://api.personio.de/v2/persons"`,
			`"url": "https://{{OP_HOST}}/v2/persons"`,
			1,
		)
		manifest = strings.Replace(
			manifest,
			`"config": []`,
			`"config": [{"name": "OP_HOST", "description": "Host", "required": true}]`,
			1,
		)

		_, err := NewConnectorSpec([]byte(manifest))
		require.NoError(t, err)
	})
}

func TestNormalizeTenantEnvSuffixAndToTenantEnvName(t *testing.T) {
	assert.Equal(t, "PROD_EU_1", NormalizeTenantEnvSuffix("prod-eu.1"))
	assert.Equal(t, "123456789012", NormalizeTenantEnvSuffix("123456789012"))
	assert.Equal(t, "API_KEY__PROD_EU_1", ToTenantEnvName("API_KEY", "prod-eu.1"))
}

func TestTenantScopedEnvLookupMatrix(t *testing.T) {
	required, optional := true, false
	makeSpec := func(req bool) *ConnectorSpec {
		return &ConnectorSpec{
			Config: []Config{{Name: "OPEN_IGA_MATRIX_VAR", Required: &req}},
			Identities: map[string]IdentityOperations{
				"person": {List: &Operation{
					Endpoints: []Endpoint{{Method: "GET", URL: "https://example.com/people"}},
				}},
			},
		}
	}

	t.Run("required var with tenant", func(t *testing.T) {
		spec := makeSpec(required)

		t.Run("scoped set overrides unscoped", func(t *testing.T) {
			t.Setenv("OPEN_IGA_MATRIX_VAR", "shared")
			t.Setenv("OPEN_IGA_MATRIX_VAR__ACME_1", "scoped")

			cfg, _, err := spec.ResolveOperation(IdentityKind, "person", "list", "acme-1")
			require.NoError(t, err)
			assert.Equal(t, map[string]string{"OPEN_IGA_MATRIX_VAR": "scoped"}, cfg)
			assert.Equal(t, map[string]string{"OPEN_IGA_MATRIX_VAR": "OPEN_IGA_MATRIX_VAR__ACME_1"}, spec.ListConfigSources("acme-1"))
		})

		t.Run("scoped empty wins and fails without falling back to unscoped", func(t *testing.T) {
			t.Setenv("OPEN_IGA_MATRIX_VAR", "shared")
			t.Setenv("OPEN_IGA_MATRIX_VAR__ACME_1", "")

			_, _, err := spec.ResolveOperation(IdentityKind, "person", "list", "acme-1")
			require.Error(t, err)
			assert.ErrorIs(t, err, ErrMissingRequiredEnvVars)
			assert.ErrorContains(t, err, "OPEN_IGA_MATRIX_VAR__ACME_1 is empty: set a value or remove it")
			assert.Equal(t, map[string]string{"OPEN_IGA_MATRIX_VAR": "OPEN_IGA_MATRIX_VAR__ACME_1"}, spec.ListConfigSources("acme-1"))
		})

		t.Run("scoped unset falls back to unscoped when set", func(t *testing.T) {
			t.Setenv("OPEN_IGA_MATRIX_VAR", "shared")

			cfg, _, err := spec.ResolveOperation(IdentityKind, "person", "list", "acme-1")
			require.NoError(t, err)
			assert.Equal(t, map[string]string{"OPEN_IGA_MATRIX_VAR": "shared"}, cfg)
			assert.Equal(t, map[string]string{"OPEN_IGA_MATRIX_VAR": "OPEN_IGA_MATRIX_VAR"}, spec.ListConfigSources("acme-1"))
		})

		t.Run("scoped unset and unscoped empty fails", func(t *testing.T) {
			t.Setenv("OPEN_IGA_MATRIX_VAR", "")

			_, _, err := spec.ResolveOperation(IdentityKind, "person", "list", "acme-1")
			require.Error(t, err)
			assert.ErrorIs(t, err, ErrMissingRequiredEnvVars)
			assert.ErrorContains(t, err, "OPEN_IGA_MATRIX_VAR__ACME_1 (or OPEN_IGA_MATRIX_VAR for all tenants)")
		})

		t.Run("both unset fails", func(t *testing.T) {
			_, _, err := spec.ResolveOperation(IdentityKind, "person", "list", "acme-1")
			require.Error(t, err)
			assert.ErrorIs(t, err, ErrMissingRequiredEnvVars)
			assert.ErrorContains(t, err, "OPEN_IGA_MATRIX_VAR__ACME_1 (or OPEN_IGA_MATRIX_VAR for all tenants)")
			assert.Empty(t, spec.ListConfigSources("acme-1"))
		})
	})

	t.Run("optional var with tenant", func(t *testing.T) {
		spec := makeSpec(optional)

		t.Run("scoped set overrides unscoped", func(t *testing.T) {
			t.Setenv("OPEN_IGA_MATRIX_VAR", "shared")
			t.Setenv("OPEN_IGA_MATRIX_VAR__ACME_1", "scoped")

			cfg, _, err := spec.ResolveOperation(IdentityKind, "person", "list", "acme-1")
			require.NoError(t, err)
			assert.Equal(t, map[string]string{"OPEN_IGA_MATRIX_VAR": "scoped"}, cfg)
			assert.Equal(t, map[string]string{"OPEN_IGA_MATRIX_VAR": "OPEN_IGA_MATRIX_VAR__ACME_1"}, spec.ListConfigSources("acme-1"))
		})

		t.Run("scoped empty sends empty string without falling back to unscoped", func(t *testing.T) {
			t.Setenv("OPEN_IGA_MATRIX_VAR", "shared")
			t.Setenv("OPEN_IGA_MATRIX_VAR__ACME_1", "")

			cfg, _, err := spec.ResolveOperation(IdentityKind, "person", "list", "acme-1")
			require.NoError(t, err)
			assert.Equal(t, map[string]string{"OPEN_IGA_MATRIX_VAR": ""}, cfg)
			assert.Equal(t, map[string]string{"OPEN_IGA_MATRIX_VAR": "OPEN_IGA_MATRIX_VAR__ACME_1"}, spec.ListConfigSources("acme-1"))
		})

		t.Run("scoped unset falls back to unscoped", func(t *testing.T) {
			t.Setenv("OPEN_IGA_MATRIX_VAR", "shared")

			cfg, _, err := spec.ResolveOperation(IdentityKind, "person", "list", "acme-1")
			require.NoError(t, err)
			assert.Equal(t, map[string]string{"OPEN_IGA_MATRIX_VAR": "shared"}, cfg)
			assert.Equal(t, map[string]string{"OPEN_IGA_MATRIX_VAR": "OPEN_IGA_MATRIX_VAR"}, spec.ListConfigSources("acme-1"))
		})

		t.Run("scoped unset and unscoped empty sends empty string", func(t *testing.T) {
			t.Setenv("OPEN_IGA_MATRIX_VAR", "")

			cfg, _, err := spec.ResolveOperation(IdentityKind, "person", "list", "acme-1")
			require.NoError(t, err)
			assert.Equal(t, map[string]string{"OPEN_IGA_MATRIX_VAR": ""}, cfg)
		})

		t.Run("both unset omits key so SDK applies default", func(t *testing.T) {
			cfg, _, err := spec.ResolveOperation(IdentityKind, "person", "list", "acme-1")
			require.NoError(t, err)
			assert.Empty(t, cfg)
			assert.Empty(t, spec.ListConfigSources("acme-1"))
		})
	})

	t.Run("without tenant looks up only unscoped env var", func(t *testing.T) {
		spec := makeSpec(required)
		t.Setenv("OPEN_IGA_MATRIX_VAR__ACME_1", "scoped-only")

		_, _, err := spec.ResolveOperation(IdentityKind, "person", "list", "")
		require.Error(t, err)
		assert.ErrorIs(t, err, ErrMissingRequiredEnvVars)

		t.Setenv("OPEN_IGA_MATRIX_VAR", "unscoped")
		cfg, _, err := spec.ResolveOperation(IdentityKind, "person", "list", "")
		require.NoError(t, err)
		assert.Equal(t, map[string]string{"OPEN_IGA_MATRIX_VAR": "unscoped"}, cfg)
	})
}

func TestCheckRequiredConfig(t *testing.T) {
	required := true
	spec := &ConnectorSpec{
		Config: []Config{{Name: "OPEN_IGA_CHECK_TOKEN", Required: &required}},
		Actions: map[string]AccountActions{
			"user": {Create: &Operation{Config: []Config{{Name: "OPEN_IGA_CHECK_ROLE", Required: &required}}}},
		},
	}

	t.Setenv("OPEN_IGA_CHECK_TOKEN__PROD", "secret-prod")
	t.Setenv("OPEN_IGA_CHECK_ROLE__PROD", "arn:prod")
	t.Setenv("OPEN_IGA_CHECK_TOKEN__STAGING", "")

	err := spec.CheckRequiredConfig([]string{"prod", "staging", "dev"})
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrMissingRequiredEnvVars)
	assert.NotContains(t, err.Error(), `"prod"`)
	assert.Contains(t, err.Error(), `tenant "staging": OPEN_IGA_CHECK_TOKEN__STAGING is empty: set a value or remove it, OPEN_IGA_CHECK_ROLE__STAGING (or OPEN_IGA_CHECK_ROLE for all tenants)`)
	assert.Contains(t, err.Error(), `tenant "dev": OPEN_IGA_CHECK_TOKEN__DEV (or OPEN_IGA_CHECK_TOKEN for all tenants), OPEN_IGA_CHECK_ROLE__DEV (or OPEN_IGA_CHECK_ROLE for all tenants)`)
	assert.NotContains(t, err.Error(), "secret-prod")
}
