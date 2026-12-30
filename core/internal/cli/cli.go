package cli

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"github.com/joho/godotenv"
	"github.com/open-iga/core/internal/contract"
	"github.com/spf13/cobra"
)

type OpenLeanApplicationFunc func(ctx context.Context, logger *slog.Logger) (*contract.RuntimeApplication, func(), error)

type versionOutput struct {
	Version string `json:"version"`
}

const (
	exitSuccess = 0
	exitFailed  = 1
	envFileFlag = "env-file"
	rootLong    = `open-iga runs the core as CLI.

Data goes to stdout. Errors go to stderr. Exit codes: 0 success, 1 error.
All commands accept --json, also with --help. Then an error is one JSON line on stderr: {"error": "..."}.
LLMs: run "open-iga skills" for step-by-step guides, and "open-iga docs" for the index of the embedded documentation.`
	versionTemplate = `{{if eq (.Flag "json").Value.String "true"}}{{toVersionJSON .Version}}{{else}}{{.Name}} version {{.Version}}
{{end}}`
)

// Run runs the command named in args and returns the process exit code.
func Run(args []string, version string, serve func() error, openLeanApp OpenLeanApplicationFunc) int {
	return runRootCommand(buildRootCommand(version, serve, openLeanApp), args)
}

func runRootCommand(rootCommand *cobra.Command, args []string) int {
	asJSON := hasJSONArg(rootCommand, args)
	rootCommand.SilenceErrors = asJSON
	rootCommand.SetArgs(args)

	err := rootCommand.Execute()
	if err == nil {
		return exitSuccess
	}

	if asJSON {
		printErrorAsJSON(rootCommand.ErrOrStderr(), err)
	}

	return exitFailed
}

func buildRootCommand(version string, serve func() error, openLeanApp OpenLeanApplicationFunc) *cobra.Command {
	rootCommand := &cobra.Command{
		Use:          "open-iga",
		Version:      version,
		Short:        "open-iga runs the core as CLI",
		Long:         rootLong,
		SilenceUsage: true,
	}

	rootCommand.PersistentFlags().Bool(jsonFlag, false, "print JSON output and JSON errors")

	cobra.AddTemplateFunc("toVersionJSON", toVersionJSON)
	rootCommand.SetVersionTemplate(versionTemplate)
	setHelpWithJSON(rootCommand)
	rootCommand.AddCommand(buildServeCommand(serve), buildEnvCommand(), buildConnectorCommand(openLeanApp), buildDriftCommand(openLeanApp), buildDocsCommand(), buildSkillsCommand(), buildVersionCommand(version))

	return rootCommand
}

func setHelpWithJSON(rootCommand *cobra.Command) {
	printTextHelp := rootCommand.HelpFunc()
	rootCommand.SetHelpFunc(func(cmd *cobra.Command, args []string) {
		if !isJSONRequested(cmd) {
			printTextHelp(cmd, args)

			return
		}

		_ = printAsJSON(cmd.OutOrStdout(), toHelpOutput(cmd))
	})
}

// toVersionJSON gives --version --json the same output as version --json.
func toVersionJSON(version string) (string, error) {
	var output strings.Builder
	err := printAsJSON(&output, versionOutput{Version: version})

	return output.String(), err
}

func buildVersionCommand(version string) *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print the version",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if isJSONRequested(cmd) {
				return printAsJSON(cmd.OutOrStdout(), versionOutput{Version: version})
			}

			if _, err := fmt.Fprintf(cmd.OutOrStdout(), "open-iga version %s\n", version); err != nil {
				return fmt.Errorf("write the version: %w", err)
			}

			return nil
		},
	}
}

func buildServeCommand(serve func() error) *cobra.Command {
	var envFile string

	serveCommand := &cobra.Command{
		Use:   "serve",
		Short: "Start the core HTTP server",
		Long:  "Start the core HTTP server. Reads its config from the env vars and from the file given with --env-file; env vars that are already set win. Run \"open-iga env\" to list the env vars. The logs are JSON lines on stdout.",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if !isJSONRequested(cmd) {
				printBannerOnTerminal(cmd.ErrOrStderr())
			}

			// The env file is only for local development, so a missing or broken file is skipped
			_ = godotenv.Load(envFile)

			return serve()
		},
	}
	serveCommand.Flags().StringVar(&envFile, envFileFlag, ".env", "env file for local development; skipped when it cannot be read")

	return serveCommand
}
