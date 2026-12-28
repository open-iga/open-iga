package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"

	"github.com/open-iga/core/internal/contract"
	"github.com/open-iga/core/internal/testutil"
	"github.com/stretchr/testify/assert"
)

func TestNewRouter(t *testing.T) {
	indexHTML := "<!doctype html><html><body>OpenIGA</body></html>"
	favicon := "<svg></svg>"
	chunkJS := "console.log('id');"

	consoleFS := fstest.MapFS{
		"index.html":        {Data: []byte(indexHTML)},
		"favicon.svg":       {Data: []byte(favicon)},
		"assets/_id-abc.js": {Data: []byte(chunkJS)},
	}
	router := newRouter(testutil.NewTestAppConfig(), testutil.NewTestLogger(), &contract.RuntimeApplication{}, newConsoleHandler(consoleFS))

	t.Run("routes /api requests to the API router", func(t *testing.T) {
		healthRec := httptest.NewRecorder()
		router.ServeHTTP(healthRec, httptest.NewRequest(http.MethodGet, "/api/health", nil))
		assert.Equal(t, http.StatusOK, healthRec.Code)
		assert.NotEqual(t, indexHTML, healthRec.Body.String())

		usersRec := httptest.NewRecorder()
		router.ServeHTTP(usersRec, httptest.NewRequest(http.MethodGet, "/api/v1/users", nil))
		assert.Equal(t, http.StatusUnauthorized, usersRec.Code)

		for _, missingAPIPath := range []string{"/api", "/api/does-not-exist"} {
			missingRec := httptest.NewRecorder()
			router.ServeHTTP(missingRec, httptest.NewRequest(http.MethodGet, missingAPIPath, nil))
			assert.Equal(t, http.StatusNotFound, missingRec.Code, missingAPIPath)
			assert.NotEqual(t, indexHTML, missingRec.Body.String(), missingAPIPath)
		}
	})

	t.Run("serves embedded static assets directly", func(t *testing.T) {
		faviconRec := httptest.NewRecorder()
		router.ServeHTTP(faviconRec, httptest.NewRequest(http.MethodGet, "/favicon.svg", nil))
		assert.Equal(t, http.StatusOK, faviconRec.Code)
		assert.Equal(t, favicon, faviconRec.Body.String())

		chunkRec := httptest.NewRecorder()
		router.ServeHTTP(chunkRec, httptest.NewRequest(http.MethodGet, "/assets/_id-abc.js", nil))
		assert.Equal(t, http.StatusOK, chunkRec.Code)
		assert.Equal(t, chunkJS, chunkRec.Body.String())
	})

	t.Run("serves index.html for root, SPA routes, and missing non-/api paths", func(t *testing.T) {
		paths := []string{
			"/",
			"/index.html",
			"/auth/google/callback?code=abc&state=xyz",
			"/managed-systems/123",
			"/assets/missing.js",
			"/assets/",
			"/api-keys",
		}

		for _, requestPath := range paths {
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, requestPath, nil))
			assert.Equal(t, http.StatusOK, rec.Code, requestPath)
			assert.Contains(t, rec.Header().Get("Content-Type"), "text/html", requestPath)
			assert.Equal(t, indexHTML, rec.Body.String(), requestPath)
		}
	})

	t.Run("returns 404 for non-/api requests in default dev build without embed_console", func(t *testing.T) {
		devRouter := NewRouter(testutil.NewTestAppConfig(), testutil.NewTestLogger(), &contract.RuntimeApplication{})

		rec := httptest.NewRecorder()
		devRouter.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
		assert.Equal(t, http.StatusNotFound, rec.Code)

		healthRec := httptest.NewRecorder()
		devRouter.ServeHTTP(healthRec, httptest.NewRequest(http.MethodGet, "/api/health", nil))
		assert.Equal(t, http.StatusOK, healthRec.Code)
	})
}
