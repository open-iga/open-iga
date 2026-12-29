package cli

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"testing"

	"github.com/open-iga/core/internal/contract"
	"github.com/open-iga/core/internal/domain"
	"github.com/open-iga/core/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestDriftRunCommand(t *testing.T) {
	findingsOutput := json.RawMessage(`{"detectedAt":"2026-12-29T10:00:00Z","findings":[{"type":"owner_left","system":"aws","tenant":"production","resource":"iam-user","externalId":"arn:aws:iam::123:user/bob","email":"bob@acme.com"},{"type":"no_owner","system":"aws","tenant":"production","resource":"iam-user","externalId":"arn:aws:iam::123:user/ops","email":""}]}`)
	emptyOutput := json.RawMessage(`{"detectedAt":"2026-12-29T10:00:00Z","findings":null}`)

	openMockApp := func(workflowService *testutil.MockWorkflowService, closed *bool) OpenLeanApplicationFunc {
		return func(context.Context, *slog.Logger) (*contract.RuntimeApplication, func(), error) {
			return &contract.RuntimeApplication{
				WorkflowService: workflowService,
			}, func() {
				if closed != nil {
					*closed = true
				}
			}, nil
		}
	}

	t.Run("prints findings as text", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		workflowService := testutil.NewMockWorkflowService(ctrl)
		closed := false

		workflowService.EXPECT().LaunchEngine(gomock.Any()).Return(nil)
		workflowService.EXPECT().StartWorkflow(gomock.Any(), string(domain.WorkflowTypeIdentityDrift)).Return("run-1", nil)
		gomock.InOrder(
			workflowService.EXPECT().GetRun(gomock.Any(), string(domain.WorkflowTypeIdentityDrift), "run-1").
				Return(domain.WorkflowRunState{Id: "run-1", Name: string(domain.WorkflowTypeIdentityDrift), Status: domain.WorkflowStepPending}, nil),
			workflowService.EXPECT().GetRun(gomock.Any(), string(domain.WorkflowTypeIdentityDrift), "run-1").
				Return(domain.WorkflowRunState{Id: "run-1", Name: string(domain.WorkflowTypeIdentityDrift), Status: domain.WorkflowStepSucceeded, Output: findingsOutput}, nil),
		)

		stdout, stderr, err := executeCommand(t, buildRootCommand("dev", serveNothing, openMockApp(workflowService, &closed)), "drift", "run")

		require.NoError(t, err, stderr)
		assert.Equal(t, "owner_left\taws\tproduction\tiam-user\tarn:aws:iam::123:user/bob\tbob@acme.com\nno_owner\taws\tproduction\tiam-user\tarn:aws:iam::123:user/ops\t\n", stdout)
		assert.Empty(t, stderr)
		assert.True(t, closed)
	})

	t.Run("prints findings as JSON", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		workflowService := testutil.NewMockWorkflowService(ctrl)

		workflowService.EXPECT().LaunchEngine(gomock.Any()).Return(nil)
		workflowService.EXPECT().StartWorkflow(gomock.Any(), string(domain.WorkflowTypeIdentityDrift)).Return("run-1", nil)
		workflowService.EXPECT().GetRun(gomock.Any(), string(domain.WorkflowTypeIdentityDrift), "run-1").
			Return(domain.WorkflowRunState{Id: "run-1", Name: string(domain.WorkflowTypeIdentityDrift), Status: domain.WorkflowStepSucceeded, Output: findingsOutput}, nil)

		stdout, stderr, err := executeCommand(t, buildRootCommand("dev", serveNothing, openMockApp(workflowService, nil)), "drift", "run", "--json")

		require.NoError(t, err, stderr)
		assert.JSONEq(t, string(findingsOutput), stdout)
		assert.Empty(t, stderr)
	})

	t.Run("prints no findings as text and empty array as JSON", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		workflowService := testutil.NewMockWorkflowService(ctrl)

		workflowService.EXPECT().LaunchEngine(gomock.Any()).Return(nil)
		workflowService.EXPECT().StartWorkflow(gomock.Any(), string(domain.WorkflowTypeIdentityDrift)).Return("run-1", nil)
		workflowService.EXPECT().GetRun(gomock.Any(), string(domain.WorkflowTypeIdentityDrift), "run-1").
			Return(domain.WorkflowRunState{Id: "run-1", Name: string(domain.WorkflowTypeIdentityDrift), Status: domain.WorkflowStepSucceeded, Output: emptyOutput}, nil)

		stdout, stderr, err := executeCommand(t, buildRootCommand("dev", serveNothing, openMockApp(workflowService, nil)), "drift", "run")

		require.NoError(t, err, stderr)
		assert.Equal(t, "no findings\n", stdout)
		assert.Empty(t, stderr)

		workflowService.EXPECT().LaunchEngine(gomock.Any()).Return(nil)
		workflowService.EXPECT().StartWorkflow(gomock.Any(), string(domain.WorkflowTypeIdentityDrift)).Return("run-2", nil)
		workflowService.EXPECT().GetRun(gomock.Any(), string(domain.WorkflowTypeIdentityDrift), "run-2").
			Return(domain.WorkflowRunState{Id: "run-2", Name: string(domain.WorkflowTypeIdentityDrift), Status: domain.WorkflowStepSucceeded, Output: emptyOutput}, nil)

		jsonStdout, jsonStderr, err := executeCommand(t, buildRootCommand("dev", serveNothing, openMockApp(workflowService, nil)), "drift", "run", "--json")

		require.NoError(t, err, jsonStderr)
		assert.JSONEq(t, `{"detectedAt":"2026-12-29T10:00:00Z","findings":[]}`, jsonStdout)
		assert.Empty(t, jsonStderr)
	})

	t.Run("fails with the step errors once and empty stdout", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		workflowService := testutil.NewMockWorkflowService(ctrl)

		workflowService.EXPECT().LaunchEngine(gomock.Any()).Return(nil)
		workflowService.EXPECT().StartWorkflow(gomock.Any(), string(domain.WorkflowTypeIdentityDrift)).Return("run-1", nil)
		workflowService.EXPECT().GetRun(gomock.Any(), string(domain.WorkflowTypeIdentityDrift), "run-1").
			Return(domain.WorkflowRunState{
				Id:     "run-1",
				Name:   string(domain.WorkflowTypeIdentityDrift),
				Status: domain.WorkflowStepFailed,
				Error:  "run step sys-2-aws-iam-user: access denied",
			}, nil)

		stdout, stderr, exitCode := runWithExitCode(buildRootCommand("dev", serveNothing, openMockApp(workflowService, nil)), "drift", "run")

		assert.Equal(t, 1, exitCode)
		assert.Empty(t, stdout)
		assert.Equal(t, "Error: identity drift run run-1 failed: run step sys-2-aws-iam-user: access denied\n", stderr)
	})

	t.Run("retries start after ErrWorkflowRunActive", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		workflowService := testutil.NewMockWorkflowService(ctrl)

		workflowService.EXPECT().LaunchEngine(gomock.Any()).Return(nil)
		gomock.InOrder(
			workflowService.EXPECT().StartWorkflow(gomock.Any(), string(domain.WorkflowTypeIdentityDrift)).Return("", domain.ErrWorkflowRunActive),
			workflowService.EXPECT().StartWorkflow(gomock.Any(), string(domain.WorkflowTypeIdentityDrift)).Return("run-1", nil),
		)
		workflowService.EXPECT().GetRun(gomock.Any(), string(domain.WorkflowTypeIdentityDrift), "run-1").
			Return(domain.WorkflowRunState{Id: "run-1", Name: string(domain.WorkflowTypeIdentityDrift), Status: domain.WorkflowStepSucceeded, Output: emptyOutput}, nil)

		stdout, stderr, err := executeCommand(t, buildRootCommand("dev", serveNothing, openMockApp(workflowService, nil)), "drift", "run")

		require.NoError(t, err, stderr)
		assert.Equal(t, "no findings\n", stdout)
	})

	t.Run("returns engine launch error", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		workflowService := testutil.NewMockWorkflowService(ctrl)
		closed := false

		workflowService.EXPECT().LaunchEngine(gomock.Any()).Return(errors.New("dbos launch failed"))

		stdout, stderr, exitCode := runWithExitCode(buildRootCommand("dev", serveNothing, openMockApp(workflowService, &closed)), "drift", "run")

		assert.Equal(t, 1, exitCode)
		assert.Empty(t, stdout)
		assert.Contains(t, stderr, "dbos launch failed")
		assert.True(t, closed)
	})

	t.Run("returns non-active start error", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		workflowService := testutil.NewMockWorkflowService(ctrl)

		workflowService.EXPECT().LaunchEngine(gomock.Any()).Return(nil)
		workflowService.EXPECT().StartWorkflow(gomock.Any(), string(domain.WorkflowTypeIdentityDrift)).Return("", domain.ErrMultipleIdentitySources)

		stdout, stderr, exitCode := runWithExitCode(buildRootCommand("dev", serveNothing, openMockApp(workflowService, nil)), "drift", "run")

		assert.Equal(t, 1, exitCode)
		assert.Empty(t, stdout)
		assert.Contains(t, stderr, domain.ErrMultipleIdentitySources.Error())
	})

	t.Run("returns open application error", func(t *testing.T) {
		openApp := func(context.Context, *slog.Logger) (*contract.RuntimeApplication, func(), error) {
			return nil, nil, errors.New("database unreachable")
		}

		stdout, stderr, exitCode := runWithExitCode(buildRootCommand("dev", serveNothing, openApp), "drift", "run")

		assert.Equal(t, 1, exitCode)
		assert.Empty(t, stdout)
		assert.Contains(t, stderr, "database unreachable")
	})

	t.Run("drift parent command prints help", func(t *testing.T) {
		stdout, stderr, err := executeCommand(t, buildTestRootCommand(), "drift")

		require.NoError(t, err)
		assert.Contains(t, stdout, "open-iga drift")
		assert.Contains(t, stdout, "run")
		assert.Empty(t, stderr)
	})
}
