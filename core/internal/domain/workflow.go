package domain

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/google/uuid"
)

var ErrInvalidWorkflow = errors.New("invalid workflow")

// WorkflowType is a built-in workflow: what it does, and its name. Its steps are built from the managed systems at each run.
type WorkflowType string

const (
	// WorkflowTypeDiscovery reads the entitlements of the sink systems into the catalog.
	WorkflowTypeDiscovery WorkflowType = "discovery"
	// WorkflowTypeIdentitySync reads the people of the source systems into the identities.
	WorkflowTypeIdentitySync WorkflowType = "identity-sync"
	// WorkflowTypeAccountDiscovery reads the accounts of the sink systems.
	WorkflowTypeAccountDiscovery WorkflowType = "account-discovery"
	// WorkflowTypeIdentityDrift syncs the identities, then discovers the accounts, then finds the accounts whose owner left or that have no owner.
	WorkflowTypeIdentityDrift WorkflowType = "identity-drift"
)

// WorkflowTypeSpec says what the runs of a type do: one step per resource of Kind that declares Action, per tenant.
// Runs start on DefaultCron or when an admin starts them. A type has at most one active run.
type WorkflowTypeSpec struct {
	// Feature turns the type on or off. A type that is off does not exist for the API, the queues and the schedules.
	Feature Feature
	Action  string
	Kind    ConnectorKind
	// DefaultCron is the UTC schedule the engine saves at each launch. Empty means no schedule.
	DefaultCron string
	// Public types are the only ones the API shows and starts; the others are built into other runs.
	Public bool
}

// WorkflowStep is one step of a run: one connector operation on a resource of a tenant of a managed system.
type WorkflowStep struct {
	Name     string        `json:"name"`
	System   string        `json:"system"`
	TenantId uuid.UUID     `json:"tenantId"`
	Resource string        `json:"resource"`
	Kind     ConnectorKind `json:"kind"`
	Action   string        `json:"action"`
}

// WorkflowRun is one run of a workflow type. All steps start at the same time.
type WorkflowRun struct {
	Type  WorkflowType   `json:"type"`
	Steps []WorkflowStep `json:"steps"`
}

var workflowTypes = map[WorkflowType]WorkflowTypeSpec{
	WorkflowTypeDiscovery:        {Feature: FeatureDiscovery, Action: "discover", Kind: EntitlementKind, DefaultCron: "", Public: true},
	WorkflowTypeIdentitySync:     {Feature: FeatureIdentityDrift, Action: "list", Kind: IdentityKind, DefaultCron: "", Public: false},
	WorkflowTypeAccountDiscovery: {Feature: FeatureIdentityDrift, Action: "list", Kind: AccountActionKind, DefaultCron: "", Public: false},
	// A drift run has the steps of identity-sync and account-discovery; its finish step detects the drift.
	// Only drift writes identity sources and accounts, so no other run changes the rows while it detects.
	WorkflowTypeIdentityDrift: {Feature: FeatureIdentityDrift, Action: "", Kind: "", DefaultCron: "", Public: true},
}

// GetWorkflowType is false when no enabled workflow type has the name.
func GetWorkflowType(name string) (WorkflowType, WorkflowTypeSpec, bool) {
	workflowType := WorkflowType(name)
	spec, ok := ListWorkflowTypes()[workflowType]

	return workflowType, spec, ok
}

// ListWorkflowTypes returns a copy of the workflow types of the enabled features.
func ListWorkflowTypes() map[WorkflowType]WorkflowTypeSpec {
	return listWorkflowTypesOf(EnabledFeatures)
}

func listWorkflowTypesOf(features Features) map[WorkflowType]WorkflowTypeSpec {
	enabledTypes := maps.Clone(workflowTypes)
	maps.DeleteFunc(enabledTypes, func(_ WorkflowType, spec WorkflowTypeSpec) bool {
		return !features[spec.Feature]
	})

	return enabledTypes
}

// Validate rejects a step name that is empty, has a "/" or is used twice: the engine joins the run id and the step name with "/".
func (r WorkflowRun) Validate() error {
	if _, ok := workflowTypes[r.Type]; !ok {
		return fmt.Errorf("%w: type %q, use one of %v", ErrInvalidWorkflow, r.Type, slices.Sorted(maps.Keys(workflowTypes)))
	}

	stepNames := make([]string, 0, len(r.Steps))
	for _, step := range r.Steps {
		if step.Name == "" || strings.Contains(step.Name, "/") {
			return fmt.Errorf("%w: step name %q is empty or has a /", ErrInvalidWorkflow, step.Name)
		}

		if slices.Contains(stepNames, step.Name) {
			return fmt.Errorf("%w: step name %q is used twice", ErrInvalidWorkflow, step.Name)
		}
		stepNames = append(stepNames, step.Name)
	}

	return nil
}
