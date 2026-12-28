package cli

import (
	"fmt"
	"os"

	"github.com/open-iga/core/internal/common"
	"github.com/open-iga/core/internal/domain"
	"github.com/open-iga/core/internal/remote/connector_runtime/wasm"
	"github.com/spf13/cobra"
)

type connectorInspectFlags struct {
	wasmPath string
	verbose  bool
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
	connectorInspectLong = `Validate a local connector WASM module and print what its manifest declares, as JSON. It runs no operation and needs no config.

Output on success (exit code 0), to stdout:
  {"name", "type", "description", "sha256", "allowedDomains": [],
   "config": [{"name", "description", "required", "default"}],
   "operations": [{"kind", "resource", "action", "description", "endpoints": [{"method", "url", "description"}], "config": []}]}

The top-level config applies to all operations. Pass kind, resource and action of an operation to "open-iga connector test".`
	connectorInspectExample = `  open-iga connector inspect --wasm dist/aws.wasm`
)

func buildConnectorInspectCommand() *cobra.Command {
	var flags connectorInspectFlags

	inspectCommand := &cobra.Command{
		Use:     "inspect",
		Short:   "Print the operations, config and endpoints of a local connector WASM module",
		Long:    connectorInspectLong,
		Example: connectorInspectExample,
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runConnectorInspect(cmd, flags)
		},
	}
	inspectCommand.Flags().StringVar(&flags.wasmPath, "wasm", "", "path of the connector WASM module")
	inspectCommand.Flags().BoolVar(&flags.verbose, "verbose", false, "also print the runtime info logs to stderr")
	_ = inspectCommand.MarkFlagRequired("wasm")

	return inspectCommand
}

func runConnectorInspect(cmd *cobra.Command, flags connectorInspectFlags) error {
	wasmData, err := os.ReadFile(flags.wasmPath)
	if err != nil {
		return fmt.Errorf("read the --wasm file: %w", err)
	}

	logger := buildLogger(cmd.ErrOrStderr(), flags.verbose, isJSONRequested(cmd))
	connectorRuntime := wasm.NewConnectorRuntime(logger, &emailRecorder{sentEmails: []sentEmail{}})

	defer common.WithErrorLogged(cmd.Context(), logger, connectorRuntime.Close)

	spec, hash, err := loadOrValidateConnector(cmd.Context(), connectorRuntime, flags.wasmPath, wasmData, logger)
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
