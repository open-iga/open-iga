package common

import (
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestConfigManager(t *testing.T) {
	t.Run("fails when HOST_URL is missing in env ", func(t *testing.T) {
		_, err := NewAppConfig()

		require.ErrorContains(t, err, "HOST_URL: ")
	})

	t.Run("fails when GOOGLE_OAUTH_CLIENT_ID is missing in env", func(t *testing.T) {
		t.Setenv("HOST_URL", "http://localhost:8080")

		_, err := NewAppConfig()

		require.ErrorContains(t, err, "GOOGLE_OAUTH_CLIENT_ID: ")
	})

	t.Run("fails when GOOGLE_OAUTH_CLIENT_SECRET is missing in env", func(t *testing.T) {
		t.Setenv("HOST_URL", "http://localhost:8080")
		t.Setenv("GOOGLE_OAUTH_CLIENT_ID", "dummy-client-id")

		_, err := NewAppConfig()

		require.ErrorContains(t, err, "GOOGLE_OAUTH_CLIENT_SECRET: ")
	})

	t.Run("fails when DB url is missing in env", func(t *testing.T) {
		t.Setenv("HOST_URL", "http://localhost:8080")
		t.Setenv("GOOGLE_OAUTH_CLIENT_ID", "dummy-client-id")
		t.Setenv("GOOGLE_OAUTH_CLIENT_SECRET", "dummy-client-secret")

		_, err := NewAppConfig()

		require.ErrorContains(t, err, "DATABASE_URL: ")
	})

	t.Run("fails when SMTP_HOST is set without SMTP_FROM", func(t *testing.T) {
		t.Setenv("HOST_URL", "http://localhost:8080")
		t.Setenv("GOOGLE_OAUTH_CLIENT_ID", "dummy-client-id")
		t.Setenv("GOOGLE_OAUTH_CLIENT_SECRET", "dummy-client-secret")
		t.Setenv("DATABASE_URL", "postgres://test:test@localhost:5432/open_iga")
		t.Setenv("SMTP_HOST", "smtp.example.com")

		_, err := NewAppConfig()

		require.ErrorContains(t, err, "SMTP_FROM: ")
	})

	t.Run("returns AppConfig with correct values when all env variables are set", func(t *testing.T) {
		t.Setenv("HOST_URL", "http://localhost:8080")
		t.Setenv("GOOGLE_OAUTH_CLIENT_ID", "dummy-client-id")
		t.Setenv("GOOGLE_OAUTH_CLIENT_SECRET", "dummy-client-secret")
		t.Setenv("DATABASE_URL", "postgres://test:test@localhost:5432/open_iga")

		config, err := NewAppConfig()

		require.NoError(t, err)
		assert.Equal(t, &AppConfig{
			Port:    ":8080",
			HostUrl: "http://localhost:8080",
			Oauth: struct{ Google OauthConfig }{
				Google: OauthConfig{
					ClientId:     "dummy-client-id",
					ClientSecret: "dummy-client-secret",
				},
			},
			Database: Database{
				URL: "postgres://test:test@localhost:5432/open_iga",
			},
			Redirect: Redirect{
				Home:               "/",
				SignIn:             "/auth/sign-in",
				GoogleAuthCallback: "/auth/google/callback",
			},
			Smtp: Smtp{Port: "587"},
		}, config)
	})
}

func TestListEnvVars(t *testing.T) {
	t.Run("lists every env var with its required flag and default, sorted by name", func(t *testing.T) {
		envVars := ListEnvVars()

		require.Len(t, envVars, len(StructToMap(configFromEnv)))
		assert.True(t, slices.IsSortedFunc(envVars, func(left, right EnvVar) int { return strings.Compare(left.Name, right.Name) }))
		assert.Contains(t, envVars, EnvVar{Name: "DATABASE_URL", Description: "PostgreSQL connection string", Required: true})
		assert.Contains(t, envVars, EnvVar{Name: "PORT", Description: "Port to listen on", Required: true, Default: "8080"})
		assert.Contains(t, envVars, EnvVar{Name: "SMTP_HOST", Description: "SMTP server host for connector emails; empty disables sending; not required: no connector operation sends an email for now", Required: false})
	})
}
