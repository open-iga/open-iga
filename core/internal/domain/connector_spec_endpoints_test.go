package domain

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func endpoint(method, url string) Endpoint { return Endpoint{Method: method, URL: url} }

func specWith(actions map[string]AccountActions, ents map[string]UserEntitlements) *ConnectorSpec {
	return &ConnectorSpec{Actions: actions, Entitlements: ents}
}

func TestResolveOperation_EndpointsAndScoping(t *testing.T) {
	required := true
	spec := &ConnectorSpec{
		Config: []Config{{Name: "AWS_REGION", Required: &required}},
		Actions: map[string]AccountActions{
			"iam-user": {Create: &Operation{
				Config: []Config{{Name: "AWS_USER_MANAGEMENT_ROLE", Required: &required}},
				Endpoints: []Endpoint{
					endpoint("post", "https://sts.{{AWS_REGION}}.amazonaws.com/"),
					endpoint("POST", "https://iam.amazonaws.com/"),
				},
			}},
		},
		Entitlements: map[string]UserEntitlements{
			"iam-user-group": {Grant: &Operation{
				Config: []Config{{Name: "AWS_ENTITLEMENT_ROLE", Required: &required}},
				Endpoints: []Endpoint{
					endpoint("POST", "https://sts.{{AWS_REGION}}.amazonaws.com/"),
				},
			}},
		},
	}

	t.Run("resolves different endpoints and config per tenant", func(t *testing.T) {
		t.Setenv("AWS_REGION__PROD_1", "us-east-1")
		t.Setenv("AWS_USER_MANAGEMENT_ROLE__PROD_1", "arn:prod-user")
		t.Setenv("AWS_REGION__EU_WEST", "eu-west-1")
		t.Setenv("AWS_USER_MANAGEMENT_ROLE__EU_WEST", "arn:eu-user")

		prodConfig, prodEndpoints, err := spec.ResolveOperation(AccountActionKind, "iam-user", "create", "prod-1")
		require.NoError(t, err)
		assert.Equal(t, map[string]string{
			"AWS_REGION":               "us-east-1",
			"AWS_USER_MANAGEMENT_ROLE": "arn:prod-user",
		}, prodConfig)
		assert.Equal(t, []ResolvedEndpoint{
			{Method: "POST", URL: "https://sts.us-east-1.amazonaws.com/"},
			{Method: "POST", URL: "https://iam.amazonaws.com/"},
		}, prodEndpoints)

		euConfig, euEndpoints, err := spec.ResolveOperation(AccountActionKind, "iam-user", "create", "eu-west")
		require.NoError(t, err)
		assert.Equal(t, map[string]string{
			"AWS_REGION":               "eu-west-1",
			"AWS_USER_MANAGEMENT_ROLE": "arn:eu-user",
		}, euConfig)
		assert.Equal(t, []ResolvedEndpoint{
			{Method: "POST", URL: "https://sts.eu-west-1.amazonaws.com/"},
			{Method: "POST", URL: "https://iam.amazonaws.com/"},
		}, euEndpoints)
	})

	t.Run("fails when an operation is not declared", func(t *testing.T) {
		_, _, err := spec.ResolveOperation(AccountActionKind, "iam-user", "list", "prod-1")
		require.Error(t, err)
		assert.ErrorContains(t, err, "declares no operation account-action.iam-user.list")
	})

	t.Run("fails when an endpoint template var is missing or empty", func(t *testing.T) {
		optional := false
		epSpec := &ConnectorSpec{
			Config: []Config{{Name: "ENDPOINT_HOST", Required: &optional}},
			Actions: map[string]AccountActions{
				"iam-user": {Read: &Operation{
					Endpoints: []Endpoint{endpoint("GET", "https://{{ENDPOINT_HOST}}/users")},
				}},
			},
		}
		t.Setenv("ENDPOINT_HOST__TENANT_A", "")

		_, _, err := epSpec.ResolveOperation(AccountActionKind, "iam-user", "read", "tenant-a")
		require.Error(t, err)
		assert.ErrorIs(t, err, ErrMissingRequiredEnvVars)
		assert.ErrorContains(t, err, "ENDPOINT_HOST__TENANT_A is empty")
	})

	t.Run("OperationKey separates the same resource and operation under both kinds", func(t *testing.T) {
		assert.NotEqual(t, OperationKey(AccountActionKind, "iam", "read"), OperationKey(EntitlementKind, "iam", "read"))
	})
}

func TestResolveOperation_ConfigScoping(t *testing.T) {
	required := true
	optional := false
	spec := &ConnectorSpec{
		Config: []Config{{Name: "AWS_REGION", Required: &required}},
		Actions: map[string]AccountActions{
			"iam-user": {Create: &Operation{
				Config: []Config{
					{Name: "AWS_USER_MANAGEMENT_ROLE", Required: &required},
					{Name: "OPTIONAL_FLAG", Required: &optional},
				},
			}},
		},
		Entitlements: map[string]UserEntitlements{
			"iam-user-group": {Grant: &Operation{Config: []Config{{Name: "AWS_ENTITLEMENT_ROLE", Required: &required}}}},
		},
	}

	t.Run("each operation gets module config plus only its own config", func(t *testing.T) {
		t.Setenv("AWS_REGION", "us-east-1")
		t.Setenv("AWS_USER_MANAGEMENT_ROLE", "arn:user")
		t.Setenv("AWS_ENTITLEMENT_ROLE", "arn:ent")

		createConfig, _, err := spec.ResolveOperation(AccountActionKind, "iam-user", "create", "")
		require.NoError(t, err)
		assert.Equal(t, map[string]string{
			"AWS_REGION":               "us-east-1",
			"AWS_USER_MANAGEMENT_ROLE": "arn:user",
		}, createConfig)

		grantConfig, _, err := spec.ResolveOperation(EntitlementKind, "iam-user-group", "grant", "")
		require.NoError(t, err)
		assert.Equal(t, map[string]string{
			"AWS_REGION":           "us-east-1",
			"AWS_ENTITLEMENT_ROLE": "arn:ent",
		}, grantConfig)
	})

	t.Run("omits optional keys absent from the environment", func(t *testing.T) {
		t.Setenv("AWS_REGION", "us-east-1")
		t.Setenv("AWS_USER_MANAGEMENT_ROLE", "arn:user")

		config, _, err := spec.ResolveOperation(AccountActionKind, "iam-user", "create", "")
		require.NoError(t, err)
		assert.Equal(t, map[string]string{
			"AWS_REGION":               "us-east-1",
			"AWS_USER_MANAGEMENT_ROLE": "arn:user",
		}, config)
	})
}

func TestListActionIsOptionalButScoped(t *testing.T) {
	required := true
	list := &Operation{Config: []Config{{Name: "AWS_USER_MANAGEMENT_ROLE", Required: &required}}}

	t.Run("a declared list operation is scoped like any other", func(t *testing.T) {
		t.Setenv("AWS_USER_MANAGEMENT_ROLE", "arn:user")
		spec := specWith(map[string]AccountActions{"iam-user": {List: list}}, nil)

		assert.True(t, spec.SupportsAction(AccountActionKind, "iam-user", "list"))
		config, _, err := spec.ResolveOperation(AccountActionKind, "iam-user", "list", "")
		require.NoError(t, err)
		assert.Equal(t, map[string]string{"AWS_USER_MANAGEMENT_ROLE": "arn:user"}, config)
	})

	t.Run("a spec without list still has no list operation", func(t *testing.T) {
		spec := specWith(map[string]AccountActions{"iam-user": {Create: list}}, nil)

		assert.False(t, spec.SupportsAction(AccountActionKind, "iam-user", "list"))
		_, _, err := spec.ResolveOperation(AccountActionKind, "iam-user", "list", "")
		require.Error(t, err)
		assert.ErrorContains(t, err, "declares no operation account-action.iam-user.list")
	})
}

func TestValidateRejectsInvalidEndpointPlaceholders(t *testing.T) {
	required := true
	testCases := []struct {
		name string
		url  string
	}{
		{name: "hyphenated name", url: "https://{{BASE-URL}}/v1"},
		{name: "extra leading brace", url: "https://example.com/{{{BASE_URL}}/v1"},
		{name: "extra trailing brace", url: "https://example.com/{{BASE_URL}}}/v1"},
		{name: "unclosed placeholder", url: "https://example.com/{{BASE_URL/v1"},
		{name: "unmatched closing braces", url: "https://example.com/BASE_URL}}/v1"},
		{name: "empty placeholder", url: "https://example.com/{{}}/v1"},
		{name: "non-breaking space", url: "https://example.com/{{\u00a0BASE_URL}}/v1"},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			op := &Operation{
				Description: "read user",
				Config:      []Config{},
				Endpoints:   []Endpoint{endpoint("GET", testCase.url)},
			}
			spec := &ConnectorSpec{
				Type:           SourceConnector,
				Name:           "test",
				Description:    "test connector",
				Config:         []Config{{Name: "BASE_URL", Description: "base url", Required: &required}},
				AllowedDomains: []string{"example.com"},
				Identities:     map[string]IdentityOperations{"employee": {List: op}},
			}

			err := spec.Validate()
			require.Error(t, err)
			assert.ErrorContains(t, err, "invalid placeholder")
		})
	}
}
