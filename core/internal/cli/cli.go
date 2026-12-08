package cli

import (
	"github.com/spf13/cobra"
)

const (
	exitSuccess = 0
	exitFailed  = 1
)

// Run runs the command named in args and returns the process exit code.
func Run(args []string, serve func()) int {
	printBannerOnTerminal()

	rootCommand := buildRootCommand(serve)
	rootCommand.SetArgs(args)

	if err := rootCommand.Execute(); err != nil {
		return exitFailed
	}

	return exitSuccess
}

func buildRootCommand(serve func()) *cobra.Command {
	rootCommand := &cobra.Command{
		Use:          "open-iga",
		Short:        "open-iga runs the core as CLI",
		Long:         "open-iga runs the core as CLI. Data goes to stdout; Errors go to stderr. Use --json for JSON output where a command supports it. Exit codes: 0 success, 1 error.",
		SilenceUsage: true,
	}
	rootCommand.AddCommand(buildServeCommand(serve), buildEnvCommand())

	return rootCommand
}

func buildServeCommand(serve func()) *cobra.Command {
	return &cobra.Command{
		Use:   "serve",
		Short: "Start the core HTTP server",
		Long: "Start the core HTTP server. Reads its config from the env vars and from a .env file in the working directory.\n" +
			"Runs until it gets SIGINT or SIGTERM. Run \"open-iga env\" to list the env vars.",
		Args: cobra.NoArgs,
		Run:  func(*cobra.Command, []string) { serve() },
	}
}
