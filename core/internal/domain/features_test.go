package domain

import (
	"encoding/json"
	"maps"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	onlyDrift   = Features{FeatureIdentityDrift: true}
	allFeatures = Features{FeatureIdentityDrift: true, FeatureDiscovery: true, FeatureWrite: true}
)

func buildOperation(configName string) *Operation {
	required := true

	return &Operation{
		Description: "operation",
		Endpoints:   []Endpoint{{Method: "GET", URL: "https://api.example.com/", Description: "endpoint"}},
		Config:      []Config{{Name: configName, Description: "config", Required: &required}},
	}
}

func buildFullSink() *ConnectorSpec {
	required := true

	return &ConnectorSpec{
		Type: SinkConnector, Name: "AWS", Description: "AWS connector", AllowedDomains: []string{"api.example.com"},
		Config: []Config{{Name: "REGION", Description: "region", Required: &required}},
		Actions: map[string]AccountActions{"user": {
			Create: buildOperation("WRITE_ROLE"), Enable: buildOperation("WRITE_ROLE"), Disable: buildOperation("WRITE_ROLE"),
			Delete: buildOperation("WRITE_ROLE"), Read: buildOperation("WRITE_ROLE"), List: buildOperation("LIST_ROLE"),
		}},
		Entitlements: map[string]UserEntitlements{"group": {
			Discover: buildOperation("DISCOVER_ROLE"), Grant: buildOperation("WRITE_ROLE"),
			Revoke: buildOperation("WRITE_ROLE"), Read: buildOperation("WRITE_ROLE"),
		}},
	}
}

func parseSpec(t *testing.T, spec *ConnectorSpec, features Features) (*ConnectorSpec, error) {
	t.Helper()
	manifest, err := json.Marshal(spec)
	require.NoError(t, err)

	return newConnectorSpecWithFeatures(manifest, features)
}

func listOperationKeys(spec *ConnectorSpec) []string {
	keys := []string{}
	for _, operation := range spec.ListOperations() {
		keys = append(keys, OperationKey(operation.Kind, operation.Resource, operation.Action))
	}

	return keys
}

func TestConnectorSpec_KeepsOnlyEnabledOperations(t *testing.T) {
	t.Run("identity drift keeps only list and needs only its config", func(t *testing.T) {
		spec, err := parseSpec(t, buildFullSink(), onlyDrift)
		require.NoError(t, err)

		assert.Equal(t, []string{"account-action.user.list"}, listOperationKeys(spec))
		assert.Equal(t, []string{"REGION", "LIST_ROLE"}, spec.getRequiredConfigNames())
		_, _, err = spec.ResolveOperation(AccountActionKind, "user", "create", "")
		require.ErrorContains(t, err, "declares no operation account-action.user.create")

		saved, err := json.Marshal(spec)
		require.NoError(t, err)
		assert.NotContains(t, string(saved), `"create"`)
		assert.NotContains(t, string(saved), `"entitlements"`)
	})

	t.Run("ignores a disabled operation that is not valid", func(t *testing.T) {
		sink := buildFullSink()
		sink.Actions["user"].Create.Endpoints[0].URL = "https://{{UNDECLARED}}/"
		_, err := parseSpec(t, sink, onlyDrift)
		require.NoError(t, err)

		_, err = parseSpec(t, sink, allFeatures)
		assert.ErrorContains(t, err, "UNDECLARED")
	})

	t.Run("all features keep all operations", func(t *testing.T) {
		spec, err := parseSpec(t, buildFullSink(), allFeatures)
		require.NoError(t, err)
		assert.Len(t, spec.ListOperations(), 10)
	})
}

func TestConnectorSpec_RequiresEnabledOperations(t *testing.T) {
	listOnly := buildFullSink()
	listOnly.Actions = map[string]AccountActions{"user": {List: buildOperation("LIST_ROLE")}}
	listOnly.Entitlements = nil

	secondWithoutList := buildFullSink()
	secondWithoutList.Actions["robot"] = AccountActions{Create: buildOperation("WRITE_ROLE")}

	invalidList := buildFullSink()
	invalidList.Actions["user"].List.Endpoints[0].URL = "not a url"

	tests := []struct {
		name     string
		spec     *ConnectorSpec
		features Features
		expected string
	}{
		{"list-only sink with identity drift", listOnly, onlyDrift, ""},
		{"list-only sink with drift and discovery", listOnly, Features{FeatureIdentityDrift: true, FeatureDiscovery: true}, "a sink connector must declare entitlements"},
		{"list-only sink with all features", listOnly, allFeatures, "operation account-action.user.create is required"},
		{"list-only sink with all features, entitlements", listOnly, allFeatures, "a sink connector must declare entitlements"},
		{"a resource without list", secondWithoutList, onlyDrift, "operation account-action.robot.list is required"},
		{"a list that is not valid", invalidList, onlyDrift, "list"},
		{"sink with only discovery", buildFullSink(), Features{FeatureDiscovery: true}, ""},
		{"sink with no feature", buildFullSink(), Features{}, "no enabled feature uses a sink connector"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := parseSpec(t, test.spec, test.features)
			if test.expected == "" {
				require.NoError(t, err)

				return
			}

			assert.ErrorContains(t, err, test.expected)
		})
	}
}

func TestNewUnrestrictedConnectorSpec_KeepsDeclaredAndRequiresNone(t *testing.T) {
	sink := buildFullSink()
	sink.Actions = map[string]AccountActions{"user": {Create: buildOperation("WRITE_ROLE")}}
	sink.Entitlements = nil
	manifest, err := json.Marshal(sink)
	require.NoError(t, err)

	spec, err := NewUnrestrictedConnectorSpec(manifest)
	require.NoError(t, err)
	assert.Equal(t, []string{"account-action.user.create"}, listOperationKeys(spec))
}

func TestOperationFeatures_CoverEveryOperation(t *testing.T) {
	for kind, builders := range operationBuilders {
		assert.ElementsMatch(t, slices.Collect(maps.Keys(builders)), slices.Collect(maps.Keys(operationFeatures[kind])), kind)
	}
}

func TestListWorkflowTypes_FollowsTheFeatures(t *testing.T) {
	assert.ElementsMatch(t, []WorkflowType{WorkflowTypeIdentityDrift, WorkflowTypeIdentitySync, WorkflowTypeAccountDiscovery},
		slices.Collect(maps.Keys(listWorkflowTypesOf(onlyDrift))))
	assert.Contains(t, listWorkflowTypesOf(allFeatures), WorkflowTypeDiscovery)
}
