//go:build !embed_console

package api

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/open-iga/core/internal/contract"
	"github.com/open-iga/core/internal/testutil"
	"github.com/stretchr/testify/assert"
)

func TestNewRouterWithoutEmbeddedConsole(t *testing.T) {
	devRouter := NewRouter(testutil.NewTestAppConfig(), testutil.NewTestLogger(), &contract.RuntimeApplication{})

	rec := httptest.NewRecorder()
	devRouter.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	assert.Equal(t, http.StatusNotFound, rec.Code)

	healthRec := httptest.NewRecorder()
	devRouter.ServeHTTP(healthRec, httptest.NewRequest(http.MethodGet, "/api/health", nil))
	assert.Equal(t, http.StatusOK, healthRec.Code)
}
