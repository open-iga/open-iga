package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/open-iga/core/internal/common"
	"github.com/open-iga/core/internal/contract"
	"github.com/open-iga/core/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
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
}

func TestNewLeanRouter(t *testing.T) {
	const token = "lean-test-token"
	newLeanConfig := func(t *testing.T) *common.AppConfig {
		t.Helper()
		t.Setenv("DATABASE_URL", "postgres://lean:lean@127.0.0.1:54320/open_iga")
		cfg, err := common.NewLeanAppConfig()
		require.NoError(t, err)

		return cfg
	}

	t.Run("starts a workflow with a valid bearer token", func(t *testing.T) {
		for _, header := range []string{"Bearer " + token, "bearer " + token, "Bearer  " + token} {
			ctrl := gomock.NewController(t)
			workflowService := testutil.NewMockWorkflowService(ctrl)
			workflowService.EXPECT().StartWorkflow(gomock.Any(), "identity-drift").Return("run-1", nil)
			router := NewLeanRouter(newLeanConfig(t), testutil.NewTestLogger(), &contract.RuntimeApplication{
				WorkflowService: workflowService,
			}, token)

			req := httptest.NewRequest(http.MethodPost, "/api/v1/workflows/identity-drift/runs", nil)
			req.Header.Set("Authorization", header)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			assert.Equal(t, http.StatusCreated, rec.Code, header)
			assert.JSONEq(t, `{"id": "run-1"}`, rec.Body.String(), header)
			ctrl.Finish()
		}
	})

	t.Run("rejects missing and wrong bearer tokens with 401 and no redirect", func(t *testing.T) {
		router := NewLeanRouter(newLeanConfig(t), testutil.NewTestLogger(), &contract.RuntimeApplication{}, token)

		for _, header := range []string{
			"",
			"Bearer",
			"Bearer" + token,
			"Bearer wrong-token",
			"Bearer " + strings.ToUpper(token),
			"Basic " + token,
		} {
			req := httptest.NewRequest(http.MethodPost, "/api/v1/workflows/identity-drift/runs", nil)
			if header != "" {
				req.Header.Set("Authorization", header)
			}
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			assert.Equal(t, http.StatusUnauthorized, rec.Code, header)
			assert.Equal(t, `Bearer realm="api"`, rec.Header().Get("WWW-Authenticate"), header)
			assert.JSONEq(t, `{"message": "Invalid or missing bearer token"}`, rec.Body.String(), header)
		}
	})

	t.Run("rejects requests when the configured token is empty", func(t *testing.T) {
		router := NewLeanRouter(newLeanConfig(t), testutil.NewTestLogger(), &contract.RuntimeApplication{}, "")

		req := httptest.NewRequest(http.MethodPost, "/api/v1/workflows/identity-drift/runs", nil)
		req.Header.Set("Authorization", "Bearer ")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusUnauthorized, rec.Code)
		assert.JSONEq(t, `{"message": "Invalid or missing bearer token"}`, rec.Body.String())
	})

	t.Run("rejects a session cookie alone without calling AuthService", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		t.Cleanup(ctrl.Finish)

		authService := testutil.NewMockAuthService(ctrl)
		router := NewLeanRouter(newLeanConfig(t), testutil.NewTestLogger(), &contract.RuntimeApplication{
			AuthService: authService,
		}, token)

		req := httptest.NewRequest(http.MethodPost, "/api/v1/workflows/identity-drift/runs", nil)
		req.AddCookie(&http.Cookie{Name: common.SessionCookieName, Value: "sid-1"})
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusUnauthorized, rec.Code)
		assert.JSONEq(t, `{"message": "Invalid or missing bearer token"}`, rec.Body.String())
	})

	t.Run("allows /api/health without a token", func(t *testing.T) {
		router := NewLeanRouter(newLeanConfig(t), testutil.NewTestLogger(), &contract.RuntimeApplication{}, token)

		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/health", nil))

		assert.Equal(t, http.StatusOK, rec.Code)
	})

	t.Run("returns 400 for an invalid request without a token", func(t *testing.T) {
		router := NewLeanRouter(newLeanConfig(t), testutil.NewTestLogger(), &contract.RuntimeApplication{}, token)

		req := httptest.NewRequest(http.MethodPost, "/api/v1/managed-systems", strings.NewReader("{}"))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusBadRequest, rec.Code)
	})

	t.Run("returns 404 for the console, auth routes, and /api/v1/users", func(t *testing.T) {
		router := NewLeanRouter(newLeanConfig(t), testutil.NewTestLogger(), &contract.RuntimeApplication{}, token)

		requests := []struct {
			method string
			path   string
		}{
			{http.MethodGet, "/"},
			{http.MethodGet, "/managed-systems/123"},
			{http.MethodGet, "/api/v1/auth/google"},
			{http.MethodGet, "/api/v1/auth/google/"},
			{http.MethodGet, "/api//v1/auth/google"},
			{http.MethodPost, "/api/v1/auth/google/callback"},
			{http.MethodPost, "/api/v1/auth/logout"},
			{http.MethodGet, "/api/v1/users"},
			{http.MethodGet, "/api/v1/users/"},
			{http.MethodGet, "/api//v1/users"},
		}

		for _, tc := range requests {
			for _, authHeader := range []string{"", "Bearer " + token} {
				req := httptest.NewRequest(tc.method, tc.path, nil)
				if authHeader != "" {
					req.Header.Set("Authorization", authHeader)
				}
				rec := httptest.NewRecorder()
				router.ServeHTTP(rec, req)

				assert.Equal(t, http.StatusNotFound, rec.Code, "%s %s auth=%q", tc.method, tc.path, authHeader)
			}
		}
	})
}
