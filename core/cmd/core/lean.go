package main

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/open-iga/core/internal/application"
	"github.com/open-iga/core/internal/common"
	"github.com/open-iga/core/internal/contract"
	"github.com/open-iga/core/internal/remote"
	"github.com/open-iga/core/internal/repository"
)

// openLeanApplication opens the database, runs migrations, and builds the lean application without launching the workflow engine.
func openLeanApplication(ctx context.Context, logger *slog.Logger) (*contract.RuntimeApplication, func(), error) {
	appConfig, err := common.NewLeanAppConfig()
	if err != nil {
		return nil, nil, fmt.Errorf("invalid configuration, run \"open-iga env\" to list the env vars:\n%w", err)
	}

	runtimeRepository, conn, err := repository.NewRepository(appConfig, logger)
	if err != nil {
		return nil, nil, fmt.Errorf("set up the database, check DATABASE_URL: %w", err)
	}

	runtimeRemote := remote.NewLeanRemote(appConfig, logger)
	closeApp := func() {
		runtimeRemote.WorkflowEngine.Shutdown(workflowShutdownTimeout)
		_ = runtimeRemote.ConnectorRuntime.Close(ctx)
		conn.Close()
	}

	runtimeApplication, err := application.NewLeanApplication(ctx, appConfig, logger, runtimeRemote, runtimeRepository)
	if err != nil {
		closeApp()

		return nil, nil, fmt.Errorf("create the application: %w", err)
	}

	return runtimeApplication, closeApp, nil
}
