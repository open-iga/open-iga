package main

import (
	"os"

	"github.com/open-iga/core/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:], runServer))
}
