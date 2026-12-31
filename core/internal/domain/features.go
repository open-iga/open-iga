package domain

import "slices"

// Feature is a part of open-iga that can be on or off. It decides which connector operations and workflows exist.
type Feature string

const (
	FeatureIdentityDrift Feature = "identity-drift"
	FeatureDiscovery     Feature = "discovery"
	FeatureWrite         Feature = "write"
)

// Features says which features are on; a missing feature is off.
type Features map[Feature]bool

// EnabledFeatures are the features of this release. Connector validation, saved specs and workflows follow it.
var EnabledFeatures = Features{
	FeatureIdentityDrift: true,
	FeatureDiscovery:     false,
	FeatureWrite:         false,
}

// operationFeatures is the feature that each connector operation belongs to.
var operationFeatures = map[ConnectorKind]map[string]Feature{
	AccountActionKind: {
		"list":    FeatureIdentityDrift,
		"create":  FeatureWrite,
		"enable":  FeatureWrite,
		"disable": FeatureWrite,
		"delete":  FeatureWrite,
		"read":    FeatureWrite,
	},
	EntitlementKind: {
		"discover": FeatureDiscovery,
		"grant":    FeatureWrite,
		"revoke":   FeatureWrite,
		"read":     FeatureWrite,
	},
	IdentityKind: {
		"list": FeatureIdentityDrift,
	},
}

// listEnabledActions returns the actions of the kind that are on, sorted so errors have a stable order.
func (f Features) listEnabledActions(kind ConnectorKind) []string {
	var actions []string
	for action, feature := range operationFeatures[kind] {
		if f[feature] {
			actions = append(actions, action)
		}
	}
	slices.Sort(actions)

	return actions
}

// keepEnabled returns the operation when its feature is on, else nil.
func (f Features) keepEnabled(kind ConnectorKind, action string, operation *Operation) *Operation {
	if !f[operationFeatures[kind][action]] {
		return nil
	}

	return operation
}
