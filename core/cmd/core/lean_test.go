package main

import (
	"context"
	"testing"
	"time"

	"github.com/open-iga/core/internal/domain"
	"github.com/open-iga/core/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
)

func TestOpenLeanApplication(t *testing.T) {
	ctx := context.Background()

	pgContainer, err := postgres.Run(
		ctx,
		"postgres:19.0-alpine3.23",
		postgres.WithDatabase("open_iga"),
		postgres.WithUsername("test"),
		postgres.WithPassword("test"),
		postgres.BasicWaitStrategies(),
	)
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = pgContainer.Stop(ctx, nil)
	})

	connString, err := pgContainer.ConnectionString(ctx)
	require.NoError(t, err)

	t.Setenv("DATABASE_URL", connString)
	t.Setenv("HOST_URL", "")
	t.Setenv("GOOGLE_OAUTH_CLIENT_ID", "")
	t.Setenv("GOOGLE_OAUTH_CLIENT_SECRET", "")
	t.Setenv("ADMIN_USER_EMAIL", "")

	logger := testutil.NewTestLogger()

	runEmptyDrift := func(t *testing.T) {
		t.Helper()

		app, closeApp, err := openLeanApplication(ctx, logger)
		require.NoError(t, err)
		require.NotNil(t, app)
		defer closeApp()

		require.NoError(t, app.WorkflowService.LaunchEngine(context.Background()))

		runID, err := app.WorkflowService.StartWorkflow(ctx, string(domain.WorkflowTypeIdentityDrift))
		require.NoError(t, err)
		require.NotEmpty(t, runID)

		require.Eventually(t, func() bool {
			state, getErr := app.WorkflowService.GetRun(ctx, string(domain.WorkflowTypeIdentityDrift), runID)

			return getErr == nil && state.Status == domain.WorkflowStepSucceeded
		}, 15*time.Second, 100*time.Millisecond)

		state, err := app.WorkflowService.GetRun(ctx, string(domain.WorkflowTypeIdentityDrift), runID)
		require.NoError(t, err)
		assert.Contains(t, string(state.Output), `"findings":`)
	}

	runEmptyDrift(t)
	runEmptyDrift(t)
}
