//go:build !embed_console

package api

import "net/http"

// newEmbeddedConsoleHandler returns 404 without the embed_console tag; local dev uses the Vite server.
func newEmbeddedConsoleHandler() http.Handler {
	return http.NotFoundHandler()
}
