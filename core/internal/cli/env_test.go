package cli

import (
	"encoding/json"
	"testing"

	"github.com/open-iga/core/internal/common"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEnvCommand(t *testing.T) {
	t.Run("prints every env var that core reads as a table", func(t *testing.T) {
		stdout, _, err := executeCommand(t, buildEnvCommand())

		require.NoError(t, err)
		assert.Regexp(t, `^NAME\s+MODES\s+REQUIRED\s+DEFAULT\s+DESCRIPTION\n`, stdout)
		assert.Regexp(t, `(?m)^DATABASE_URL\s+normal,lean\s+true\s+-\s+PostgreSQL connection string$`, stdout)
		assert.Regexp(t, `(?m)^PORT\s+normal\s+true\s+8080\s+Port to listen on$`, stdout)
		assert.Regexp(t, `(?m)^SMTP_PORT\s+normal\s+false\s+587\s+SMTP server port \(STARTTLS\); not required: no connector operation sends an email for now$`, stdout)
	})

	t.Run("prints the env vars as a JSON array with --json", func(t *testing.T) {
		stdout, _, err := executeCommand(t, buildTestRootCommand(), "env", "--json")

		require.NoError(t, err)
		var envVars []common.EnvVar
		require.NoError(t, json.Unmarshal([]byte(stdout), &envVars))
		assert.Equal(t, common.ListEnvVars(), envVars)
	})

	t.Run("fails on an unknown flag", func(t *testing.T) {
		_, stderr, err := executeCommand(t, buildTestRootCommand(), "env", "--bogus")

		require.Error(t, err)
		assert.Contains(t, stderr, "unknown flag: --bogus")
	})
}
