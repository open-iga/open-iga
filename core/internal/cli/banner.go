package cli

import (
	"fmt"
	"os"
)

const banner = "\n" +
	" ██████╗ ██████╗ ███████╗███╗   ██╗    ██╗ ██████╗  █████╗ \n" +
	"██╔═══██╗██╔══██╗██╔════╝████╗  ██║    ██║██╔════╝ ██╔══██╗\n" +
	"██║   ██║██████╔╝█████╗  ██╔██╗ ██║    ██║██║  ███╗███████║\n" +
	"██║   ██║██╔═══╝ ██╔══╝  ██║╚██╗██║    ██║██║   ██║██╔══██║\n" +
	"╚██████╔╝██║     ███████╗██║ ╚████║    ██║╚██████╔╝██║  ██║\n" +
	" ╚═════╝ ╚═╝     ╚══════╝╚═╝  ╚═══╝    ╚═╝ ╚═════╝ ╚═╝  ╚═╝\n" +
	"                                                           \n"

// printBannerOnTerminal prints the banner only when stdout is a terminal, so pipes, scripts and LLM agents get clean output.
func printBannerOnTerminal() {
	stdoutInfo, err := os.Stdout.Stat()
	if err != nil || stdoutInfo.Mode()&os.ModeCharDevice == 0 {
		return
	}

	fmt.Print(banner)
}
