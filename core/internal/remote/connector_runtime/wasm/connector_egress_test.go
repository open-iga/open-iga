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

func TestIsEndpointAllowed(t *testing.T) {
	endpoints := []domain.ResolvedEndpoint{
		{Method: "POST", URL: "https://api.personio.de/v2/auth/token"},
		{Method: "GET", URL: "https://api.personio.de/v2/persons/{personId}/employments"},
	}
	check := func(method string, rawURL string) endpointCheck {
		target, err := url.Parse(rawURL)
		require.NoError(t, err)

		return isEndpointAllowed(endpoints, target, method)
	}
	allowed := func(method string, rawURL string) bool {
		return check(method, rawURL).allowed
	}

	t.Run("allows a declared host+method+path", func(t *testing.T) {
		assert.True(t, allowed("POST", "https://api.personio.de/v2/auth/token"))
	})

	t.Run("allows a value in a path parameter", func(t *testing.T) {
		assert.True(t, allowed("GET", "https://api.personio.de/v2/persons/42/employments?limit=10"))
	})

	t.Run("denies an undeclared path on a declared host", func(t *testing.T) {
		assert.ErrorContains(t, check("GET", "https://api.personio.de/v2/persons").err, "path /v2/persons does not match")
		assert.False(t, allowed("POST", "https://api.personio.de/v2/auth/token/extra"))
	})

	t.Run("denies a path parameter value that leaves its segment", func(t *testing.T) {
		assert.False(t, allowed("GET", "https://api.personio.de/v2/persons//employments"))
		assert.False(t, allowed("GET", "https://api.personio.de/v2/persons/../employments"))
		assert.False(t, allowed("GET", "https://api.personio.de/v2/persons/42%2Fx/employments"))
		assert.False(t, allowed("GET", "https://api.personio.de/v2/persons/..;/employments"))
		assert.False(t, allowed("GET", `https://api.personio.de/v2/persons/..\employments`))
	})

	t.Run("allows an id with unreserved characters, @ and :", func(t *testing.T) {
		assert.True(t, allowed("GET", "https://api.personio.de/v2/persons/jane.doe@example.com/employments"))
		assert.True(t, allowed("GET", "https://api.personio.de/v2/persons/arn:aws:iam::42:user~x/employments"))
	})

	t.Run("treats an empty path as the root path", func(t *testing.T) {
		rootEndpoints := []domain.ResolvedEndpoint{
			{Method: "POST", URL: "https://iam.amazonaws.com"},
			{Method: "POST", URL: "https://sts.amazonaws.com/"},
		}
		for _, rawURL := range []string{"https://iam.amazonaws.com/", "https://sts.amazonaws.com"} {
			target, err := url.Parse(rawURL)
			require.NoError(t, err)

			assert.True(t, isEndpointAllowed(rootEndpoints, target, "POST").allowed, rawURL)
		}
	})

	t.Run("denies an undeclared host", func(t *testing.T) {
		assert.ErrorContains(t, check("POST", "https://evil.personio.de/v2/auth/token").err, "host evil.personio.de does not match")
	})

	t.Run("denies a mismatched method", func(t *testing.T) {
		assert.ErrorContains(t, check("DELETE", "https://api.personio.de/v2/auth/token").err, "method DELETE does not match")
	})

	t.Run("fails closed on empty endpoints", func(t *testing.T) {
		target, err := url.Parse("https://api.personio.de/v2/auth/token")
		require.NoError(t, err)

		assert.False(t, isEndpointAllowed(nil, target, "POST").allowed)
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
	rt := NewConnectorRuntime(testutil.NewTestLogger(), nil)
	rt.httpClient = srv.Client()

	response := rt.send(context.Background(), egressRequest{URL: srv.URL}, http.MethodGet, "127.0.0.1")

	assert.Equal(t, http.StatusFound, response.Status)
	assert.False(t, followed)
}
