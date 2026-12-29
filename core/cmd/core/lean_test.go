package main

import (
	"context"
	"testing"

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

	startEmptyDrift := func(t *testing.T) {
		t.Helper()

		app, closeApp, err := openLeanApplication(ctx, logger)
		require.NoError(t, err)
		require.NotNil(t, app)
		defer closeApp()

		require.NoError(t, app.WorkflowService.LaunchEngine(context.Background()))

		_, err = app.WorkflowService.StartWorkflow(ctx, string(domain.WorkflowTypeIdentityDrift))
		assert.ErrorIs(t, err, domain.ErrNoIdentitySource)
	}

	startEmptyDrift(t)
	startEmptyDrift(t)
}
