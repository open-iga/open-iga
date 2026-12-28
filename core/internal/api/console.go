package api

import (
	"bytes"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"time"
)

const indexHTMLFile = "index.html"

func newConsoleHandler(consoleFS fs.FS) http.Handler {
	indexHTML, err := fs.ReadFile(consoleFS, indexHTMLFile)
	if err != nil {
		panic(err)
	}

	return buildConsoleHandler(consoleFS, indexHTML)
}

func buildConsoleHandler(consoleFS fs.FS, indexHTML []byte) http.Handler {
	fileServer := http.FileServerFS(consoleFS)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		filePath := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if isStaticConsoleFile(consoleFS, filePath) {
			fileServer.ServeHTTP(w, r)

			return
		}

		http.ServeContent(w, r, indexHTMLFile, time.Time{}, bytes.NewReader(indexHTML))
	})
}

func isStaticConsoleFile(consoleFS fs.FS, filePath string) bool {
	if filePath == "" || filePath == indexHTMLFile {
		return false
	}

	info, err := fs.Stat(consoleFS, filePath)
	if err != nil {
		return false
	}

	return !info.IsDir()
}
