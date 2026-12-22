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
	// defaultCron is every day at midnight UTC; a cron has a seconds field first.
	defaultCron = "0 0 0 * * *"
)

// WorkflowTypeSpec says what the runs of a type do: one step per resource of Kind that declares Action, per tenant.
// Runs start on DefaultCron or when an admin starts them, one run at a time.
type WorkflowTypeSpec struct {
	Action string
	Kind   ConnectorKind
	// DefaultCron is the UTC schedule the engine saves at each launch.
	DefaultCron string
}

// WorkflowStep is one step of a run: one connector operation on a resource of a tenant of a managed system.
type WorkflowStep struct {
	Name     string        `json:"name"`
	System   string        `json:"system"`
	TenantId uuid.UUID     `json:"tenantId"`
	Resource string        `json:"resource"`
	Kind     ConnectorKind `json:"kind"`
	Action   string        `json:"action"`
	// Stage orders the steps: the steps of a stage start together, after every step of the lower stages succeeded.
	Stage int `json:"stage"`
}

// WorkflowRun is one run of a workflow type. Its steps run stage by stage, lowest stage first.
type WorkflowRun struct {
	Type  WorkflowType   `json:"type"`
	Steps []WorkflowStep `json:"steps"`
}

var workflowTypes = map[WorkflowType]WorkflowTypeSpec{
	WorkflowTypeDiscovery:        {Action: "discover", Kind: EntitlementKind, DefaultCron: defaultCron},
	WorkflowTypeIdentitySync:     {Action: "list", Kind: IdentityKind, DefaultCron: defaultCron},
	WorkflowTypeAccountDiscovery: {Action: "list", Kind: AccountActionKind, DefaultCron: defaultCron},
}

// GetWorkflowType is false when no workflow type has the name.
func GetWorkflowType(name string) (WorkflowType, WorkflowTypeSpec, bool) {
	workflowType := WorkflowType(name)
	spec, ok := workflowTypes[workflowType]

	return workflowType, spec, ok
}

// ListWorkflowTypes returns a copy of all workflow types.
func ListWorkflowTypes() map[WorkflowType]WorkflowTypeSpec {
	return maps.Clone(workflowTypes)
}

// Validate rejects a step name that is empty, has a "/" or is used twice: the engine joins the run id and the step name with "/"; also rejects a negative stage.
func (r WorkflowRun) Validate() error {
	if _, ok := workflowTypes[r.Type]; !ok {
		return fmt.Errorf("%w: type %q, use one of %v", ErrInvalidWorkflow, r.Type, slices.Sorted(maps.Keys(workflowTypes)))
	}

	stepNames := make([]string, 0, len(r.Steps))
	for _, step := range r.Steps {
		if step.Stage < 0 {
			return fmt.Errorf("%w: step %q has the negative stage %d", ErrInvalidWorkflow, step.Name, step.Stage)
		}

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

// ListStages groups the steps by stage, lowest stage first. The steps keep their order in each stage.
func (r WorkflowRun) ListStages() [][]WorkflowStep {
	stepsByStage := map[int][]WorkflowStep{}
	for _, step := range r.Steps {
		stepsByStage[step.Stage] = append(stepsByStage[step.Stage], step)
	}

	stages := make([][]WorkflowStep, 0, len(stepsByStage))
	for _, stage := range slices.Sorted(maps.Keys(stepsByStage)) {
		stages = append(stages, stepsByStage[stage])
	}

	return stages
}
