package cli

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/open-iga/core/internal/contract"
	"github.com/open-iga/core/internal/domain"
	"github.com/open-iga/core/internal/remote/connector_runtime/wasm"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// testFetchRuntime delegates validation and execution to the real wasm runtime while fetching from the test server
// and running the real wasm.VerifyConnectorHash check.
type testFetchRuntime struct {
	contract.ConnectorRuntime
	httpClient *http.Client
}

func (r *testFetchRuntime) FetchVerifiedConnector(ctx context.Context, rawURL string, hash string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}

	resp, err := r.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	if err := wasm.VerifyConnectorHash(data, hash); err != nil {
		return nil, err
	}

	return data, nil
}

// buildTestConnector copies the test connector that the connector SDK built to a new path: the runtime caches a
// compiled connector with its config by path.
func buildTestConnector(t *testing.T) string {
	t.Helper()
	wasmData, err := os.ReadFile("testdata/connector/.open-iga/Test.wasm")
	require.NoError(t, err, "run `task generate:test-connector` first")

	path := filepath.Join(t.TempDir(), "connector.wasm")
	require.NoError(t, os.WriteFile(path, wasmData, 0o600))

	return path
}

func runConnectorTestCommand(t *testing.T, stdin string, args ...string) (string, string, error) {
	t.Helper()
	command := buildTestRootCommand()
	command.SetIn(strings.NewReader(stdin))

	return executeCommand(t, command, append([]string{"connector", "test"}, args...)...)
}

func buildPersonListArgs(wasmPath string, extraArgs ...string) []string {
	return append([]string{"--wasm", wasmPath, "--kind", "identity", "--resource", "person", "--action", "list"}, extraArgs...)
}

func isolateValidationCache(t *testing.T) {
	t.Helper()
	cacheRoot := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", cacheRoot)
	t.Setenv("HOME", cacheRoot)
}

func TestConnectorTestCommand(t *testing.T) {
	t.Run("runs the operation and prints its output and the emails that it sent", func(t *testing.T) {
		isolateValidationCache(t)
		t.Setenv("TEST_EMAIL_DOMAIN", "example.com")

		stdout, stderr, err := runConnectorTestCommand(t, "", buildPersonListArgs(buildTestConnector(t),
			"--input", `{"tenant":{"id":"acme"},"cursor":"page-2"}`, "--email-recipient", "ada@example.com")...)

		require.NoError(t, err, stderr)
		assert.Contains(t, stdout, `"email": "ada@example.com"`)
		assert.Contains(t, stdout, `"nextCursor": "page-2"`)
		assert.Contains(t, stdout, `"to": "ada@example.com"`)
		assert.Contains(t, stdout, `Password: S3cret!pw`)
	})

	t.Run("uses tenant-scoped env vars when --input contains tenant.id", func(t *testing.T) {
		isolateValidationCache(t)
		t.Setenv("TEST_EMAIL_DOMAIN", "")
		t.Setenv("TEST_EMAIL_DOMAIN__ACME", "acme.example.com")

		stdout, stderr, err := runConnectorTestCommand(t, "", buildPersonListArgs(buildTestConnector(t),
			"--input", `{"tenant":{"id":"acme"}}`)...)

		require.NoError(t, err, stderr)
		assert.Contains(t, stdout, `"email": "ada@acme.example.com"`)
	})

	t.Run("skips wasm validation and reuses compiled wasm on repeat runs of an unchanged module", func(t *testing.T) {
		isolateValidationCache(t)
		t.Setenv("TEST_EMAIL_DOMAIN", "example.com")

		_, firstStderr, err := runConnectorTestCommand(t, "", buildPersonListArgs(buildTestConnector(t),
			"--input", `{"tenant":{"id":"acme"}}`, "--verbose")...)
		require.NoError(t, err, firstStderr)
		assert.Contains(t, firstStderr, "reading custom section")

		stdout, secondStderr, err := runConnectorTestCommand(t, "", buildPersonListArgs(buildTestConnector(t),
			"--input", `{"tenant":{"id":"acme"}}`, "--verbose")...)
		require.NoError(t, err, secondStderr)
		assert.Contains(t, stdout, `"email": "ada@example.com"`)
		assert.NotContains(t, secondStderr, "reading custom section")
	})

	t.Run("revalidates when a cached manifest is broken", func(t *testing.T) {
		isolateValidationCache(t)
		t.Setenv("TEST_EMAIL_DOMAIN", "example.com")

		wasmPath := buildTestConnector(t)
		wasmData, err := os.ReadFile(wasmPath)
		require.NoError(t, err)

		sum := sha256.Sum256(wasmData)
		hash := hex.EncodeToString(sum[:])
		cacheDir, err := getValidationCacheDir()
		require.NoError(t, err)
		require.NoError(t, os.MkdirAll(cacheDir, 0o700))
		require.NoError(t, os.WriteFile(filepath.Join(cacheDir, hash+".json"), []byte("not-json"), 0o600))

		stdout, stderr, err := runConnectorTestCommand(t, "", buildPersonListArgs(wasmPath,
			"--input", `{"tenant":{"id":"acme"}}`, "--verbose")...)
		require.NoError(t, err, stderr)
		assert.Contains(t, stdout, `"email": "ada@example.com"`)
		assert.Contains(t, stderr, "reading custom section")
	})

	t.Run("reuses compiled disk cache when read-only and falls back when entries are missing", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("root ignores read-only directory permissions")
		}

		isolateValidationCache(t)
		t.Setenv("TEST_EMAIL_DOMAIN", "example.com")

		wasmPath := buildTestConnector(t)
		_, firstStderr, err := runConnectorTestCommand(t, "", buildPersonListArgs(wasmPath,
			"--input", `{"tenant":{"id":"acme"}}`)...)
		require.NoError(t, err, firstStderr)

		cacheDir, err := getCacheSubDir(compilationCacheSubDir)
		require.NoError(t, err)
		entries, err := os.ReadDir(cacheDir)
		require.NoError(t, err)
		require.NotEmpty(t, entries)

		versionDir := filepath.Join(cacheDir, entries[0].Name())
		t.Cleanup(func() { _ = os.Chmod(versionDir, 0o700) })

		// Populated read-only cache proves the second run reads the disk cache instead of writing or falling back.
		require.NoError(t, os.Chmod(versionDir, 0o500))
		reuseStdout, reuseStderr, err := runConnectorTestCommand(t, "", buildPersonListArgs(wasmPath,
			"--input", `{"tenant":{"id":"acme"}}`)...)
		require.NoError(t, err, reuseStderr)
		assert.Contains(t, reuseStdout, `"email": "ada@example.com"`)
		assert.NotContains(t, reuseStderr, "retrying without disk cache")

		// Empty read-only cache forces a write failure and verifies fallback to uncached compilation.
		require.NoError(t, os.Chmod(versionDir, 0o700))
		cachedFiles, err := os.ReadDir(versionDir)
		require.NoError(t, err)
		for _, cachedFile := range cachedFiles {
			require.NoError(t, os.RemoveAll(filepath.Join(versionDir, cachedFile.Name())))
		}

		require.NoError(t, os.Chmod(versionDir, 0o500))
		stdout, stderr, err := runConnectorTestCommand(t, "", buildPersonListArgs(wasmPath,
			"--input", `{"tenant":{"id":"acme"}}`)...)
		require.NoError(t, err, stderr)
		assert.Contains(t, stdout, `"email": "ada@example.com"`)
		assert.Contains(t, stderr, "retrying without disk cache")
	})

	t.Run("reads the input from stdin and the config from --env-file", func(t *testing.T) {
		isolateValidationCache(t)
		envFile := filepath.Join(t.TempDir(), "connector.env")
		require.NoError(t, os.WriteFile(envFile, []byte("TEST_EMAIL_DOMAIN=from-file.example.com\n"), 0o600))
		t.Cleanup(func() { _ = os.Unsetenv("TEST_EMAIL_DOMAIN") })

		stdout, stderr, err := runConnectorTestCommand(t, `{"tenant":{"id":"acme"},"cursor":"from-stdin"}`,
			buildPersonListArgs(buildTestConnector(t), "--input", "-", "--env-file", envFile)...)

		require.NoError(t, err, stderr)
		assert.Contains(t, stdout, `"email": "ada@from-file.example.com"`)
		assert.Contains(t, stdout, `"nextCursor": "from-stdin"`)
	})

	t.Run("fails with the names of the required config that is not set", func(t *testing.T) {
		isolateValidationCache(t)
		t.Setenv("TEST_EMAIL_DOMAIN", "")

		_, stderr, err := runConnectorTestCommand(t, "", buildPersonListArgs(buildTestConnector(t))...)

		require.Error(t, err)
		assert.Contains(t, stderr, "required config TEST_EMAIL_DOMAIN is not set")
	})

	t.Run("fails with the declared operations when the operation is not declared", func(t *testing.T) {
		isolateValidationCache(t)
		t.Setenv("TEST_EMAIL_DOMAIN", "example.com")

		_, stderr, err := runConnectorTestCommand(t, "", "--wasm", buildTestConnector(t), "--kind", "account-action", "--resource", "person", "--action", "list")

		require.Error(t, err)
		assert.Contains(t, stderr, "the connector declares no operation account-action.person.list: use one of these as <kind>.<resource>.<action>: identity.person.list")
	})

	t.Run("fails when the file is not a connector", func(t *testing.T) {
		isolateValidationCache(t)
		wasmPath := filepath.Join(t.TempDir(), "plain.wasm")
		require.NoError(t, os.WriteFile(wasmPath, []byte("not wasm"), 0o600))

		_, stderr, err := runConnectorTestCommand(t, "", buildPersonListArgs(wasmPath)...)

		require.Error(t, err)
		assert.Contains(t, stderr, "is not a valid connector, build it with the connector SDK")
	})

	t.Run("fails with the connector message when the input does not match the operation", func(t *testing.T) {
		isolateValidationCache(t)
		t.Setenv("TEST_EMAIL_DOMAIN", "example.com")

		_, stderr, err := runConnectorTestCommand(t, "", buildPersonListArgs(buildTestConnector(t), "--input", `{"cursor":"page-2"}`)...)

		require.Error(t, err)
		assert.Contains(t, stderr, "the operation failed: connector dispatch failed")
		assert.Contains(t, stderr, "tenant")
	})

	t.Run("fails when the input is not JSON", func(t *testing.T) {
		isolateValidationCache(t)
		_, stderr, err := runConnectorTestCommand(t, "", buildPersonListArgs(buildTestConnector(t), "--input", "{tenant")...)

		require.Error(t, err)
		assert.Contains(t, stderr, "--input is not valid JSON")
	})

	t.Run("runs the operation for --url and --sha with the same output as --wasm", func(t *testing.T) {
		isolateValidationCache(t)
		t.Setenv("TEST_EMAIL_DOMAIN", "example.com")

		wasmPath := buildTestConnector(t)
		wasmData, err := os.ReadFile(wasmPath)
		require.NoError(t, err)

		sum := sha256.Sum256(wasmData)
		expectedSha := hex.EncodeToString(sum[:])

		wasmStdout, wasmStderr, err := runConnectorTestCommand(t, "", buildPersonListArgs(wasmPath,
			"--input", `{"tenant":{"id":"acme"},"cursor":"page-2"}`, "--email-recipient", "ada@example.com")...)
		require.NoError(t, err, wasmStderr)

		isolateValidationCache(t)
		var requestedPath string
		srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requestedPath = r.URL.Path
			_, _ = w.Write(wasmData)
		}))
		t.Cleanup(srv.Close)

		testCommand := buildConnectorTestCommandWithRuntime(func(logger *slog.Logger, emailSender contract.EmailSender) contract.ConnectorRuntime {
			return &testFetchRuntime{
				ConnectorRuntime: wasm.NewConnectorRuntimeWithCacheDir(logger, emailSender, getCompilationCacheDir(logger), domain.NewUnrestrictedConnectorSpec),
				httpClient:       srv.Client(),
			}
		})
		testCommand.SilenceUsage = true

		urlStdout, urlStderr, err := executeCommand(t, testCommand,
			"--url", srv.URL+"/test.wasm", "--sha", expectedSha,
			"--kind", "identity", "--resource", "person", "--action", "list",
			"--input", `{"tenant":{"id":"acme"},"cursor":"page-2"}`, "--email-recipient", "ada@example.com")

		require.NoError(t, err, urlStderr)
		assert.Equal(t, "/test.wasm", requestedPath)
		assert.Equal(t, wasmStdout, urlStdout)
	})

	t.Run("fails for --url when --sha does not match and does not print the calculated sha256", func(t *testing.T) {
		isolateValidationCache(t)
		t.Setenv("TEST_EMAIL_DOMAIN", "example.com")

		wasmPath := buildTestConnector(t)
		wasmData, err := os.ReadFile(wasmPath)
		require.NoError(t, err)

		sum := sha256.Sum256(wasmData)
		actualSha := hex.EncodeToString(sum[:])
		wrongSha := strings.Repeat("0", 64)

		srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write(wasmData)
		}))
		t.Cleanup(srv.Close)

		testCommand := buildConnectorTestCommandWithRuntime(func(logger *slog.Logger, emailSender contract.EmailSender) contract.ConnectorRuntime {
			return &testFetchRuntime{
				ConnectorRuntime: wasm.NewConnectorRuntimeWithCacheDir(logger, emailSender, getCompilationCacheDir(logger), domain.NewUnrestrictedConnectorSpec),
				httpClient:       srv.Client(),
			}
		})
		testCommand.SilenceUsage = true

		stdout, stderr, err := executeCommand(t, testCommand,
			"--url", srv.URL+"/test.wasm", "--sha", wrongSha,
			"--kind", "identity", "--resource", "person", "--action", "list",
			"--input", `{"tenant":{"id":"acme"}}`, "--verbose")

		require.Error(t, err)
		assert.Empty(t, stdout)
		assert.Contains(t, stderr, "hash mismatch")
		assert.Contains(t, stderr, "publisher")
		assert.NotContains(t, stderr, actualSha)
		assert.NotContains(t, stderr, "reading custom section")
	})
}

func TestConnectorInspectCommand(t *testing.T) {
	t.Run("prints the operations and config of the connector without its config set", func(t *testing.T) {
		isolateValidationCache(t)
		t.Setenv("TEST_EMAIL_DOMAIN", "")

		stdout, stderr, err := executeCommand(t, buildTestRootCommand(), "connector", "inspect", "--wasm", buildTestConnector(t))

		require.NoError(t, err, stderr)
		var result map[string]any
		require.NoError(t, json.Unmarshal([]byte(stdout), &result))
		assert.NotEmpty(t, result["sha256"])
		delete(result, "sha256")
		assert.Equal(t, map[string]any{
			"name":           "Test",
			"type":           "source",
			"description":    "Connector for the open-iga CLI tests",
			"allowedDomains": []any{"api.example.com"},
			"config":         []any{map[string]any{"name": "TEST_EMAIL_DOMAIN", "description": "Email domain of the listed people", "required": true}},
			"operations": []any{map[string]any{
				"kind": "identity", "resource": "person", "action": "list", "description": "List people", "config": []any{},
				"endpoints": []any{map[string]any{"method": "GET", "url": "https://api.example.com/people", "description": "List people"}},
			}},
		}, result)
	})

	t.Run("prints the same JSON for --url and --sha as for --wasm", func(t *testing.T) {
		isolateValidationCache(t)
		wasmPath := buildTestConnector(t)
		wasmData, err := os.ReadFile(wasmPath)
		require.NoError(t, err)

		sum := sha256.Sum256(wasmData)
		expectedSha := hex.EncodeToString(sum[:])

		wasmStdout, wasmStderr, err := executeCommand(t, buildTestRootCommand(), "connector", "inspect", "--wasm", wasmPath)
		require.NoError(t, err, wasmStderr)

		isolateValidationCache(t)
		var requestedPath string
		srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requestedPath = r.URL.Path
			_, _ = w.Write(wasmData)
		}))
		t.Cleanup(srv.Close)

		inspectCommand := buildConnectorInspectCommandWithRuntime(func(logger *slog.Logger) contract.ConnectorRuntime {
			return &testFetchRuntime{
				ConnectorRuntime: wasm.NewConnectorRuntime(logger, &emailRecorder{sentEmails: []sentEmail{}}),
				httpClient:       srv.Client(),
			}
		})
		inspectCommand.SilenceUsage = true

		urlStdout, urlStderr, err := executeCommand(t, inspectCommand, "--url", srv.URL+"/test.wasm", "--sha", expectedSha)

		require.NoError(t, err, urlStderr)
		assert.Equal(t, "/test.wasm", requestedPath)
		assert.Equal(t, wasmStdout, urlStdout)
	})

	t.Run("fails for --url when --sha does not match and does not print the calculated sha256", func(t *testing.T) {
		isolateValidationCache(t)
		wasmPath := buildTestConnector(t)
		wasmData, err := os.ReadFile(wasmPath)
		require.NoError(t, err)

		sum := sha256.Sum256(wasmData)
		actualSha := hex.EncodeToString(sum[:])
		wrongSha := strings.Repeat("0", 64)

		srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write(wasmData)
		}))
		t.Cleanup(srv.Close)

		inspectCommand := buildConnectorInspectCommandWithRuntime(func(logger *slog.Logger) contract.ConnectorRuntime {
			return &testFetchRuntime{
				ConnectorRuntime: wasm.NewConnectorRuntime(logger, &emailRecorder{sentEmails: []sentEmail{}}),
				httpClient:       srv.Client(),
			}
		})
		inspectCommand.SilenceUsage = true

		stdout, stderr, err := executeCommand(t, inspectCommand, "--url", srv.URL+"/test.wasm", "--sha", wrongSha, "--verbose")

		require.Error(t, err)
		assert.Empty(t, stdout)
		assert.Contains(t, stderr, "hash mismatch")
		assert.Contains(t, stderr, "publisher")
		assert.NotContains(t, stderr, actualSha)
		assert.NotContains(t, stderr, "reading custom section")
	})
}
