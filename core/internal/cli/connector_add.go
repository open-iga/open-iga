package cli

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/open-iga/core/internal/contract"
	"github.com/open-iga/core/internal/domain"
	"github.com/spf13/cobra"
)

type connectorAddFlags struct {
	url     string
	sha     string
	tenants []string
	envFile string
}

type connectorAddResult struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

const (
	validationPollInterval = 50 * time.Millisecond
	connectorAddLong       = `Validate a remote connector WASM module and onboard it as a managed system with its tenants.
Reads DATABASE_URL from the environment (or --env-file), runs database migrations, and saves the system.
No server is needed. Use a new, empty database when running from an LLM.

Output on success (exit code 0), to stdout:
  added <name> <id>
With --json:
  {"id": "...", "name": "..."}`
	connectorAddExample = `  open-iga connector add --url https://example.com/aws.wasm --sha <sha256-from-publisher> \
    --tenant 123456789012 --env-file .env

  open-iga connector add --url https://example.com/aws.wasm --sha <sha256-from-publisher> \
    --tenant 123456789012=Production --tenant 987654321098 --env-file .env --json`
)

func buildConnectorAddCommand(openLeanApp OpenLeanApplicationFunc) *cobra.Command {
	var flags connectorAddFlags

	addCommand := &cobra.Command{
		Use:     "add",
		Short:   "Validate a remote connector and add it as a managed system",
		Long:    connectorAddLong,
		Example: connectorAddExample,
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runConnectorAdd(cmd, flags, openLeanApp)
		},
	}

	addFlags := addCommand.Flags()
	addFlags.StringVar(&flags.url, "url", "", "HTTPS URL of a remote connector WASM module")
	addFlags.StringVar(&flags.sha, "sha", "", "expected sha256 of the remote connector from the publisher")
	addFlags.StringArrayVar(&flags.tenants, "tenant", nil, "tenant as <externalId>[=<name>] (repeat for multiple tenants)")
	addFlags.StringVar(&flags.envFile, envFileFlag, "", "env file with the connector config")
	for _, required := range []string{"url", "sha", "tenant"} {
		_ = addCommand.MarkFlagRequired(required)
	}

	return addCommand
}

func runConnectorAdd(cmd *cobra.Command, flags connectorAddFlags, openLeanApp OpenLeanApplicationFunc) error {
	sha, err := parseSHA256(flags.sha)
	if err != nil {
		return err
	}

	tenants := parseTenants(flags.tenants)
	if err := domain.ValidateNewTenants(tenants); err != nil {
		return fmt.Errorf("invalid --tenant: %w", err)
	}

	if err := loadEnvFile(flags.envFile); err != nil {
		return err
	}

	logger := buildLogger(cmd.ErrOrStderr(), false, isJSONRequested(cmd))
	app, closeApp, err := openLeanApp(cmd.Context(), logger)
	if err != nil {
		return err
	}
	defer closeApp()

	onboardingID := app.ConnectorService.ValidateByUrl(cmd.Context(), flags.url, sha)
	details, err := waitForValidation(cmd.Context(), app.ConnectorService, onboardingID)
	if err != nil {
		return err
	}

	if details.Status != domain.ConnectorValidationSuccess {
		return fmt.Errorf("validate connector: %w", details.Error)
	}

	if missing := details.ConnectorSpec.MissingRequiredEnvVars(); len(missing) > 0 {
		return fmt.Errorf("required config %s is not set: set each one as an env var or in the --env-file file", strings.Join(missing, ", "))
	}

	system, err := app.ManagedSystemService.Onboard(cmd.Context(), onboardingID, tenants)
	if err != nil {
		return fmt.Errorf("onboard system: %w", err)
	}

	return printConnectorAddResult(cmd, system)
}

func parseTenants(rawTenants []string) []domain.NewTenant {
	tenants := make([]domain.NewTenant, 0, len(rawTenants))
	for _, raw := range rawTenants {
		externalID, name, hasName := strings.Cut(raw, "=")
		if !hasName {
			name = externalID
		}

		tenants = append(tenants, domain.NewTenant{ExternalId: externalID, Name: name})
	}

	return tenants
}

func waitForValidation(ctx context.Context, connectorService contract.ConnectorService, onboardingID string) (*domain.ConnectorValidationResult, error) {
	ticker := time.NewTicker(validationPollInterval)
	defer ticker.Stop()

	for {
		details, ok := connectorService.GetOnboardedConnectorDetails(ctx, onboardingID)
		if !ok {
			return nil, fmt.Errorf("connector onboarding %q not found", onboardingID)
		}

		if details.Status != domain.ConnectorValidationPending {
			return details, nil
		}

		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("wait for connector validation: %w", ctx.Err())
		case <-ticker.C:
		}
	}
}

func printConnectorAddResult(cmd *cobra.Command, system *domain.ManagedSystem) error {
	if isJSONRequested(cmd) {
		return printAsJSON(cmd.OutOrStdout(), connectorAddResult{ID: system.Id, Name: system.Name})
	}

	if _, err := fmt.Fprintf(cmd.OutOrStdout(), "added %s %s\n", system.Name, system.Id); err != nil {
		return fmt.Errorf("write the result: %w", err)
	}

	return nil
}
