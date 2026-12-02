package wasm

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/open-iga/core/internal/domain"
	"github.com/open-iga/core/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMatchesAnyGlob(t *testing.T) {
	globs := compileGlobs([]string{"*.amazonaws.com"})

	assert.True(t, matchesAnyGlob(globs, "sts.us-east-1.amazonaws.com"))
	assert.True(t, matchesAnyGlob(globs, "iam.amazonaws.com"))
	assert.False(t, matchesAnyGlob(globs, "evil.com"))
	assert.False(t, matchesAnyGlob(globs, "amazonaws.com.evil.com"))
}

func TestAllowedByEndpoints(t *testing.T) {
	endpoints := []domain.ResolvedEndpoint{
		{Method: "POST", URL: "https://api.personio.de/v2/auth/token"},
		{Method: "GET", URL: "https://api.personio.de/v2/persons/{personId}/employments"},
	}
	allowed := func(method string, rawURL string) bool {
		target, err := url.Parse(rawURL)
		require.NoError(t, err)

		return allowedByEndpoints(endpoints, target, method)
	}

	t.Run("allows a declared host+method+path", func(t *testing.T) {
		assert.True(t, allowed("POST", "https://api.personio.de/v2/auth/token"))
	})

	t.Run("allows a value in a path parameter", func(t *testing.T) {
		assert.True(t, allowed("GET", "https://api.personio.de/v2/persons/42/employments?limit=10"))
	})

	t.Run("denies an undeclared path on a declared host", func(t *testing.T) {
		assert.False(t, allowed("GET", "https://api.personio.de/v2/persons"))
		assert.False(t, allowed("POST", "https://api.personio.de/v2/auth/token/extra"))
	})

	t.Run("denies a path parameter value that leaves its segment", func(t *testing.T) {
		assert.False(t, allowed("GET", "https://api.personio.de/v2/persons//employments"))
		assert.False(t, allowed("GET", "https://api.personio.de/v2/persons/../employments"))
		assert.False(t, allowed("GET", "https://api.personio.de/v2/persons/42%2Fx/employments"))
	})

	t.Run("denies an undeclared host", func(t *testing.T) {
		assert.False(t, allowed("POST", "https://evil.personio.de/v2/auth/token"))
	})

	t.Run("denies a mismatched method", func(t *testing.T) {
		assert.False(t, allowed("GET", "https://api.personio.de/v2/auth/token"))
	})

	t.Run("fails closed on empty endpoints", func(t *testing.T) {
		target, err := url.Parse("https://api.personio.de/v2/auth/token")
		require.NoError(t, err)

		assert.False(t, allowedByEndpoints(nil, target, "POST"))
	})
}

func TestSend_DoesNotFollowRedirects(t *testing.T) {
	var followed bool
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/elsewhere" {
			followed = true
			return
		}
		http.Redirect(w, r, "/elsewhere", http.StatusFound)
	}))
	t.Cleanup(srv.Close)
	rt := NewConnectorRuntime(testutil.NewTestLogger())
	rt.httpClient = srv.Client()

	response := rt.send(context.Background(), egressRequest{URL: srv.URL}, http.MethodGet, "127.0.0.1")

	assert.Equal(t, http.StatusFound, response.Status)
	assert.False(t, followed)
}
