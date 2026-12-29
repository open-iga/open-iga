package main

import (
	"os"

	"github.com/open-iga/core/internal/cli"
)

// version is set by goreleaser through link-time variable injection. This is only for local development
var version = "dev"

func main() {
	os.Exit(cli.Run(os.Args[1:], version, runServer, openLeanApplication))
}
