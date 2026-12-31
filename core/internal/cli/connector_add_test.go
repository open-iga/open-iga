package cli

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/open-iga/core/internal/contract"
	"github.com/open-iga/core/internal/domain"
	"github.com/open-iga/core/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestConnectorAddCommand(t *testing.T) {
	validURL := "https://example.com/aws.wasm"
	validSha := strings.Repeat("a", 64)

	t.Run("validates, onboards tenants with and without a name, and prints the id", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		t.Cleanup(ctrl.Finish)

		connectorService := testutil.NewMockConnectorService(ctrl)
		managedSystemService := testutil.NewMockManagedSystemService(ctrl)

		connectorService.EXPECT().ValidateByUrl(gomock.Any(), validURL, validSha).Return("onboard-1")
		gomock.InOrder(
			connectorService.EXPECT().GetOnboardedConnectorDetails(gomock.Any(), "onboard-1").
				Return(&domain.ConnectorValidationResult{Status: domain.ConnectorValidationPending}, true),
			connectorService.EXPECT().GetOnboardedConnectorDetails(gomock.Any(), "onboard-1").
				Return(&domain.ConnectorValidationResult{
					Status:        domain.ConnectorValidationSuccess,
					ConnectorSpec: &domain.ConnectorSpec{Name: "aws"},
				}, true),
		)

		expectedTenants := []domain.NewTenant{
			{ExternalId: "123456789012", Name: "Production"},
			{ExternalId: "987654321098", Name: "987654321098"},
			{ExternalId: "acct,1", Name: "a=b"},
		}
		managedSystemService.EXPECT().Onboard(gomock.Any(), "onboard-1", expectedTenants).
			Return(&domain.ManagedSystem{Id: "sys-1", Name: "aws"}, nil)

		closed := false
		openApp := func(context.Context, *slog.Logger) (*contract.RuntimeApplication, func(), error) {
			return &contract.RuntimeApplication{
				ConnectorService:     connectorService,
				ManagedSystemService: managedSystemService,
			}, func() { closed = true }, nil
		}

		stdout, stderr, err := executeCommand(t, buildRootCommand("dev", serveNothing, openApp),
			"connector", "add",
			"--url", validURL,
			"--sha", validSha,
			"--tenant", "123456789012=Production",
			"--tenant", "987654321098",
			"--tenant", "acct,1=a=b",
		)

		require.NoError(t, err, stderr)
		assert.Equal(t, "added aws sys-1\n", stdout)
		assert.Empty(t, stderr)
		assert.True(t, closed)

		connectorService.EXPECT().ValidateByUrl(gomock.Any(), validURL, validSha).Return("onboard-2")
		connectorService.EXPECT().GetOnboardedConnectorDetails(gomock.Any(), "onboard-2").
			Return(&domain.ConnectorValidationResult{
				Status:        domain.ConnectorValidationSuccess,
				ConnectorSpec: &domain.ConnectorSpec{Name: "aws"},
			}, true)
		managedSystemService.EXPECT().Onboard(gomock.Any(), "onboard-2", []domain.NewTenant{{ExternalId: "123", Name: "123"}}).
			Return(&domain.ManagedSystem{Id: "sys-2", Name: "aws"}, nil)

		jsonStdout, jsonStderr, err := executeCommand(t, buildRootCommand("dev", serveNothing, openApp),
			"connector", "add", "--url", validURL, "--sha", validSha, "--tenant", "123", "--json")

		require.NoError(t, err, jsonStderr)
		assert.JSONEq(t, `{"id":"sys-2","name":"aws","tenants":[{"externalId":"123","config":{}}]}`, jsonStdout)
		assert.Empty(t, jsonStderr)
	})

	t.Run("lists per-tenant resolved config var names for scoped and shared fallback values", func(t *testing.T) {
		unsetEnvForTest(t, "AWS_REGION__123456789012")
		unsetEnvForTest(t, "AWS_REGION__987654321098")
		t.Setenv("AWS_REGION", "us-east-1")
		t.Setenv("AWS_ACCESS_KEY_ID__123456789012", "key-prod")
		t.Setenv("AWS_ACCESS_KEY_ID__987654321098", "key-staging")

		ctrl := gomock.NewController(t)
		t.Cleanup(ctrl.Finish)

		connectorService := testutil.NewMockConnectorService(ctrl)
		managedSystemService := testutil.NewMockManagedSystemService(ctrl)

		required := true
		spec := &domain.ConnectorSpec{
			Name: "aws",
			Config: []domain.Config{
				{Name: "AWS_REGION", Required: &required},
				{Name: "AWS_ACCESS_KEY_ID", Required: &required},
			},
		}
		tenants := []domain.NewTenant{
			{ExternalId: "123456789012", Name: "Production"},
			{ExternalId: "987654321098", Name: "987654321098"},
		}

		connectorService.EXPECT().ValidateByUrl(gomock.Any(), validURL, validSha).Return("onboard-scoped")
		connectorService.EXPECT().GetOnboardedConnectorDetails(gomock.Any(), "onboard-scoped").
			Return(&domain.ConnectorValidationResult{
				Status:        domain.ConnectorValidationSuccess,
				ConnectorSpec: spec,
			}, true)
		managedSystemService.EXPECT().Onboard(gomock.Any(), "onboard-scoped", tenants).
			Return(&domain.ManagedSystem{Id: "sys-scoped", Name: "aws"}, nil)

		openApp := func(context.Context, *slog.Logger) (*contract.RuntimeApplication, func(), error) {
			return &contract.RuntimeApplication{
				ConnectorService:     connectorService,
				ManagedSystemService: managedSystemService,
			}, func() {}, nil
		}

		jsonStdout, jsonStderr, err := executeCommand(t, buildRootCommand("dev", serveNothing, openApp),
			"connector", "add",
			"--url", validURL,
			"--sha", validSha,
			"--tenant", "123456789012=Production",
			"--tenant", "987654321098",
			"--json",
		)

		require.NoError(t, err, jsonStderr)
		assert.JSONEq(t, `{
			"id": "sys-scoped",
			"name": "aws",
			"tenants": [
				{
					"externalId": "123456789012",
					"config": {
						"AWS_REGION": "AWS_REGION",
						"AWS_ACCESS_KEY_ID": "AWS_ACCESS_KEY_ID__123456789012"
					}
				},
				{
					"externalId": "987654321098",
					"config": {
						"AWS_REGION": "AWS_REGION",
						"AWS_ACCESS_KEY_ID": "AWS_ACCESS_KEY_ID__987654321098"
					}
				}
			]
		}`, jsonStdout)
		assert.NotContains(t, jsonStdout, "us-east-1")
		assert.NotContains(t, jsonStdout, "key-prod")
		assert.Empty(t, jsonStderr)
	})

	t.Run("appends an --env-file hint when onboarding fails with missing required config", func(t *testing.T) {
		t.Setenv("AWS_REGION", "")
		t.Setenv("AWS_REGION__123456789012", "")

		ctrl := gomock.NewController(t)
		t.Cleanup(ctrl.Finish)

		connectorService := testutil.NewMockConnectorService(ctrl)
		managedSystemService := testutil.NewMockManagedSystemService(ctrl)

		required := true
		spec := &domain.ConnectorSpec{
			Name:   "aws",
			Config: []domain.Config{{Name: "AWS_REGION", Required: &required}},
		}
		tenants := []domain.NewTenant{{ExternalId: "123456789012", Name: "123456789012"}}

		connectorService.EXPECT().ValidateByUrl(gomock.Any(), validURL, validSha).Return("onboard-missing")
		connectorService.EXPECT().GetOnboardedConnectorDetails(gomock.Any(), "onboard-missing").
			Return(&domain.ConnectorValidationResult{
				Status:        domain.ConnectorValidationSuccess,
				ConnectorSpec: spec,
			}, true)
		managedSystemService.EXPECT().Onboard(gomock.Any(), "onboard-missing", tenants).
			Return(nil, spec.CheckRequiredConfig([]string{"123456789012"}))

		openApp := func(context.Context, *slog.Logger) (*contract.RuntimeApplication, func(), error) {
			return &contract.RuntimeApplication{
				ConnectorService:     connectorService,
				ManagedSystemService: managedSystemService,
			}, func() {}, nil
		}

		stdout, stderr, err := executeCommand(t, buildRootCommand("dev", serveNothing, openApp),
			"connector", "add", "--url", validURL, "--sha", validSha, "--tenant", "123456789012")

		require.Error(t, err)
		assert.Empty(t, stdout)
		assert.Contains(t, stderr, `tenant "123456789012"`)
		assert.Contains(t, stderr, "AWS_REGION__123456789012")
		assert.Contains(t, stderr, "--env-file")
	})

	t.Run("returns the validation error and does not call Onboard", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		t.Cleanup(ctrl.Finish)

		connectorService := testutil.NewMockConnectorService(ctrl)
		managedSystemService := testutil.NewMockManagedSystemService(ctrl)

		connectorService.EXPECT().ValidateByUrl(gomock.Any(), validURL, validSha).Return("onboard-1")
		connectorService.EXPECT().GetOnboardedConnectorDetails(gomock.Any(), "onboard-1").
			Return(&domain.ConnectorValidationResult{
				Status: domain.ConnectorValidationFailed,
				Error:  errors.New("connector hash mismatch"),
			}, true)

		openApp := func(context.Context, *slog.Logger) (*contract.RuntimeApplication, func(), error) {
			return &contract.RuntimeApplication{
				ConnectorService:     connectorService,
				ManagedSystemService: managedSystemService,
			}, func() {}, nil
		}

		stdout, stderr, err := executeCommand(t, buildRootCommand("dev", serveNothing, openApp),
			"connector", "add", "--url", validURL, "--sha", validSha, "--tenant", "123456789012")

		require.Error(t, err)
		assert.Empty(t, stdout)
		assert.Contains(t, stderr, "connector hash mismatch")
	})

	t.Run("adds a local connector with an absolute path also from a relative --wasm", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		t.Cleanup(ctrl.Finish)

		relativePath := filepath.Join("testdata", "connector", ".open-iga", "Test.wasm")
		absPath, err := filepath.Abs(relativePath)
		require.NoError(t, err)

		wasmData, err := os.ReadFile(relativePath)
		require.NoError(t, err, "run `task generate:test-connector` first")

		connectorService := testutil.NewMockConnectorService(ctrl)
		managedSystemService := testutil.NewMockManagedSystemService(ctrl)

		connectorService.EXPECT().ValidateLocal(gomock.Any(), absPath, wasmData).Return("local-1")
		connectorService.EXPECT().GetOnboardedConnectorDetails(gomock.Any(), "local-1").
			Return(&domain.ConnectorValidationResult{
				Status:        domain.ConnectorValidationSuccess,
				ConnectorSpec: &domain.ConnectorSpec{Name: "test"},
			}, true)
		managedSystemService.EXPECT().Onboard(gomock.Any(), "local-1", []domain.NewTenant{{ExternalId: "acme", Name: "acme"}}).
			Return(&domain.ManagedSystem{Id: "sys-local-1", Name: "test"}, nil)

		openApp := func(context.Context, *slog.Logger) (*contract.RuntimeApplication, func(), error) {
			return &contract.RuntimeApplication{
				ConnectorService:     connectorService,
				ManagedSystemService: managedSystemService,
			}, func() {}, nil
		}

		stdout, stderr, err := executeCommand(t, buildRootCommand("dev", serveNothing, openApp),
			"connector", "add", "--wasm", relativePath, "--tenant", "acme")

		require.NoError(t, err, stderr)
		assert.Equal(t, "added test sys-local-1\n", stdout)
		assert.Empty(t, stderr)
	})

	t.Run("reads and saves the file that the user gave when the path goes through a symlink", func(t *testing.T) {
		tempDir, err := filepath.EvalSymlinks(t.TempDir())
		require.NoError(t, err)

		workDir := filepath.Join(tempDir, "work")
		otherDir := filepath.Join(tempDir, "other")
		require.NoError(t, os.MkdirAll(workDir, 0o750))
		require.NoError(t, os.MkdirAll(filepath.Join(otherDir, "dist"), 0o750))
		require.NoError(t, os.Symlink(filepath.Join(otherDir, "dist"), filepath.Join(workDir, "link")))
		require.NoError(t, os.WriteFile(filepath.Join(workDir, "aws.wasm"), []byte("wrong"), 0o600))
		require.NoError(t, os.WriteFile(filepath.Join(otherDir, "aws.wasm"), []byte("right"), 0o600))

		source, err := prepareConnectorSource(connectorSourceFlags{wasmPath: workDir + "/link/../aws.wasm"}, false)

		require.NoError(t, err)
		assert.Equal(t, filepath.Join(otherDir, "aws.wasm"), source.absPath)
		assert.Equal(t, "right", string(source.wasmData))
	})

	t.Run("returns the local validation error and does not call Onboard", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		t.Cleanup(ctrl.Finish)

		tempDir, err := filepath.EvalSymlinks(t.TempDir())
		require.NoError(t, err)

		wasmPath := filepath.Join(tempDir, "bad.wasm")
		wasmData := []byte("bad-wasm")
		require.NoError(t, os.WriteFile(wasmPath, wasmData, 0o600))

		connectorService := testutil.NewMockConnectorService(ctrl)
		managedSystemService := testutil.NewMockManagedSystemService(ctrl)

		connectorService.EXPECT().ValidateLocal(gomock.Any(), wasmPath, wasmData).Return("local-2")
		connectorService.EXPECT().GetOnboardedConnectorDetails(gomock.Any(), "local-2").
			Return(&domain.ConnectorValidationResult{
				Status: domain.ConnectorValidationFailed,
				Error:  errors.New("custom section is invalid"),
			}, true)

		openApp := func(context.Context, *slog.Logger) (*contract.RuntimeApplication, func(), error) {
			return &contract.RuntimeApplication{
				ConnectorService:     connectorService,
				ManagedSystemService: managedSystemService,
			}, func() {}, nil
		}

		stdout, stderr, err := executeCommand(t, buildRootCommand("dev", serveNothing, openApp),
			"connector", "add", "--wasm", wasmPath, "--tenant", "acme")

		require.Error(t, err)
		assert.Empty(t, stdout)
		assert.Contains(t, stderr, "custom section is invalid")
	})

	t.Run("fails before opening the database when a flag is missing or malformed", func(t *testing.T) {
		missingFile := filepath.Join(t.TempDir(), "missing.wasm")
		oversizedFile := filepath.Join(t.TempDir(), "oversized.wasm")
		require.NoError(t, os.WriteFile(oversizedFile, nil, 0o600))
		require.NoError(t, os.Truncate(oversizedFile, 33*1024*1024))
		for _, testCase := range []struct {
			expectedError string
			args          []string
		}{
			{expectedError: "required flag(s)", args: []string{"connector", "add", "--url", validURL, "--sha", validSha}},
			{expectedError: "at least one of the flags in the group [wasm url] is required", args: []string{"connector", "add", "--tenant", "123"}},
			{expectedError: "if any flags in the group [wasm url] are set none of the others can be", args: []string{"connector", "add", "--wasm", missingFile, "--url", validURL, "--sha", validSha, "--tenant", "123"}},
			{expectedError: "missing [sha]", args: []string{"connector", "add", "--url", validURL, "--tenant", "123"}},
			{expectedError: "missing [url]", args: []string{"connector", "add", "--sha", validSha, "--tenant", "123"}},
			{expectedError: "missing [url]", args: []string{"connector", "add", "--wasm", missingFile, "--sha", validSha, "--tenant", "123"}},
			{expectedError: "read the --wasm file", args: []string{"connector", "add", "--wasm", missingFile, "--tenant", "123"}},
			{expectedError: "connector exceeds max size", args: []string{"connector", "add", "--wasm", oversizedFile, "--tenant", "123"}},
			{expectedError: "--sha must be a 64-character hex sha256", args: []string{"connector", "add", "--url", validURL, "--sha", "not-a-sha", "--tenant", "123"}},
			{expectedError: "invalid --tenant", args: []string{"connector", "add", "--url", validURL, "--sha", validSha, "--tenant", "=name"}},
			{expectedError: "invalid --tenant", args: []string{"connector", "add", "--url", validURL, "--sha", validSha, "--tenant", "123", "--tenant", "123"}},
		} {
			opened := false
			openApp := func(context.Context, *slog.Logger) (*contract.RuntimeApplication, func(), error) {
				opened = true

				return nil, nil, nil
			}

			_, stderr, err := executeCommand(t, buildRootCommand("dev", serveNothing, openApp), testCase.args...)

			require.Error(t, err, testCase.args)
			assert.Contains(t, stderr, testCase.expectedError, testCase.args)
			assert.False(t, opened, testCase.args)
		}
	})
}

func unsetEnvForTest(t *testing.T, key string) {
	t.Helper()
	original, existed := os.LookupEnv(key)
	require.NoError(t, os.Unsetenv(key))
	t.Cleanup(func() {
		if existed {
			_ = os.Setenv(key, original)
		} else {
			_ = os.Unsetenv(key)
		}
	})
}
