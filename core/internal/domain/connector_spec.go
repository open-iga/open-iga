package domain

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"os"
	"regexp"
	"slices"
	"strings"

	validation "github.com/go-ozzo/ozzo-validation"

	"github.com/open-iga/core/internal/common"
)

var templateUrl = regexp.MustCompile(`^https?://[\w.\-{}]+(/.*)?$`)

type Config struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Required    *bool  `json:"required"` // pointer is used as nil is the default value unlike
	// Default is the value the connector uses when the env var is not set.
	Default *string `json:"default,omitempty"`
}

func (c Config) Validate() error {
	return validation.ValidateStruct(
		&c,
		validation.Field(&c.Name, validation.Required, validation.By(notAppEnvKey)),
		validation.Field(&c.Description, validation.Required),
		validation.Field(&c.Required, validation.NotNil),
		validation.Field(&c.Default, validation.By(c.checkNoRequiredDefault)),
	)
}

// checkNoRequiredDefault rejects a default on a required config: open-iga needs the env value itself, for example for endpoints.
func (c Config) checkNoRequiredDefault(any) error {
	if c.Required != nil && *c.Required && c.Default != nil {
		return errors.New("a required config cannot have a default")
	}

	return nil
}

// notAppEnvKey keeps connector config separate from the application's own env vars.
func notAppEnvKey(value any) error {
	if name, _ := value.(string); common.IsAppEnvKey(name) {
		return fmt.Errorf("%q is reserved for the application config", name)
	}
	return nil
}

type Endpoint struct {
	Method      string `json:"method"`
	URL         string `json:"url"`
	Description string `json:"description"`
}

func (e Endpoint) Validate() error {
	return validation.ValidateStruct(
		&e,
		validation.Field(&e.Method, validation.Required,
			validation.In("GET", "POST", "PUT", "DELETE", "PATCH", "HEAD", "get", "post", "put", "delete", "patch", "head")),
		validation.Field(&e.URL, validation.Required, validation.Match(templateUrl)),
		validation.Field(&e.Description, validation.Required),
	)
}

type Operation struct {
	Endpoints   []Endpoint `json:"endpoints"`
	Description string     `json:"description"`
	Config      []Config   `json:"config"`
}

func (o Operation) Validate() error {
	return validation.ValidateStruct(
		&o,
		validation.Field(&o.Endpoints, validation.Required, validation.Each()),
		validation.Field(&o.Description, validation.Required),
		// An operation without its own config has an empty list.
		validation.Field(&o.Config, validation.NotNil, validation.Each()),
	)
}

// DeclaredOperation is an operation with the kind, resource and action that identify it.
type DeclaredOperation struct {
	Kind     ConnectorKind `json:"kind"`
	Resource string        `json:"resource"`
	Action   string        `json:"action"`
	Operation
}

type AccountActions struct {
	Create  *Operation `json:"create"`
	Enable  *Operation `json:"enable"`
	Disable *Operation `json:"disable"`
	Delete  *Operation `json:"delete"`
	Read    *Operation `json:"read"`
	// List is optional: connectors without it cannot be backfilled.
	List *Operation `json:"list"`
}

func (a AccountActions) Validate() error {
	return validation.ValidateStruct(
		&a,
		validation.Field(&a.Create, validation.Required),
		validation.Field(&a.Enable, validation.Required),
		validation.Field(&a.Disable, validation.Required),
		validation.Field(&a.Delete, validation.Required),
		validation.Field(&a.Read, validation.Required),
	)
}

type UserEntitlements struct {
	Discover *Operation `json:"discover"`
	Grant    *Operation `json:"grant"`
	Revoke   *Operation `json:"revoke"`
	Read     *Operation `json:"read"`
}

func (e UserEntitlements) Validate() error {
	return validation.ValidateStruct(
		&e,
		validation.Field(&e.Discover, validation.Required),
		validation.Field(&e.Grant, validation.Required),
		validation.Field(&e.Revoke, validation.Required),
		validation.Field(&e.Read, validation.Required),
	)
}

// IdentityOperations are the operations of a source connector on one resource.
type IdentityOperations struct {
	List *Operation `json:"list"`
}

func (i IdentityOperations) Validate() error {
	return validation.ValidateStruct(&i, validation.Field(&i.List, validation.Required))
}

// ConnectorType is the role of a connector: a source is a system of record the core reads identities
// from, a sink is a system the core provisions accounts and entitlements into.
type ConnectorType string

const (
	SourceConnector ConnectorType = "source"
	SinkConnector   ConnectorType = "sink"
)

// ConnectorSpec is the manifest the connector SDK builds. A source declares only identities and a sink
// only actions and entitlements.
type ConnectorSpec struct {
	Type           ConnectorType                 `json:"type"`
	Name           string                        `json:"name"`
	Description    string                        `json:"description"`
	Config         []Config                      `json:"config"`
	AllowedDomains []string                      `json:"allowedDomains"`
	Actions        map[string]AccountActions     `json:"actions,omitempty"`
	Entitlements   map[string]UserEntitlements   `json:"entitlements,omitempty"`
	Identities     map[string]IdentityOperations `json:"identities,omitempty"`
}

func (c *ConnectorSpec) Validate() error {
	structErr := validation.ValidateStruct(
		c,
		validation.Field(&c.Type, validation.Required, validation.In(SourceConnector, SinkConnector)),
		validation.Field(&c.Name, validation.Required),
		validation.Field(&c.Description, validation.Required),
		validation.Field(&c.Config, validation.Required, validation.Each()),
		validation.Field(&c.AllowedDomains, validation.Required, validation.Each(validation.Required)),
		validation.Field(&c.Actions, validation.Each()),
		validation.Field(&c.Entitlements, validation.Each()),
		validation.Field(&c.Identities, validation.Each()),
	)

	return errors.Join(structErr, c.validateOperationSections(), c.validateResourceNames())
}

// validateResourceNames rejects a resource name with a "/": the workflow engine joins step names with "/".
func (c *ConnectorSpec) validateResourceNames() error {
	var errs []error
	for _, resource := range slices.Concat(slices.Collect(maps.Keys(c.Actions)), slices.Collect(maps.Keys(c.Entitlements)), slices.Collect(maps.Keys(c.Identities))) {
		errs = append(errs, errorIf(strings.Contains(resource, "/"), fmt.Sprintf("resource %q has a /", resource)))
	}

	return errors.Join(errs...)
}

// validateOperationSections checks that a connector declares the operations of its type and no others.
// The sections of the other type may be absent or empty.
func (c *ConnectorSpec) validateOperationSections() error {
	switch c.Type {
	case SourceConnector:
		return errors.Join(
			errorIf(len(c.Identities) == 0, "a source connector must declare identities"),
			errorIf(len(c.Actions) > 0 || len(c.Entitlements) > 0, "a source connector cannot declare account actions or entitlements"),
		)
	case SinkConnector:
		return errors.Join(
			errorIf(len(c.Actions) == 0 || len(c.Entitlements) == 0, "a sink connector must declare account actions and entitlements"),
			errorIf(len(c.Identities) > 0, "a sink connector cannot declare identities"),
		)
	}

	return nil
}

func errorIf(failed bool, message string) error {
	if failed {
		return errors.New(message)
	}

	return nil
}

// SupportsResource is true when the connector has operations of the kind on the resource.
func (c *ConnectorSpec) SupportsResource(kind ConnectorKind, resource string) bool {
	switch kind {
	case AccountActionKind:
		_, ok := c.Actions[resource]

		return ok
	case EntitlementKind:
		_, ok := c.Entitlements[resource]

		return ok
	case IdentityKind:
		_, ok := c.Identities[resource]

		return ok
	}

	return false
}

// ListResources returns the resources that have operations of the kind, sorted so the same spec gives the same list.
func (c *ConnectorSpec) ListResources(kind ConnectorKind) []string {
	switch kind {
	case AccountActionKind:
		return slices.Sorted(maps.Keys(c.Actions))
	case EntitlementKind:
		return slices.Sorted(maps.Keys(c.Entitlements))
	case IdentityKind:
		return slices.Sorted(maps.Keys(c.Identities))
	}

	return nil
}

// SupportsAction is true when the connector declares the action on the resource; some actions are optional (e.g. list).
func (c *ConnectorSpec) SupportsAction(kind ConnectorKind, resource string, action string) bool {
	declared := false
	c.forEachOperation(func(declaredKind ConnectorKind, declaredResource, declaredAction string, _ *Operation) {
		if declaredKind == kind && declaredResource == resource && declaredAction == action {
			declared = true
		}
	})

	return declared
}

// NewConnectorSpec decodes the custom section byte and returns the connector spec
func NewConnectorSpec(customSection []byte) (*ConnectorSpec, error) {
	var connectorSpec ConnectorSpec

	dec := json.NewDecoder(bytes.NewReader(customSection))
	if err := dec.Decode(&connectorSpec); err != nil {
		return nil, fmt.Errorf("invalid connector spec: %w", err)
	}

	if err := connectorSpec.Validate(); err != nil {
		return nil, fmt.Errorf("connector spec validation failed: %w", err)
	}

	return &connectorSpec, nil
}

// MissingRequiredEnvVars returns the names of required config entries, at module level or on any
// operation, that the core's environment has unset or empty, matching how endpoint templates
// treat an empty value. Module-level names come first in declaration order, then operation-level
// ones sorted. Config entries not marked required are allowed to be absent.
func (c *ConnectorSpec) MissingRequiredEnvVars() []string {
	missing := make([]string, 0)
	seen := map[string]bool{}
	collect := func(configs []Config) []string {
		var names []string
		for _, cfg := range configs {
			if cfg.Required == nil || !*cfg.Required || seen[cfg.Name] {
				continue
			}
			seen[cfg.Name] = true
			if value, ok := os.LookupEnv(cfg.Name); !ok || value == "" {
				names = append(names, cfg.Name)
			}
		}
		return names
	}

	missing = append(missing, collect(c.Config)...)
	var operationLevel []string
	c.forEachOperation(func(_ ConnectorKind, _, _ string, op *Operation) {
		operationLevel = append(operationLevel, collect(op.Config)...)
	})
	slices.Sort(operationLevel)
	return append(missing, operationLevel...)
}

// endpointVar matches a `{{VAR}}` placeholder in an endpoint URL (e.g. https://sts.{{AWS_REGION}}...).
var endpointVar = regexp.MustCompile(`{{\s*([A-Za-z0-9_]+)\s*}}`)

// ResolvedEndpoint is a spec endpoint with its {{VAR}} placeholders substituted.
type ResolvedEndpoint struct {
	Method string
	URL    string
}

// OperationKey is the key of an operation in the ResolveEndpoints and ScopedConfigs results:
// "<kind>.<resource>.<operation>", e.g. "account-action.iam-user.create". The kind is part of it
// because a resource name or an operation like read can exist under both account actions and
// entitlements.
func OperationKey(kind ConnectorKind, resource string, operation string) string {
	return string(kind) + "." + resource + "." + operation
}

// ScopedConfigs returns, per operation (keyed by OperationKey), the env values the Host must send
// for an invocation: the module-level config plus that operation's own declared config. Only keys
// set in the environment are included (required ones are guaranteed present by the onboarding
// gate). Scoping is the Host's isolation boundary — an operation only ever receives the config
// keys it declared, so e.g. an entitlement never sees an account-action's role ARN.
//
// The result is shared by every invocation, so callers must treat it as read-only.
func (c *ConnectorSpec) ScopedConfigs() map[string]map[string]string {
	scoped := map[string]map[string]string{}
	c.forEachOperation(func(kind ConnectorKind, resource, operation string, op *Operation) {
		config := map[string]string{}
		for _, declared := range [][]Config{c.Config, op.Config} {
			for _, cfg := range declared {
				if value, ok := os.LookupEnv(cfg.Name); ok {
					config[cfg.Name] = value
				}
			}
		}
		scoped[OperationKey(kind, resource, operation)] = config
	})
	return scoped
}

// forEachOperation visits every declared operation across actions, entitlements and identities.
func (c *ConnectorSpec) forEachOperation(visit func(kind ConnectorKind, resource, operation string, op *Operation)) {
	for resource, actions := range c.Actions {
		visitDeclared(AccountActionKind, resource, map[string]*Operation{
			"create": actions.Create, "enable": actions.Enable, "disable": actions.Disable,
			"delete": actions.Delete, "read": actions.Read, "list": actions.List,
		}, visit)
	}
	for resource, ents := range c.Entitlements {
		visitDeclared(EntitlementKind, resource, map[string]*Operation{
			"discover": ents.Discover, "grant": ents.Grant, "revoke": ents.Revoke, "read": ents.Read,
		}, visit)
	}
	for resource, identities := range c.Identities {
		visitDeclared(IdentityKind, resource, map[string]*Operation{"list": identities.List}, visit)
	}
}

// ListOperations returns the declared operations, sorted so the same spec gives the same list.
func (c *ConnectorSpec) ListOperations() []DeclaredOperation {
	operations := []DeclaredOperation{}
	c.forEachOperation(func(kind ConnectorKind, resource, action string, operation *Operation) {
		operations = append(operations, DeclaredOperation{Kind: kind, Resource: resource, Action: action, Operation: *operation})
	})
	slices.SortFunc(operations, func(left, right DeclaredOperation) int {
		return strings.Compare(OperationKey(left.Kind, left.Resource, left.Action), OperationKey(right.Kind, right.Resource, right.Action))
	})

	return operations
}

// visitDeclared visits the operations of one resource; nil means the connector does not declare it.
func visitDeclared(kind ConnectorKind, resource string, operations map[string]*Operation, visit func(kind ConnectorKind, resource, operation string, op *Operation)) {
	for name, op := range operations {
		if op != nil {
			visit(kind, resource, name, op)
		}
	}
}

// substituteURL replaces each {{VAR}} in rawURL with its env value. The connector SDK guarantees
// every endpoint var is a required config entry, so the MissingRequiredEnvVars gate guarantees it
// is set by the time endpoints are resolved.
func substituteURL(rawURL string, logger *slog.Logger) string {
	resolved := rawURL
	for _, match := range endpointVar.FindAllStringSubmatch(rawURL, -1) {
		placeholder, name := match[0], match[1] // "{{AWS_REGION}}", "AWS_REGION"
		value := os.Getenv(name)
		if value == "" {
			logger.Error("endpoint template var is unset or empty; connectors must be built with the connector SDK", "var", name, "url", rawURL)
		}
		resolved = strings.ReplaceAll(resolved, placeholder, value)
	}
	return resolved
}

// ResolveEndpoints substitutes every endpoint's {{VAR}} placeholders from the core's environment
// and returns the concrete endpoints, keyed by OperationKey(kind, resource, operation), so egress
// can be gated per operation.
func (c *ConnectorSpec) ResolveEndpoints(logger *slog.Logger) map[string][]ResolvedEndpoint {
	resolved := map[string][]ResolvedEndpoint{}
	c.forEachOperation(func(kind ConnectorKind, resource, operation string, op *Operation) {
		key := OperationKey(kind, resource, operation)
		for _, endpoint := range op.Endpoints {
			resolved[key] = append(resolved[key], ResolvedEndpoint{
				Method: strings.ToUpper(endpoint.Method), URL: substituteURL(endpoint.URL, logger),
			})
		}
	})
	return resolved
}
