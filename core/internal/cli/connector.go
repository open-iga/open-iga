package cli

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"slices"
	"strings"

	"github.com/joho/godotenv"
	"github.com/open-iga/core/internal/common"
	"github.com/open-iga/core/internal/contract"
	"github.com/open-iga/core/internal/domain"
	"github.com/open-iga/core/internal/remote/connector_runtime/wasm"
	"github.com/spf13/cobra"
)

type connectorSourceFlags struct {
	wasmPath string
	url      string
	sha      string
}

type connectorTestFlags struct {
	source         connectorSourceFlags
	kind           string
	resource       string
	action         string
	input          string
	emailRecipient string
	envFile        string
	verbose        bool
}

// connectorTestResult is what connector test prints: the connector output and the emails that the connector sent.
type connectorTestResult struct {
	Output     json.RawMessage `json:"output"`
	SentEmails []sentEmail     `json:"sentEmails"`
}

type sentEmail struct {
	To      string `json:"to"`
	Subject string `json:"subject"`
	Body    string `json:"body"`
}

// emailRecorder keeps the emails of the connector, so connector test prints them and sends nothing.
type emailRecorder struct {
	sentEmails []sentEmail
}

const connectorTestLong = `Run one operation of a connector WASM module with the same rules as "open-iga serve":
scoped config, egress only to the declared endpoints over https, 50 MiB of memory and 60 seconds.
Pass --wasm for a local file, or --url and --sha for an HTTPS URL. Get --sha from the publisher
(for the open-iga connectors, the .wasm.hash.txt file of the GitHub release). No database is needed.

The connector config comes from the env vars and from the file given with --env-file.
Emails that the connector sends are not sent. They are printed in sentEmails.

Output on success (exit code 0), to stdout:
  {"output": <the JSON that the connector returned>, "sentEmails": [{"to": "...", "subject": "...", "body": "..."}]}

On failure (exit code 1), stderr has the cause and what to do.
Run "open-iga connector inspect" to list the operations and the config of the module.`

const connectorTestExample = `  open-iga connector test --wasm dist/aws.wasm --kind account-action --resource iam-user --action list \
    --input '{"tenant":{"id":"000000000000"}}' --env-file .env

  open-iga connector test --url https://example.com/aws.wasm --sha <sha256-from-publisher> \
    --kind account-action --resource iam-user --action list --input '{"tenant":{"id":"000000000000"}}' --env-file .env

  echo '{"tenant":{"id":"000000000000"},"email":"ada@example.com","firstname":"ada","lastname":"lovelace"}' | \
    open-iga connector test --wasm dist/aws.wasm --kind account-action --resource iam-user --action create \
    --input - --email-recipient ada@example.com`

func (r *emailRecorder) Send(_ context.Context, email *domain.Email) error {
	r.sentEmails = append(r.sentEmails, sentEmail{To: email.To, Subject: email.Subject, Body: email.Body})

	return nil
}

func buildConnectorCommand(openLeanApp OpenLeanApplicationFunc) *cobra.Command {
	connectorCommand := &cobra.Command{
		Use:   "connector",
		Short: "Work with a connector WASM module",
		Args:  cobra.NoArgs,
		// Cobra checks Args only on a command with a run function, so without it an unknown subcommand exits with 0
		RunE: func(cmd *cobra.Command, _ []string) error {
			return cmd.Help()
		},
	}
	connectorCommand.AddCommand(buildConnectorInspectCommand(), buildConnectorTestCommand(), buildConnectorAddCommand(openLeanApp))

	return connectorCommand
}

func registerConnectorSourceFlags(cmd *cobra.Command, flags *connectorSourceFlags) {
	cmdFlags := cmd.Flags()
	cmdFlags.StringVar(&flags.wasmPath, "wasm", "", "path of a local connector WASM module")
	cmdFlags.StringVar(&flags.url, "url", "", "HTTPS URL of a remote connector WASM module")
	cmdFlags.StringVar(&flags.sha, "sha", "", "expected sha256 of the remote connector from the publisher (required with --url)")
	cmd.MarkFlagsOneRequired("wasm", "url")
	cmd.MarkFlagsMutuallyExclusive("wasm", "url")
	cmd.MarkFlagsRequiredTogether("url", "sha")
}

func readConnectorWasm(ctx context.Context, runtime contract.ConnectorRuntime, flags connectorSourceFlags, useURL bool) (string, []byte, error) {
	if useURL {
		sha, err := parseSHA256(flags.sha)
		if err != nil {
			return "", nil, err
		}

		wasmData, err := runtime.FetchVerifiedConnector(ctx, flags.url, sha)
		if err != nil {
			return "", nil, fmt.Errorf("fetch the --url connector: %w", err)
		}

		return flags.url, wasmData, nil
	}

	wasmData, err := wasm.ReadLocalConnector(flags.wasmPath)
	if err != nil {
		return "", nil, fmt.Errorf("read the --wasm file: %w", err)
	}

	return flags.wasmPath, wasmData, nil
}

func parseSHA256(raw string) (string, error) {
	if len(raw) != sha256.Size*2 {
		return "", errors.New("--sha must be a 64-character hex sha256 from the publisher")
	}

	if _, err := hex.DecodeString(raw); err != nil {
		return "", errors.New("--sha must be a 64-character hex sha256 from the publisher")
	}

	return strings.ToLower(raw), nil
}

func buildConnectorTestCommand() *cobra.Command {
	return buildConnectorTestCommandWithRuntime(buildTestRuntime)
}

func buildTestRuntime(logger *slog.Logger, emailSender contract.EmailSender) contract.ConnectorRuntime {
	return wasm.NewConnectorRuntimeWithCacheDir(logger, emailSender, getCompilationCacheDir(logger), domain.NewUnrestrictedConnectorSpec)
}

func buildConnectorTestCommandWithRuntime(newRuntime func(*slog.Logger, contract.EmailSender) contract.ConnectorRuntime) *cobra.Command {
	var flags connectorTestFlags

	testCommand := &cobra.Command{
		Use:     "test",
		Short:   "Run one operation of a connector WASM module",
		Long:    connectorTestLong,
		Example: connectorTestExample,
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runConnectorTest(cmd, flags, newRuntime)
		},
	}

	registerConnectorSourceFlags(testCommand, &flags.source)
	testFlags := testCommand.Flags()
	testFlags.StringVar(&flags.kind, "kind", "", "operation kind: account-action, entitlement or identity")
	testFlags.StringVar(&flags.resource, "resource", "", "managed resource of the operation, for example iam-user")
	testFlags.StringVar(&flags.action, "action", "", "action of the operation, for example list or create")
	testFlags.StringVar(&flags.input, "input", "{}", `input of the operation as JSON; "-" reads it from stdin`)
	testFlags.StringVar(&flags.emailRecipient, "email-recipient", "", "identity email that the connector can send an email to")
	testFlags.StringVar(&flags.envFile, envFileFlag, "", "env file with the connector config")
	testFlags.BoolVar(&flags.verbose, "verbose", false, "also print the runtime info logs to stderr")
	for _, required := range []string{"kind", "resource", "action"} {
		_ = testCommand.MarkFlagRequired(required)
	}

	return testCommand
}

func runConnectorTest(cmd *cobra.Command, flags connectorTestFlags, newRuntime func(*slog.Logger, contract.EmailSender) contract.ConnectorRuntime) error {
	input, err := readInput(cmd.InOrStdin(), flags.input)
	if err != nil {
		return err
	}

	if err := loadEnvFile(flags.envFile); err != nil {
		return err
	}

	recorder := &emailRecorder{sentEmails: []sentEmail{}}
	logger := buildLogger(cmd.ErrOrStderr(), flags.verbose, isJSONRequested(cmd))
	connectorRuntime := newRuntime(logger, recorder)

	defer common.WithErrorLogged(cmd.Context(), logger, connectorRuntime.Close)

	source, wasmData, err := readConnectorWasm(cmd.Context(), connectorRuntime, flags.source, cmd.Flags().Changed("url"))
	if err != nil {
		return err
	}

	spec, hash, err := loadOrValidateConnector(cmd.Context(), connectorRuntime, source, wasmData, logger)
	if err != nil {
		return err
	}

	tenantExternalID := extractTenantExternalID(input)
	if err := checkOperation(spec, flags, tenantExternalID); err != nil {
		return err
	}

	connectorRuntime.CompileConnector(cmd.Context(), source, hash, spec)
	output, err := connectorRuntime.Execute(cmd.Context(), source, hash, domain.ConnectorInvocation{
		Kind:             domain.ConnectorKind(flags.kind),
		ManagedResource:  flags.resource,
		Type:             flags.action,
		Input:            input,
		TenantExternalId: tenantExternalID,
		EmailRecipient:   flags.emailRecipient,
	})
	if err != nil {
		return fmt.Errorf("the operation failed: %w", err)
	}

	return printAsJSON(cmd.OutOrStdout(), connectorTestResult{Output: output, SentEmails: recorder.sentEmails})
}

// readInput returns the --input JSON; "-" reads it from stdin.
func readInput(stdin io.Reader, input string) (json.RawMessage, error) {
	raw := []byte(input)
	if input == "-" {
		var err error
		if raw, err = io.ReadAll(stdin); err != nil {
			return nil, fmt.Errorf("read --input from stdin: %w", err)
		}
	}

	if !json.Valid(raw) {
		return nil, errors.New(`--input is not valid JSON: pass a JSON object, for example --input '{"tenant":{"id":"123"}}'`)
	}

	return raw, nil
}

func loadEnvFile(envFile string) error {
	if envFile == "" {
		return nil
	}

	if err := godotenv.Load(envFile); err != nil {
		return fmt.Errorf("read the --env-file file: %w", err)
	}

	return nil
}

func extractTenantExternalID(input json.RawMessage) string {
	var top map[string]json.RawMessage
	if err := json.Unmarshal(input, &top); err != nil {
		return ""
	}

	rawTenant, ok := top["tenant"]
	if !ok {
		return ""
	}

	var tenant map[string]json.RawMessage
	if err := json.Unmarshal(rawTenant, &tenant); err != nil {
		return ""
	}

	rawID, ok := tenant["id"]
	if !ok {
		return ""
	}

	var id string
	if err := json.Unmarshal(rawID, &id); err != nil {
		return ""
	}

	return id
}

// checkOperation fails before the run when config is missing or the connector does not declare the operation.
func checkOperation(spec *domain.ConnectorSpec, flags connectorTestFlags, tenantExternalID string) error {
	if err := checkConnectorConfig(spec, tenantExternalID); err != nil {
		return err
	}

	operation := domain.OperationKey(domain.ConnectorKind(flags.kind), flags.resource, flags.action)
	operations := spec.ListOperations()
	declared := make([]string, 0, len(operations))
	for _, op := range operations {
		declared = append(declared, domain.OperationKey(op.Kind, op.Resource, op.Action))
	}

	if !slices.Contains(declared, operation) {
		return fmt.Errorf("the connector declares no operation %s: use one of these as <kind>.<resource>.<action>: %s", operation, strings.Join(declared, ", "))
	}

	return nil
}

func checkConnectorConfig(spec *domain.ConnectorSpec, tenantExternalID string) error {
	if tenantExternalID != "" {
		if err := spec.CheckRequiredConfig([]string{tenantExternalID}); err != nil {
			return fmt.Errorf("required config is not set: %w: set each one as an env var or in the --env-file file", err)
		}

		return nil
	}

	if missing := spec.MissingRequiredEnvVars(); len(missing) > 0 {
		return fmt.Errorf("required config %s is not set: set each one as an env var or in the --env-file file", strings.Join(missing, ", "))
	}

	return nil
}

// buildLogger logs only warnings and errors, unless verbose, so stderr has only what the caller must act on.
func buildLogger(stderr io.Writer, verbose bool, asJSON bool) *slog.Logger {
	level := slog.LevelWarn
	if verbose {
		level = slog.LevelInfo
	}

	if asJSON {
		return slog.New(slog.NewJSONHandler(stderr, &slog.HandlerOptions{Level: level}))
	}

	return slog.New(slog.NewTextHandler(stderr, &slog.HandlerOptions{Level: level}))
}
