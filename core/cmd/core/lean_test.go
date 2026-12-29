package main

import (
	"context"
	"testing"

	"github.com/open-iga/core/internal/testutil"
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

	firstApp, closeFirst, err := openLeanApplication(ctx, logger)
	require.NoError(t, err)
	require.NotNil(t, firstApp)
	closeFirst()

	secondApp, closeSecond, err := openLeanApplication(ctx, logger)
	require.NoError(t, err)
	require.NotNil(t, secondApp)
	closeSecond()
}
