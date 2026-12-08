package domain

import (
	"log/slog"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// sourceManifest is a source manifest as the connector SDK builds it: empty actions and entitlements.
const sourceManifest = `{
	"type": "source",
	"name": "Personio",
	"description": "Personio source connector",
	"config": [{"name": "PERSONIO_CLIENT_ID", "description": "Client id", "required": true}],
	"allowedDomains": ["api.personio.de"],
	"actions": {},
	"entitlements": {},
	"identities": {
		"employee": {
			"list": {
				"description": "Lists employees",
				"endpoints": [{"method": "GET", "url": "https://api.personio.de/v2/persons", "description": "List persons"}],
				"config": []
			}
		}
	}
}`

func TestNewConnectorSpec_AcceptsSourceConnector(t *testing.T) {
	t.Setenv("PERSONIO_CLIENT_ID", "client-1")

	spec, err := NewConnectorSpec([]byte(sourceManifest))
	require.NoError(t, err)

	assert.Equal(t, SourceConnector, spec.Type)
	assert.True(t, spec.SupportsAction(IdentityKind, "employee", "list"))

	listKey := OperationKey(IdentityKind, "employee", "list")
	assert.Equal(t, []ResolvedEndpoint{{Method: "GET", URL: "https://api.personio.de/v2/persons"}}, spec.ResolveEndpoints(slog.Default())[listKey])
	assert.Equal(t, map[string]string{"PERSONIO_CLIENT_ID": "client-1"}, spec.ScopedConfigs()[listKey])
}

func TestNewConnectorSpec_RejectsUnknownType(t *testing.T) {
	for _, connectorType := range []string{`""`, `"pipe"`} {
		manifest := strings.Replace(sourceManifest, `"type": "source"`, `"type": `+connectorType, 1)

		_, err := NewConnectorSpec([]byte(manifest))
		assert.Error(t, err, "type %s", connectorType)
	}
}
