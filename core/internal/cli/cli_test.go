package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func executeCommand(t *testing.T, command *cobra.Command, args ...string) (string, string, error) {
	t.Helper()

	var stdout, stderr bytes.Buffer
	command.SetArgs(args)
	command.SetOut(&stdout)
	command.SetErr(&stderr)
	err := command.Execute()

	return stdout.String(), stderr.String(), err
}

func TestCLI(t *testing.T) {
	t.Run("help lists the serve, env, connector and docs commands", func(t *testing.T) {
		stdout, _, err := executeCommand(t, buildRootCommand("dev", func() {}), "help")

		require.NoError(t, err)
		assert.Regexp(t, `(?m)^\s+serve\s`, stdout)
		assert.Regexp(t, `(?m)^\s+env\s`, stdout)
		assert.Regexp(t, `(?m)^\s+connector\s`, stdout)
		assert.Regexp(t, `(?m)^\s+docs\s`, stdout)
	})

	t.Run("serve starts the server when the working directory has no .env", func(t *testing.T) {
		served := false

		_, _, err := executeCommand(t, buildRootCommand("dev", func() { served = true }), "serve")

		require.NoError(t, err)
		assert.True(t, served)
	})

	t.Run("serve reads the env file given with --env-file", func(t *testing.T) {
		envFile := filepath.Join(t.TempDir(), "core.env")
		require.NoError(t, os.WriteFile(envFile, []byte("OPEN_IGA_TEST_ENV_FILE=from-file\n"), 0o600))
		t.Cleanup(func() { _ = os.Unsetenv("OPEN_IGA_TEST_ENV_FILE") })
		valueSeenByServer := ""

		_, _, err := executeCommand(t, buildRootCommand("dev", func() { valueSeenByServer = os.Getenv("OPEN_IGA_TEST_ENV_FILE") }), "serve", "--env-file", envFile)

		require.NoError(t, err)
		assert.Equal(t, "from-file", valueSeenByServer)
	})

	t.Run("serve skips the --env-file file silently when it does not exist", func(t *testing.T) {
		missingEnvFile := filepath.Join(t.TempDir(), "missing.env")
		served := false

		_, stderr, err := executeCommand(t, buildRootCommand("dev", func() { served = true }), "serve", "--env-file", missingEnvFile)

		require.NoError(t, err)
		assert.Empty(t, stderr)
		assert.True(t, served)
	})

	t.Run("an unknown command fails and suggests the closest command", func(t *testing.T) {
		_, stderr, err := executeCommand(t, buildRootCommand("dev", func() {}), "envv")

		require.Error(t, err)
		assert.Contains(t, stderr, `unknown command "envv"`)
		assert.Contains(t, stderr, "Did you mean this?\n\tenv")
	})

	t.Run("an unknown flag fails", func(t *testing.T) {
		_, stderr, err := executeCommand(t, buildRootCommand("dev", func() {}), "--bogus")

		require.Error(t, err)
		assert.Contains(t, stderr, "unknown flag: --bogus")
	})

	t.Run("--version prints the injected version", func(t *testing.T) {
		stdout, stderr, err := executeCommand(t, buildRootCommand("0.1.0", func() {}), "--version")

		require.NoError(t, err)
		assert.Equal(t, "open-iga version 0.1.0\n", stdout)
		assert.Empty(t, stderr)
	})
}
