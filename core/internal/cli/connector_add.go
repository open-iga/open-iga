package cli

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/open-iga/core/internal/contract"
	"github.com/open-iga/core/internal/domain"
	"github.com/open-iga/core/internal/remote/connector_runtime/wasm"
	"github.com/spf13/cobra"
)

type connectorAddFlags struct {
	source  connectorSourceFlags
	tenants []string
	envFile string
}

type connectorAddTenantResult struct {
	ExternalID string            `json:"externalId"`
	Config     map[string]string `json:"config"`
}

type connectorAddResult struct {
	ID      string                     `json:"id"`
	Name    string                     `json:"name"`
	Tenants []connectorAddTenantResult `json:"tenants"`
}

type preparedConnectorSource struct {
	useURL   bool
	url      string
	sha      string
	absPath  string
	wasmData []byte
}

const (
	validationPollInterval = 50 * time.Millisecond
	connectorAddLong       = `Validate a connector WASM module and onboard it as a managed system with its tenants.
Pass --wasm for a local file, or --url and --sha for an HTTPS URL.
A local file must stay at the same path and must not change after it is added.
Reads DATABASE_URL from the environment (or --env-file), runs database migrations, and saves the system.
No server is needed. Use a new, empty database when running from an LLM.

Output on success (exit code 0), to stdout:
  added <name> <id>
  tenant <externalId>: <CONFIG_VAR>=<ENV_VAR>, ...
With --json:
  {"id": "...", "name": "...", "tenants": [{"externalId": "...", "config": {"CONFIG_VAR": "ENV_VAR"}}]}`
	connectorAddExample = `  open-iga connector add --wasm dist/aws.wasm --tenant 123456789012 --env-file .env

  open-iga connector add --url https://example.com/aws.wasm --sha <sha256-from-publisher> \
    --tenant 123456789012 --env-file .env

  open-iga connector add --url https://example.com/aws.wasm --sha <sha256-from-publisher> \
    --tenant 123456789012=Production --tenant 987654321098 --env-file .env --json`
)

func buildConnectorAddCommand(openLeanApp OpenLeanApplicationFunc) *cobra.Command {
	var flags connectorAddFlags

	addCommand := &cobra.Command{
		Use:     "add",
		Short:   "Validate a connector and add it as a managed system",
		Long:    connectorAddLong,
		Example: connectorAddExample,
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runConnectorAdd(cmd, flags, openLeanApp)
		},
	}

	registerConnectorSourceFlags(addCommand, &flags.source)
	addFlags := addCommand.Flags()
	addFlags.StringArrayVar(&flags.tenants, "tenant", nil, "tenant as <externalId>[=<name>] (repeat for multiple tenants)")
	addFlags.StringVar(&flags.envFile, envFileFlag, "", "env file with the connector config")
	_ = addCommand.MarkFlagRequired("tenant")

	return addCommand
}

func runConnectorAdd(cmd *cobra.Command, flags connectorAddFlags, openLeanApp OpenLeanApplicationFunc) error {
	useURL := cmd.Flags().Changed("url")
	source, err := prepareConnectorSource(flags.source, useURL)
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

	onboardingID := startConnectorValidation(cmd.Context(), app.ConnectorService, source)
	details, err := waitForValidation(cmd.Context(), app.ConnectorService, onboardingID)
	if err != nil {
		return err
	}

	if details.Status != domain.ConnectorValidationSuccess {
		return fmt.Errorf("validate connector: %w", details.Error)
	}

	system, err := app.ManagedSystemService.Onboard(cmd.Context(), onboardingID, tenants)
	if err != nil {
		if errors.Is(err, domain.ErrMissingRequiredEnvVars) {
			return fmt.Errorf("onboard system: %w\nset each one as an env var or in the --env-file file", err)
		}

		return fmt.Errorf("onboard system: %w", err)
	}

	return printConnectorAddResult(cmd, buildConnectorAddResult(system, tenants, details.ConnectorSpec))
}

func prepareConnectorSource(flags connectorSourceFlags, useURL bool) (preparedConnectorSource, error) {
	if useURL {
		sha, err := parseSHA256(flags.sha)
		if err != nil {
			return preparedConnectorSource{}, err
		}

		return preparedConnectorSource{useURL: true, url: flags.url, sha: sha, absPath: "", wasmData: nil}, nil
	}

	// filepath.Abs drops "link/.." without following the link, so resolve symlinks first
	realPath, err := filepath.EvalSymlinks(flags.wasmPath)
	if err != nil {
		return preparedConnectorSource{}, fmt.Errorf("read the --wasm file: %w", err)
	}

	absPath, err := filepath.Abs(realPath)
	if err != nil {
		return preparedConnectorSource{}, fmt.Errorf("resolve the --wasm path: %w", err)
	}

	wasmData, err := wasm.ReadLocalConnector(absPath)
	if err != nil {
		return preparedConnectorSource{}, fmt.Errorf("read the --wasm file: %w", err)
	}

	return preparedConnectorSource{useURL: false, url: "", sha: "", absPath: absPath, wasmData: wasmData}, nil
}

func startConnectorValidation(ctx context.Context, connectorService contract.ConnectorService, source preparedConnectorSource) string {
	if source.useURL {
		return connectorService.ValidateByUrl(ctx, source.url, source.sha)
	}

	return connectorService.ValidateLocal(ctx, source.absPath, source.wasmData)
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

func buildConnectorAddResult(system *domain.ManagedSystem, tenants []domain.NewTenant, spec *domain.ConnectorSpec) connectorAddResult {
	tenantResults := make([]connectorAddTenantResult, 0, len(tenants))
	for _, tenant := range tenants {
		configSources := map[string]string{}
		if spec != nil {
			configSources = spec.ListConfigSources(tenant.ExternalId)
		}

		tenantResults = append(tenantResults, connectorAddTenantResult{
			ExternalID: tenant.ExternalId,
			Config:     configSources,
		})
	}

	return connectorAddResult{
		ID:      system.Id,
		Name:    system.Name,
		Tenants: tenantResults,
	}
}

func printConnectorAddResult(cmd *cobra.Command, result connectorAddResult) error {
	if isJSONRequested(cmd) {
		return printAsJSON(cmd.OutOrStdout(), result)
	}

	out := cmd.OutOrStdout()
	if _, err := fmt.Fprintf(out, "added %s %s\n", result.Name, result.ID); err != nil {
		return fmt.Errorf("write the result: %w", err)
	}

	for _, tenant := range result.Tenants {
		if len(tenant.Config) == 0 {
			continue
		}

		parts := make([]string, 0, len(tenant.Config))
		for _, name := range slices.Sorted(maps.Keys(tenant.Config)) {
			parts = append(parts, name+"="+tenant.Config[name])
		}

		if _, err := fmt.Fprintf(out, "  tenant %s: %s\n", tenant.ExternalID, strings.Join(parts, ", ")); err != nil {
			return fmt.Errorf("write the result: %w", err)
		}
	}

	return nil
}
