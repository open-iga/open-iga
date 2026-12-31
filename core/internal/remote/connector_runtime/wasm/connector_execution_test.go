package wasm

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/open-iga/core/internal/domain"
	"github.com/open-iga/core/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// compileRealConnector loads testdata/connector.wasm (built via connector-sdk) into the runtime
// and returns it with the connector's url and hash. It skips until the fixture is added.
func compileRealConnector(t *testing.T) (rt *ConnectorRuntime, url string, hash string) {
	t.Helper()
	body, err := os.ReadFile("testdata/connector.wasm")
	if err != nil {
		t.Skip("add testdata/connector.wasm (built via connector-sdk) to run this case")
	}
	rt, url = tlsServe(t, body)
	hash = sha256Hex(body)

	spec, err := rt.ValidateConnectorByURL(context.Background(), url, hash)
	require.NoError(t, err)
	rt.CompileConnector(context.Background(), url, hash, spec)
	return rt, url, hash
}

func awsInvocation(operation string, input string) domain.ConnectorInvocation {
	return domain.ConnectorInvocation{
		Kind:            domain.AccountActionKind,
		ManagedResource: "iam-user",
		Type:            operation,
		Input:           json.RawMessage(input),
	}
}

func TestConnectorRuntime_Execute_ReportsConnectorFailures(t *testing.T) {
	t.Setenv("AWS_REGION", "")
	rt, url, hash := compileRealConnector(t)

	t.Run("returns the connector's message when its config is missing", func(t *testing.T) {
		_, err := rt.Execute(context.Background(), url, hash,
			awsInvocation("read", `{"tenant":{"id":"000000000000"},"accountId":"arn:aws:iam::000000000000:user/ada"}`))

		require.Error(t, err)
		assert.ErrorContains(t, err, "connector dispatch failed")
		assert.ErrorContains(t, err, "is required but missing from the Host config")
		assert.NotContains(t, err.Error(), `{"error"`, "the message should not be raw JSON")
	})

	t.Run("returns the connector's message when the input does not match its schema", func(t *testing.T) {
		_, err := rt.Execute(context.Background(), url, hash, awsInvocation("read", `{"tenant":{"id":"000000000000"},"id":"old-field"}`))

		require.Error(t, err)
		assert.ErrorContains(t, err, "Host input validation error")
		assert.ErrorContains(t, err, "accountId")
	})

	t.Run("rejects an operation the connector does not declare", func(t *testing.T) {
		_, err := rt.Execute(context.Background(), url, hash, awsInvocation("list", `{"tenant":{"id":"000000000000"}}`))

		assert.ErrorContains(t, err, "declares no operation")
	})
}

func TestConnectorRuntime_LocalConnectorFromNewRuntime(t *testing.T) {
	wasmData, err := os.ReadFile("../../../cli/testdata/connector/.open-iga/Test.wasm")
	if err != nil {
		t.Skip("run `task generate:test-connector` to run this case")
	}

	writeTempConnector := func(t *testing.T, data []byte) string {
		t.Helper()
		path := filepath.Join(t.TempDir(), "test.wasm")
		require.NoError(t, os.WriteFile(path, data, 0o600))

		return path
	}

	t.Run("compiles and executes from an absolute local path in a new runtime", func(t *testing.T) {
		t.Setenv("TEST_EMAIL_DOMAIN", "example.com")
		path := writeTempConnector(t, wasmData)

		firstRuntime := NewConnectorRuntime(testutil.NewTestLogger(), nil)
		spec, _, hash, err := firstRuntime.ValidateLocalConnector(context.Background(), path, wasmData)
		require.NoError(t, err)

		secondRuntime := NewConnectorRuntime(testutil.NewTestLogger(), &recordingEmailSender{})
		t.Cleanup(func() { _ = secondRuntime.Close(context.Background()) })

		secondRuntime.CompileConnector(context.Background(), path, hash, spec)
		out, err := secondRuntime.Execute(context.Background(), path, hash, domain.ConnectorInvocation{
			Kind:            domain.IdentityKind,
			ManagedResource: "person",
			Type:            "list",
			Input:           json.RawMessage(`{"tenant":{"id":"acme"}}`),
			EmailRecipient:  "ada@example.com",
		})

		require.NoError(t, err)
		assert.Contains(t, string(out), "ada@example.com")
	})

	t.Run("fails when the local file changed after it was added", func(t *testing.T) {
		path := writeTempConnector(t, wasmData)
		firstRuntime := NewConnectorRuntime(testutil.NewTestLogger(), nil)
		spec, _, originalHash, err := firstRuntime.ValidateLocalConnector(context.Background(), path, wasmData)
		require.NoError(t, err)

		changed := append(append([]byte(nil), wasmData...), 0x00)
		require.NoError(t, os.WriteFile(path, changed, 0o600))

		secondRuntime := NewConnectorRuntime(testutil.NewTestLogger(), nil)
		t.Cleanup(func() { _ = secondRuntime.Close(context.Background()) })

		secondRuntime.CompileConnector(context.Background(), path, originalHash, spec)
		_, err = secondRuntime.Execute(context.Background(), path, originalHash, domain.ConnectorInvocation{
			Kind:            domain.IdentityKind,
			ManagedResource: "person",
			Type:            "list",
			Input:           json.RawMessage(`{"tenant":{"id":"acme"}}`),
		})

		require.Error(t, err)
		assert.ErrorContains(t, err, path)
		assert.ErrorContains(t, err, "changed after it was added")
		assert.NotContains(t, err.Error(), sha256Hex(changed))
	})

	t.Run("fails when the local file was moved or deleted", func(t *testing.T) {
		path := writeTempConnector(t, wasmData)
		firstRuntime := NewConnectorRuntime(testutil.NewTestLogger(), nil)
		spec, _, originalHash, err := firstRuntime.ValidateLocalConnector(context.Background(), path, wasmData)
		require.NoError(t, err)

		require.NoError(t, os.Remove(path))

		secondRuntime := NewConnectorRuntime(testutil.NewTestLogger(), nil)
		t.Cleanup(func() { _ = secondRuntime.Close(context.Background()) })

		secondRuntime.CompileConnector(context.Background(), path, originalHash, spec)
		_, err = secondRuntime.Execute(context.Background(), path, originalHash, domain.ConnectorInvocation{
			Kind:            domain.IdentityKind,
			ManagedResource: "person",
			Type:            "list",
			Input:           json.RawMessage(`{"tenant":{"id":"acme"}}`),
		})

		require.Error(t, err)
		assert.ErrorContains(t, err, path)
		assert.ErrorContains(t, err, "moved or deleted")
	})

	t.Run("shares one compile across concurrent tenants with distinct scoped env vars", func(t *testing.T) {
		t.Setenv("TEST_EMAIL_DOMAIN__ACME_PROD", "prod.example.com")
		t.Setenv("TEST_EMAIL_DOMAIN__ACME_STAGING", "staging.example.com")
		path := writeTempConnector(t, wasmData)

		rt := NewConnectorRuntime(testutil.NewTestLogger(), &recordingEmailSender{})
		t.Cleanup(func() { _ = rt.Close(context.Background()) })

		spec, _, hash, err := rt.ValidateLocalConnector(context.Background(), path, wasmData)
		require.NoError(t, err)
		rt.CompileConnector(context.Background(), path, hash, spec)

		var wg sync.WaitGroup
		var prodOut, stagingOut []byte
		var prodErr, stagingErr error

		wg.Add(2)
		go func() {
			defer wg.Done()
			prodOut, prodErr = rt.Execute(context.Background(), path, hash, domain.ConnectorInvocation{
				Kind:             domain.IdentityKind,
				ManagedResource:  "person",
				Type:             "list",
				Input:            json.RawMessage(`{"tenant":{"id":"acme-prod"}}`),
				TenantExternalId: "acme-prod",
			})
		}()
		go func() {
			defer wg.Done()
			stagingOut, stagingErr = rt.Execute(context.Background(), path, hash, domain.ConnectorInvocation{
				Kind:             domain.IdentityKind,
				ManagedResource:  "person",
				Type:             "list",
				Input:            json.RawMessage(`{"tenant":{"id":"acme-staging"}}`),
				TenantExternalId: "acme-staging",
			})
		}()
		wg.Wait()

		require.NoError(t, prodErr)
		require.NoError(t, stagingErr)
		assert.Contains(t, string(prodOut), "ada@prod.example.com")
		assert.Contains(t, string(stagingOut), "ada@staging.example.com")
	})

	t.Run("fails before instantiating WASM when tenant config is missing", func(t *testing.T) {
		t.Setenv("TEST_EMAIL_DOMAIN", "shared.example.com")
		t.Setenv("TEST_EMAIL_DOMAIN__BROKEN_TENANT", "")
		path := writeTempConnector(t, wasmData)

		rt := NewConnectorRuntime(testutil.NewTestLogger(), nil)
		t.Cleanup(func() { _ = rt.Close(context.Background()) })

		spec, _, hash, err := rt.ValidateLocalConnector(context.Background(), path, wasmData)
		require.NoError(t, err)
		rt.CompileConnector(context.Background(), path, hash, spec)

		_, err = rt.Execute(context.Background(), path, hash, domain.ConnectorInvocation{
			Kind:             domain.IdentityKind,
			ManagedResource:  "person",
			Type:             "list",
			Input:            json.RawMessage(`{"tenant":{"id":"broken-tenant"}}`),
			TenantExternalId: "broken-tenant",
		})

		require.Error(t, err)
		assert.ErrorIs(t, err, domain.ErrMissingRequiredEnvVars)
		assert.ErrorContains(t, err, "TEST_EMAIL_DOMAIN__BROKEN_TENANT is empty")
	})
}
