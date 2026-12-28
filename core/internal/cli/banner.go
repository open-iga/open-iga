package cli

import (
	"fmt"
	"io"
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

// printBannerOnTerminal prints the banner only when output is a terminal, so piped output and logs stay clean.
func printBannerOnTerminal(output io.Writer) {
	file, isFile := output.(*os.File)
	if !isFile {
		return
	}

	fileInfo, err := file.Stat()
	if err != nil || fileInfo.Mode()&os.ModeCharDevice == 0 {
		return
	}

	_, _ = fmt.Fprint(output, banner)
}
