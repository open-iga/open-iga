package cli

import (
	"bytes"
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
	t.Run("help lists the serve and env commands", func(t *testing.T) {
		stdout, _, err := executeCommand(t, buildRootCommand(func() {}), "help")

		require.NoError(t, err)
		assert.Regexp(t, `(?m)^\s+serve\s`, stdout)
		assert.Regexp(t, `(?m)^\s+env\s`, stdout)
	})

	t.Run("serve starts the server when the working directory has no .env", func(t *testing.T) {
		served := false

		_, _, err := executeCommand(t, buildRootCommand(func() { served = true }), "serve")

		require.NoError(t, err)
		assert.True(t, served)
	})

	t.Run("an unknown command fails and suggests the closest command", func(t *testing.T) {
		_, stderr, err := executeCommand(t, buildRootCommand(func() {}), "envv")

		require.Error(t, err)
		assert.Contains(t, stderr, `unknown command "envv"`)
		assert.Contains(t, stderr, "Did you mean this?\n\tenv")
	})

	t.Run("an unknown flag fails", func(t *testing.T) {
		_, stderr, err := executeCommand(t, buildRootCommand(func() {}), "--bogus")

		require.Error(t, err)
		assert.Contains(t, stderr, "unknown flag: --bogus")
	})
}
