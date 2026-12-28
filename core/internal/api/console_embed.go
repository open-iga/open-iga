//go:build embed_console

package api

import (
	"embed"
	"io/fs"
	"net/http"
)

//go:embed all:embedded_console
var embeddedConsoleFS embed.FS

func newEmbeddedConsoleHandler() http.Handler {
	consoleFS, err := fs.Sub(embeddedConsoleFS, "embedded_console")
	if err != nil {
		panic(err)
	}

	return newConsoleHandler(consoleFS)
}
