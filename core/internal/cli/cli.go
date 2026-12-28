package cli

import (
	"github.com/joho/godotenv"
	"github.com/spf13/cobra"
)

const (
	exitSuccess = 0
	exitFailed  = 1
	envFileFlag = "env-file"
)

// Run runs the command named in args and returns the process exit code.
func Run(args []string, version string, serve func()) int {
	printBannerOnTerminal()

	rootCommand := buildRootCommand(version, serve)
	rootCommand.SetArgs(args)

	if err := rootCommand.Execute(); err != nil {
		return exitFailed
	}

	return exitSuccess
}

func buildRootCommand(version string, serve func()) *cobra.Command {
	rootCommand := &cobra.Command{
		Use:          "open-iga",
		Version:      version,
		Short:        "open-iga runs the core as CLI",
		Long:         "open-iga runs the core as CLI. Data goes to stdout; Errors go to stderr. Use --json for JSON output where a command supports it. Exit codes: 0 success, 1 error.",
		SilenceUsage: true,
	}
	rootCommand.AddCommand(buildServeCommand(serve), buildEnvCommand(), buildConnectorCommand(), buildDocsCommand())

	return rootCommand
}

func buildServeCommand(serve func()) *cobra.Command {
	var envFile string

	serveCommand := &cobra.Command{
		Use:   "serve",
		Short: "Start the core HTTP server",
		Long:  "Start the core HTTP server. Reads its config from the env vars and from the file given with --env-file; env vars that are already set win. Run \"open-iga env\" to list the env vars.",
		Args:  cobra.NoArgs,
		Run: func(*cobra.Command, []string) {
			// The env file is only for local development, so a missing or broken file is skipped
			_ = godotenv.Load(envFile)
			serve()
		},
	}
	serveCommand.Flags().StringVar(&envFile, envFileFlag, ".env", "env file for local development; skipped when it cannot be read")

	return serveCommand
}
