package domain

import (
	"encoding/json"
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

	config, endpoints, err := spec.ResolveOperation(IdentityKind, "employee", "list", "")
	require.NoError(t, err)
	assert.Equal(t, []ResolvedEndpoint{{Method: "GET", URL: "https://api.personio.de/v2/persons"}}, endpoints)
	assert.Equal(t, map[string]string{"PERSONIO_CLIENT_ID": "client-1"}, config)
}

func TestNewConnectorSpec_RejectsUnknownType(t *testing.T) {
	for _, connectorType := range []string{`""`, `"pipe"`} {
		manifest := strings.Replace(sourceManifest, `"type": "source"`, `"type": `+connectorType, 1)

		_, err := NewConnectorSpec([]byte(manifest))
		assert.Error(t, err, "type %s", connectorType)
	}
}

func TestNewConnectorSpec_RejectsResourceWithSlash(t *testing.T) {
	manifest := strings.Replace(sourceManifest, `"employee": {`, `"employee/person": {`, 1)

	_, err := NewConnectorSpec([]byte(manifest))
	assert.ErrorContains(t, err, `resource "employee/person" has a /`)
}

func TestNewConnectorSpec_AcceptsSourceConnectorWithoutSinkSections(t *testing.T) {
	manifest := strings.Replace(sourceManifest, `"actions": {},
	"entitlements": {},`, ``, 1)

	spec, err := NewConnectorSpec([]byte(manifest))
	require.NoError(t, err)
	assert.Nil(t, spec.Actions)
	assert.Nil(t, spec.Entitlements)

	// The API leaves out the sink sections instead of sending null.
	body, err := json.Marshal(spec)
	require.NoError(t, err)
	assert.NotContains(t, string(body), `"actions"`)
	assert.NotContains(t, string(body), `"entitlements"`)
}

func TestNewConnectorSpec_ChecksSectionsAgainstTheType(t *testing.T) {
	sinkManifest := strings.Replace(sourceManifest, `"type": "source"`, `"type": "sink"`, 1)
	tests := []struct {
		name     string
		manifest string
		expected string
	}{
		{
			"source with account actions",
			strings.Replace(sourceManifest, `"actions": {}`, `"actions": {"user": {}}`, 1),
			"a source connector cannot declare account actions or entitlements",
		},
		{
			"source without identities",
			strings.Replace(sourceManifest, `"identities": {`, `"unused": {`, 1),
			"a source connector must declare identities",
		},
		{"sink with identities", sinkManifest, "a sink connector cannot declare identities"},
		{"sink without account actions", strings.Replace(sinkManifest, `"identities": {`, `"unused": {`, 1), "a sink connector must declare account actions"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := NewConnectorSpec([]byte(test.manifest))
			assert.ErrorContains(t, err, test.expected)
		})
	}
}

func TestNewConnectorSpec_KeepsConfigDefaultForTheAPI(t *testing.T) {
	manifest := strings.Replace(sourceManifest, `"config": []`,
		`"config": [{"name": "PERSONIO_PAGE_SIZE", "description": "Page size", "required": false, "default": "50"}]`, 1)

	spec, err := NewConnectorSpec([]byte(manifest))
	require.NoError(t, err)

	body, err := json.Marshal(spec)
	require.NoError(t, err)
	assert.Contains(t, string(body), `"default":"50"`)
	assert.Equal(t, 1, strings.Count(string(body), `"default"`), "a config without a default has no default key")
}
