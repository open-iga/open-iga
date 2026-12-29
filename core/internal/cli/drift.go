package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/open-iga/core/internal/contract"
	"github.com/open-iga/core/internal/domain"
	"github.com/spf13/cobra"
)

type driftRunFlags struct {
	envFile string
}

const (
	driftPollInterval = 50 * time.Millisecond
	driftRunLong      = `Run the identity-drift workflow and print the findings.
Reads DATABASE_URL from the environment (or --env-file), runs database migrations, launches the workflow engine,
starts identity-drift, and waits until the run ends. No server is needed. Use a new, empty database when running from an LLM.

Output on success (exit code 0, also with findings), to stdout:
  One line per finding: <type>	<system>	<tenant>	<resource>	<externalId>	<email>
  Or "no findings" when there are none.
With --json:
  The saved IdentityDriftReport JSON (empty findings is []).

On failure (exit code 1), nothing is printed to stdout and stderr has the error of each failed step.`
	driftRunExample = `  open-iga drift run --env-file .env
  open-iga drift run --env-file .env --json`
)

func buildDriftCommand(openLeanApp OpenLeanApplicationFunc) *cobra.Command {
	driftCommand := &cobra.Command{
		Use:   "drift",
		Short: "Find identity drift",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}
	driftCommand.AddCommand(buildDriftRunCommand(openLeanApp))

	return driftCommand
}

func buildDriftRunCommand(openLeanApp OpenLeanApplicationFunc) *cobra.Command {
	var flags driftRunFlags

	runCommand := &cobra.Command{
		Use:     "run",
		Short:   "Run the identity-drift workflow and print the findings",
		Long:    driftRunLong,
		Example: driftRunExample,
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runDrift(cmd, flags, openLeanApp)
		},
	}
	runCommand.Flags().StringVar(&flags.envFile, envFileFlag, "", "env file with the connector config")

	return runCommand
}

func runDrift(cmd *cobra.Command, flags driftRunFlags, openLeanApp OpenLeanApplicationFunc) error {
	if err := loadEnvFile(flags.envFile); err != nil {
		return err
	}

	// The workflow engine logs each failure and each start that is tried again. The returned error has the cause, so stderr has only that.
	app, closeApp, err := openLeanApp(cmd.Context(), slog.New(slog.DiscardHandler))
	if err != nil {
		return err
	}
	defer closeApp()

	// Do not pass a cancellable context to LaunchEngine: cancelling it marks runs in flight as failed.
	if err := app.WorkflowService.LaunchEngine(context.Background()); err != nil {
		return fmt.Errorf("run identity drift: %w", err)
	}

	runID, err := startDriftRun(cmd.Context(), app.WorkflowService)
	if err != nil {
		return err
	}

	state, err := waitForDriftRun(cmd.Context(), app.WorkflowService, runID)
	if err != nil {
		return err
	}

	if state.Status != domain.WorkflowStepSucceeded {
		// The run error has the name and the error of each failed step.
		return fmt.Errorf("identity drift run %s failed: %s", runID, state.Error)
	}

	return printDriftReport(cmd, state.Output)
}

func startDriftRun(ctx context.Context, workflowService contract.WorkflowService) (string, error) {
	ticker := time.NewTicker(driftPollInterval)
	defer ticker.Stop()

	for {
		runID, err := workflowService.StartWorkflow(ctx, string(domain.WorkflowTypeIdentityDrift))
		if err == nil {
			return runID, nil
		}

		if !errors.Is(err, domain.ErrWorkflowRunActive) {
			return "", fmt.Errorf("run identity drift: %w", err)
		}

		select {
		case <-ctx.Done():
			return "", fmt.Errorf("wait for active identity drift run: %w", ctx.Err())
		case <-ticker.C:
		}
	}
}

func waitForDriftRun(ctx context.Context, workflowService contract.WorkflowService, runID string) (domain.WorkflowRunState, error) {
	ticker := time.NewTicker(driftPollInterval)
	defer ticker.Stop()

	for {
		state, err := workflowService.GetRun(ctx, string(domain.WorkflowTypeIdentityDrift), runID)
		if err != nil {
			return domain.WorkflowRunState{}, fmt.Errorf("get identity drift run: %w", err)
		}

		if state.Status != domain.WorkflowStepPending {
			return state, nil
		}

		select {
		case <-ctx.Done():
			return domain.WorkflowRunState{}, fmt.Errorf("wait for identity drift run: %w", ctx.Err())
		case <-ticker.C:
		}
	}
}

func printDriftReport(cmd *cobra.Command, rawOutput json.RawMessage) error {
	var report domain.IdentityDriftReport
	if err := json.Unmarshal(rawOutput, &report); err != nil {
		return fmt.Errorf("decode identity drift report: %w", err)
	}

	if report.Findings == nil {
		report.Findings = []domain.IdentityDriftFinding{}
	}

	if isJSONRequested(cmd) {
		return printAsJSON(cmd.OutOrStdout(), report)
	}

	if len(report.Findings) == 0 {
		if _, err := fmt.Fprintln(cmd.OutOrStdout(), "no findings"); err != nil {
			return fmt.Errorf("write the result: %w", err)
		}

		return nil
	}

	for _, finding := range report.Findings {
		if _, err := fmt.Fprintf(cmd.OutOrStdout(), "%s\t%s\t%s\t%s\t%s\t%s\n", finding.Type, finding.System, finding.Tenant, finding.Resource, finding.ExternalId, finding.Email); err != nil {
			return fmt.Errorf("write the result: %w", err)
		}
	}

	return nil
}
