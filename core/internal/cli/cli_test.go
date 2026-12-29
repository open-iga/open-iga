package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/open-iga/core/internal/contract"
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

func serveNothing() error {
	return nil
}

func openNoLeanApp(context.Context, *slog.Logger) (*contract.RuntimeApplication, func(), error) {
	return nil, nil, errors.New("unexpected openLeanApplication call")
}

func buildTestRootCommand() *cobra.Command {
	return buildRootCommand("dev", serveNothing, openNoLeanApp)
}

func runWithExitCode(rootCommand *cobra.Command, args ...string) (string, string, int) {
	var stdout, stderr bytes.Buffer
	rootCommand.SetOut(&stdout)
	rootCommand.SetErr(&stderr)
	exitCode := runRootCommand(rootCommand, args)

	return stdout.String(), stderr.String(), exitCode
}

func TestCLI(t *testing.T) {
	t.Run("a failed serve exits with 1 and prints the cause", func(t *testing.T) {
		rootCommand := buildRootCommand("dev", func() error { return errors.New("DATABASE_URL: cannot be blank") }, openNoLeanApp)

		_, stderr, exitCode := runWithExitCode(rootCommand, "serve")

		assert.Equal(t, 1, exitCode)
		assert.Equal(t, "Error: DATABASE_URL: cannot be blank\n", stderr)
	})

	t.Run("--json prints every kind of error as one JSON line on stderr", func(t *testing.T) {
		validSha := strings.Repeat("a", 64)

		for _, testCase := range []struct {
			expectedError string
			args          []string
		}{
			{expectedError: `unknown doc "missing.md"`, args: []string{"docs", "missing.md", "--json"}},
			{expectedError: "unknown flag: --bogus", args: []string{"env", "--bogus", "--json"}},
			{expectedError: `unknown command "envv"`, args: []string{"envv", "--json"}},
			{expectedError: `unknown command "bogus" for "open-iga connector"`, args: []string{"connector", "bogus", "--json"}},
			{expectedError: `at least one of the flags in the group [wasm url] is required`, args: []string{"connector", "inspect", "--json"}},
			{expectedError: `if any flags in the group [wasm url] are set none of the others can be`, args: []string{"connector", "inspect", "--wasm", "a.wasm", "--url", "https://example.com/a.wasm", "--sha", validSha, "--json"}},
			{expectedError: `if any flags in the group [url sha] are set they must all be set; missing [sha]`, args: []string{"connector", "inspect", "--url", "https://example.com/a.wasm", "--json"}},
			{expectedError: `if any flags in the group [url sha] are set they must all be set; missing [url]`, args: []string{"connector", "inspect", "--wasm", "a.wasm", "--sha", validSha, "--json"}},
			{expectedError: `--sha must be a 64-character hex sha256 from the publisher`, args: []string{"connector", "inspect", "--url", "https://example.com/a.wasm", "--sha", "not-a-sha", "--json"}},
			{expectedError: `required flag(s)`, args: []string{"connector", "test", "--json"}},
			{expectedError: `at least one of the flags in the group [wasm url] is required`, args: []string{"connector", "test", "--kind", "identity", "--resource", "person", "--action", "list", "--json"}},
			{expectedError: `if any flags in the group [wasm url] are set none of the others can be`, args: []string{"connector", "test", "--wasm", "a.wasm", "--url", "https://example.com/a.wasm", "--sha", validSha, "--kind", "identity", "--resource", "person", "--action", "list", "--json"}},
			{expectedError: `if any flags in the group [url sha] are set they must all be set; missing [sha]`, args: []string{"connector", "test", "--url", "https://example.com/a.wasm", "--kind", "identity", "--resource", "person", "--action", "list", "--json"}},
			{expectedError: `if any flags in the group [url sha] are set they must all be set; missing [url]`, args: []string{"connector", "test", "--wasm", "a.wasm", "--sha", validSha, "--kind", "identity", "--resource", "person", "--action", "list", "--json"}},
			{expectedError: `--sha must be a 64-character hex sha256 from the publisher`, args: []string{"connector", "test", "--url", "https://example.com/a.wasm", "--sha", "", "--kind", "identity", "--resource", "person", "--action", "list", "--json"}},
		} {
			stdout, stderr, exitCode := runWithExitCode(buildTestRootCommand(), testCase.args...)

			assert.Equal(t, 1, exitCode, testCase.args)
			assert.Empty(t, stdout, testCase.args)
			assert.Equal(t, 1, strings.Count(stderr, "\n"), testCase.args)
			var result errorOutput
			require.NoError(t, json.Unmarshal([]byte(stderr), &result), stderr)
			assert.Contains(t, result.Error, testCase.expectedError, testCase.args)
		}
	})

	t.Run("prints the version as JSON with --json", func(t *testing.T) {
		for _, versionArg := range []string{"version", "--version"} {
			stdout, _, exitCode := runWithExitCode(buildRootCommand("0.1.0\a", serveNothing, openNoLeanApp), versionArg, "--json")

			assert.Equal(t, 0, exitCode)
			assert.Equal(t, "{\n  \"version\": \"0.1.0\\u0007\"\n}\n", stdout)
		}
	})

	t.Run("prints the help as JSON with --json", func(t *testing.T) {
		stdout, _, exitCode := runWithExitCode(buildTestRootCommand(), "connector", "test", "--help", "--json")

		assert.Equal(t, 0, exitCode)
		var help helpOutput
		require.NoError(t, json.Unmarshal([]byte(stdout), &help))
		assert.Equal(t, "open-iga connector test", help.Command)
		assert.Contains(t, help.Flags, helpFlagOutput{Name: "--kind", Shorthand: "", Type: "string", Description: "operation kind: account-action, entitlement or identity", Default: "", Required: true})
	})

	t.Run("prints the help as JSON for the help command and for no command", func(t *testing.T) {
		for expectedCommand, args := range map[string][]string{
			"open-iga connector": {"help", "connector", "--json"},
			"open-iga":           {"--json"},
		} {
			stdout, stderr, exitCode := runWithExitCode(buildTestRootCommand(), args...)

			assert.Equal(t, 0, exitCode)
			assert.Empty(t, stderr)
			var help helpOutput
			require.NoError(t, json.Unmarshal([]byte(stdout), &help), stdout)
			assert.Equal(t, expectedCommand, help.Command)
			assert.NotEmpty(t, help.Commands)
		}
	})

	t.Run("the JSON help has the shorthand of a flag", func(t *testing.T) {
		stdout, _, _ := runWithExitCode(buildTestRootCommand(), "--json")

		var help helpOutput
		require.NoError(t, json.Unmarshal([]byte(stdout), &help))
		shorthands := map[string]string{}
		for _, flag := range help.Flags {
			shorthands[flag.Name] = flag.Shorthand
		}
		assert.Equal(t, map[string]string{"--help": "-h", "--version": "-v", "--json": ""}, shorthands)
	})

	t.Run("prints an error as JSON only when --json is on", func(t *testing.T) {
		for _, testCase := range []struct {
			args   []string
			asJSON bool
		}{
			{args: []string{"docs", "missing.md", "--json=true"}, asJSON: true},
			{args: []string{"docs", "missing.md", "--json=false", "--json"}, asJSON: true},
			{args: []string{"docs", "missing.md", "--json", "--json=false"}, asJSON: false},
			{args: []string{"docs", "--", "--json"}, asJSON: false},
			{args: []string{"serve", "--env-file", "--json"}, asJSON: false},
			{args: []string{"serve", "--env-file", "--json", "--json"}, asJSON: true},
			{args: []string{"serve", "--env-file=x", "--json"}, asJSON: true},
		} {
			rootCommand := buildRootCommand("dev", func() error { return errors.New("serve failed") }, openNoLeanApp)

			_, stderr, exitCode := runWithExitCode(rootCommand, testCase.args...)

			assert.Equal(t, 1, exitCode, testCase.args)
			assert.Equal(t, testCase.asJSON, json.Valid([]byte(stderr)), "%v: %s", testCase.args, stderr)
		}
	})

	t.Run("help lists the serve, env, connector and docs commands", func(t *testing.T) {
		stdout, _, err := executeCommand(t, buildTestRootCommand(), "help")

		require.NoError(t, err)
		assert.Regexp(t, `(?m)^\s+serve\s`, stdout)
		assert.Regexp(t, `(?m)^\s+env\s`, stdout)
		assert.Regexp(t, `(?m)^\s+connector\s`, stdout)
		assert.Regexp(t, `(?m)^\s+docs\s`, stdout)
	})

	t.Run("serve starts the server when the working directory has no .env", func(t *testing.T) {
		served := false

		_, _, err := executeCommand(t, buildRootCommand("dev", func() error { served = true; return nil }, openNoLeanApp), "serve")

		require.NoError(t, err)
		assert.True(t, served)
	})

	t.Run("serve reads the env file given with --env-file", func(t *testing.T) {
		envFile := filepath.Join(t.TempDir(), "core.env")
		require.NoError(t, os.WriteFile(envFile, []byte("OPEN_IGA_TEST_ENV_FILE=from-file\n"), 0o600))
		t.Cleanup(func() { _ = os.Unsetenv("OPEN_IGA_TEST_ENV_FILE") })
		valueSeenByServer := ""

		_, _, err := executeCommand(t, buildRootCommand("dev", func() error { valueSeenByServer = os.Getenv("OPEN_IGA_TEST_ENV_FILE"); return nil }, openNoLeanApp), "serve", "--env-file", envFile)

		require.NoError(t, err)
		assert.Equal(t, "from-file", valueSeenByServer)
	})

	t.Run("serve skips the --env-file file silently when it does not exist", func(t *testing.T) {
		missingEnvFile := filepath.Join(t.TempDir(), "missing.env")
		served := false

		_, stderr, err := executeCommand(t, buildRootCommand("dev", func() error { served = true; return nil }, openNoLeanApp), "serve", "--env-file", missingEnvFile)

		require.NoError(t, err)
		assert.Empty(t, stderr)
		assert.True(t, served)
	})

	t.Run("an unknown command fails and suggests the closest command", func(t *testing.T) {
		_, stderr, err := executeCommand(t, buildTestRootCommand(), "envv")

		require.Error(t, err)
		assert.Contains(t, stderr, `unknown command "envv"`)
		assert.Contains(t, stderr, "Did you mean this?\n\tenv")
	})

	t.Run("an unknown flag fails", func(t *testing.T) {
		_, stderr, err := executeCommand(t, buildTestRootCommand(), "--bogus")

		require.Error(t, err)
		assert.Contains(t, stderr, "unknown flag: --bogus")
	})

	t.Run("--version prints the injected version", func(t *testing.T) {
		stdout, stderr, err := executeCommand(t, buildRootCommand("0.1.0", serveNothing, openNoLeanApp), "--version")

		require.NoError(t, err)
		assert.Equal(t, "open-iga version 0.1.0\n", stdout)
		assert.Empty(t, stderr)
	})
}
