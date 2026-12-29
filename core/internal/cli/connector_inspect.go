package cli

import (
	"log/slog"

	"github.com/open-iga/core/internal/common"
	"github.com/open-iga/core/internal/contract"
	"github.com/open-iga/core/internal/domain"
	"github.com/open-iga/core/internal/remote/connector_runtime/wasm"
	"github.com/spf13/cobra"
)

type connectorInspectFlags struct {
	source  connectorSourceFlags
	verbose bool
}

// connectorInspectResult is what connector inspect prints: the manifest, with the operations as a flat list.
type connectorInspectResult struct {
	Name           string                     `json:"name"`
	Type           domain.ConnectorType       `json:"type"`
	Description    string                     `json:"description"`
	SHA256         string                     `json:"sha256"`
	AllowedDomains []string                   `json:"allowedDomains"`
	Config         []domain.Config            `json:"config"`
	Operations     []domain.DeclaredOperation `json:"operations"`
}

const (
	connectorInspectLong = `Validate a connector WASM module and print what its manifest declares, as JSON. Pass --wasm for a local file, or --url and --sha for an HTTPS URL. Get --sha from the publisher (for the open-iga connectors, the .wasm.hash.txt file of the GitHub release). It runs no operation and needs no config.

Output on success (exit code 0), to stdout:
  {"name", "type", "description", "sha256", "allowedDomains": [],
   "config": [{"name", "description", "required", "default"}],
   "operations": [{"kind", "resource", "action", "description", "endpoints": [{"method", "url", "description"}], "config": []}]}

The top-level config applies to all operations. Pass kind, resource and action of an operation to "open-iga connector test".`
	connectorInspectExample = `  open-iga connector inspect --wasm dist/aws.wasm
  open-iga connector inspect --url https://example.com/aws.wasm --sha <sha256-from-publisher>`
)

func buildConnectorInspectCommand() *cobra.Command {
	return buildConnectorInspectCommandWithRuntime(buildInspectRuntime)
}

func buildInspectRuntime(logger *slog.Logger) contract.ConnectorRuntime {
	return wasm.NewConnectorRuntime(logger, &emailRecorder{sentEmails: []sentEmail{}})
}

func buildConnectorInspectCommandWithRuntime(newRuntime func(*slog.Logger) contract.ConnectorRuntime) *cobra.Command {
	var flags connectorInspectFlags

	inspectCommand := &cobra.Command{
		Use:     "inspect",
		Short:   "Print the operations, config and endpoints of a connector WASM module",
		Long:    connectorInspectLong,
		Example: connectorInspectExample,
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runConnectorInspect(cmd, flags, newRuntime)
		},
	}

	registerConnectorSourceFlags(inspectCommand, &flags.source)
	inspectCommand.Flags().BoolVar(&flags.verbose, "verbose", false, "also print the runtime info logs to stderr")

	return inspectCommand
}

func runConnectorInspect(cmd *cobra.Command, flags connectorInspectFlags, newRuntime func(*slog.Logger) contract.ConnectorRuntime) error {
	logger := buildLogger(cmd.ErrOrStderr(), flags.verbose, isJSONRequested(cmd))
	connectorRuntime := newRuntime(logger)

	defer common.WithErrorLogged(cmd.Context(), logger, connectorRuntime.Close)

	source, wasmData, err := readConnectorWasm(cmd.Context(), connectorRuntime, flags.source, cmd.Flags().Changed("url"))
	if err != nil {
		return err
	}

	spec, hash, err := loadOrValidateConnector(cmd.Context(), connectorRuntime, source, wasmData, logger)
	if err != nil {
		return err
	}

	return printAsJSON(cmd.OutOrStdout(), connectorInspectResult{
		Name:           spec.Name,
		Type:           spec.Type,
		Description:    spec.Description,
		SHA256:         hash,
		AllowedDomains: spec.AllowedDomains,
		Config:         spec.Config,
		Operations:     spec.ListOperations(),
	})
}
