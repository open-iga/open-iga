package cli

import (
	"context"
	"errors"
	"log/slog"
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
		assert.JSONEq(t, `{"id":"sys-2","name":"aws"}`, jsonStdout)
		assert.Empty(t, jsonStderr)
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

	t.Run("fails before opening the database when a flag is missing or malformed", func(t *testing.T) {
		for _, testCase := range []struct {
			expectedError string
			args          []string
		}{
			{expectedError: "required flag(s)", args: []string{"connector", "add", "--url", validURL, "--sha", validSha}},
			{expectedError: "required flag(s)", args: []string{"connector", "add", "--url", validURL, "--tenant", "123"}},
			{expectedError: "required flag(s)", args: []string{"connector", "add", "--sha", validSha, "--tenant", "123"}},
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
