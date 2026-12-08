package cli

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/open-iga/core/internal/common"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func executeCLI(t *testing.T, args ...string) (string, string, error) {
	t.Helper()

	var stdout, stderr bytes.Buffer
	rootCommand := buildRootCommand(func() {})
	rootCommand.SetArgs(args)
	rootCommand.SetOut(&stdout)
	rootCommand.SetErr(&stderr)
	err := rootCommand.Execute()

	return stdout.String(), stderr.String(), err
}

func TestCLI(t *testing.T) {
	t.Run("help lists the serve and env commands", func(t *testing.T) {
		stdout, _, err := executeCLI(t, "help")

		require.NoError(t, err)
		assert.Contains(t, stdout, "serve")
		assert.Contains(t, stdout, "env")
	})

	t.Run("env prints every env var that core reads as a table", func(t *testing.T) {
		stdout, _, err := executeCLI(t, "env")

		require.NoError(t, err)
		assert.Regexp(t, `^NAME\s+REQUIRED\s+DEFAULT\s+DESCRIPTION\n`, stdout)
		assert.Regexp(t, `(?m)^DATABASE_URL\s+true\s+-\s+PostgreSQL connection string$`, stdout)
		assert.Regexp(t, `(?m)^PORT\s+true\s+8080\s+Port to listen on$`, stdout)
	})

	t.Run("env --json prints the env vars as a JSON array", func(t *testing.T) {
		stdout, _, err := executeCLI(t, "env", "--json")

		require.NoError(t, err)
		var envVars []common.EnvVar
		require.NoError(t, json.Unmarshal([]byte(stdout), &envVars))
		assert.Equal(t, common.ListEnvVars(), envVars)
	})

	t.Run("an unknown command fails and suggests the closest command", func(t *testing.T) {
		_, stderr, err := executeCLI(t, "envv")

		require.Error(t, err)
		assert.Contains(t, stderr, `unknown command "envv"`)
		assert.Contains(t, stderr, "Did you mean this?\n\tenv")
	})

	t.Run("an unknown flag fails", func(t *testing.T) {
		_, stderr, err := executeCLI(t, "env", "--bogus")

		require.Error(t, err)
		assert.Contains(t, stderr, "unknown flag: --bogus")
	})
}
