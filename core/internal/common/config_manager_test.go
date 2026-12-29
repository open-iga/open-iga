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
	t.Run("lists every env var with its required flag, modes and default, sorted by name", func(t *testing.T) {
		envVars := ListEnvVars()

		require.Len(t, envVars, len(StructToMap(configFromEnv)))
		assert.True(t, slices.IsSortedFunc(envVars, func(left, right EnvVar) int { return strings.Compare(left.Name, right.Name) }))
		for _, envVar := range envVars {
			assert.NotEmpty(t, envVar.Modes, envVar.Name)
		}

		assert.Contains(t, envVars, EnvVar{Name: "DATABASE_URL", Description: "PostgreSQL connection string", Required: true, Modes: []string{"normal", "lean"}})
		assert.Contains(t, envVars, EnvVar{Name: "PORT", Description: "Port to listen on", Required: true, Default: "8080", Modes: []string{"normal"}})
		assert.Contains(t, envVars, EnvVar{Name: "SMTP_HOST", Description: "SMTP server host for connector emails; empty disables sending; not required: no connector operation sends an email for now", Required: false, Modes: []string{"normal"}})
	})
}

func TestIsAppEnvKey(t *testing.T) {
	t.Run("returns true for normal-only and shared core env vars", func(t *testing.T) {
		assert.True(t, IsAppEnvKey("DATABASE_URL"))
		assert.True(t, IsAppEnvKey("GOOGLE_OAUTH_CLIENT_SECRET"))
		assert.True(t, IsAppEnvKey("SMTP_HOST"))
		assert.True(t, IsAppEnvKey("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT"))
		assert.False(t, IsAppEnvKey("AWS_REGION"))
	})
}

func TestNewLeanAppConfig(t *testing.T) {
	const leanDBURL = "postgres://lean:lean@127.0.0.1:54320/open_iga"

	t.Run("requires DATABASE_URL", func(t *testing.T) {
		t.Setenv("DATABASE_URL", "")

		_, err := NewLeanAppConfig()

		require.EqualError(t, err, "DATABASE_URL: cannot be blank. Details: PostgreSQL connection string")
	})

	t.Run("reads DATABASE_URL and OTEL env vars", func(t *testing.T) {
		t.Setenv("DATABASE_URL", leanDBURL)
		t.Setenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", "http://localhost:4318/v1/traces")
		t.Setenv("OTEL_EXPORTER_OTLP_METRICS_ENDPOINT", "http://localhost:4318/v1/metrics")
		t.Setenv("OTEL_EXPORTER_OTLP_LOGS_ENDPOINT", "http://localhost:4318/v1/logs")

		config, err := NewLeanAppConfig()

		require.NoError(t, err)
		assert.Equal(t, &AppConfig{
			Database: Database{URL: leanDBURL},
			Telemetry: Telemetry{
				TracesEndpoint:  "http://localhost:4318/v1/traces",
				MetricsEndpoint: "http://localhost:4318/v1/metrics",
				LogsEndpoint:    "http://localhost:4318/v1/logs",
			},
		}, config)
	})

	t.Run("reports an invalid OTEL env var", func(t *testing.T) {
		t.Setenv("DATABASE_URL", leanDBURL)
		t.Setenv("OTEL_EXPORTER_OTLP_LOGS_ENDPOINT", "not-a-url")

		_, err := NewLeanAppConfig()

		require.ErrorContains(t, err, "OTEL_EXPORTER_OTLP_LOGS_ENDPOINT: ")
	})

	t.Run("ignores normal-only env vars, including invalid values", func(t *testing.T) {
		t.Setenv("DATABASE_URL", leanDBURL)
		t.Setenv("PORT", "not-a-port")
		t.Setenv("HOST_URL", "not-a-url")
		t.Setenv("ADMIN_USER_EMAIL", "not-an-email")
		t.Setenv("GOOGLE_OAUTH_CLIENT_ID", "ignored-id")
		t.Setenv("GOOGLE_OAUTH_CLIENT_SECRET", "ignored-secret")
		t.Setenv("SMTP_HOST", "smtp.example.com")
		t.Setenv("SMTP_PORT", "not-a-port")

		config, err := NewLeanAppConfig()

		require.NoError(t, err)
		assert.Equal(t, &AppConfig{Database: Database{URL: leanDBURL}}, config)
	})
}
