package application

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/open-iga/core/internal/contract"
	"github.com/open-iga/core/internal/domain"
)

const engineLaunchRetryInterval = 10 * time.Second

type WorkflowService struct {
	logger                       *slog.Logger
	workflowEngine               contract.WorkflowEngine
	connectorService             contract.ConnectorService
	discoveryService             contract.DiscoveryService
	workflowRepository           contract.WorkflowRepository
	managedSystemRepository      contract.ManagedSystemRepository
	entitlementCatalogRepository contract.EntitlementCatalogRepository
	identityRepository           contract.IdentityRepository
	accountRepository            contract.AccountRepository
	// engineReady is closed once the engine has launched; the calls that need the engine fail until then.
	engineReady chan struct{}
	// engineLaunchRetryInterval is the wait before launching the engine again after a failed launch.
	engineLaunchRetryInterval time.Duration
}

var _ contract.WorkflowService = (*WorkflowService)(nil)

func NewWorkflowService(logger *slog.Logger, workflowEngine contract.WorkflowEngine, connectorService contract.ConnectorService, discoveryService contract.DiscoveryService, workflowRepository contract.WorkflowRepository, managedSystemRepository contract.ManagedSystemRepository, entitlementCatalogRepository contract.EntitlementCatalogRepository, identityRepository contract.IdentityRepository, accountRepository contract.AccountRepository) *WorkflowService {
	return &WorkflowService{
		logger,
		workflowEngine,
		connectorService,
		discoveryService,
		workflowRepository,
		managedSystemRepository,
		entitlementCatalogRepository,
		identityRepository,
		accountRepository,
		make(chan struct{}),
		engineLaunchRetryInterval,
	}
}

// LaunchEngine launches the workflow engine, trying again until it works, then opens the engine calls.
// Run it in the background so the server need not wait.
func (w *WorkflowService) LaunchEngine(ctx context.Context) {
	for {
		err := w.workflowEngine.Launch(ctx, w.ExecuteConnectorOperation, domain.QueuedWorkflowTypes(), w.startScheduledWorkflow)
		if err == nil {
			break
		}

		w.logger.Error("failed to launch the workflow engine, workflow runs stay unavailable", "err", err, "retryIn", w.engineLaunchRetryInterval)
		select {
		case <-ctx.Done():
			return
		case <-time.After(w.engineLaunchRetryInterval):
		}
	}

	close(w.engineReady)
	w.logger.Info("workflow engine launched")

	for _, builtIn := range domain.ListBuiltInWorkflows() {
		w.keepSavingDefaultSchedule(ctx, builtIn)
	}
}

// keepSavingDefaultSchedule tries again until the default is saved or the context ends.
func (w *WorkflowService) keepSavingDefaultSchedule(ctx context.Context, builtIn domain.BuiltInWorkflow) {
	for {
		err := w.saveDefaultSchedule(ctx, builtIn)
		if err == nil {
			return
		}

		w.logger.Error("failed to save the default schedule", "workflow", builtIn.Name, "err", err, "retryIn", w.engineLaunchRetryInterval)
		select {
		case <-ctx.Done():
			return
		case <-time.After(w.engineLaunchRetryInterval):
		}
	}
}

// saveDefaultSchedule gives a built-in workflow its default schedule when it has none, so an admin's change is never overwritten.
func (w *WorkflowService) saveDefaultSchedule(ctx context.Context, builtIn domain.BuiltInWorkflow) error {
	_, err := w.workflowEngine.GetSchedule(ctx, builtIn.Name)
	if err == nil {
		return nil
	}

	if !errors.Is(err, domain.ErrScheduleNotFound) {
		return fmt.Errorf("get %s schedule: %w", builtIn.Name, err)
	}

	if err := w.workflowEngine.SetSchedule(ctx, builtIn.Name, domain.WorkflowSchedule{Cron: builtIn.DefaultCron, Enabled: true}); err != nil {
		return fmt.Errorf("set %s schedule: %w", builtIn.Name, err)
	}

	return nil
}

// startScheduledWorkflow is what the engine calls on a schedule tick. Only the built-in workflows have a schedule.
func (w *WorkflowService) startScheduledWorkflow(ctx context.Context, workflowName string) error {
	builtIn, ok := domain.GetBuiltInWorkflow(workflowName)
	if !ok {
		return fmt.Errorf("%w: workflow %q has no schedule", domain.ErrInvalidWorkflow, workflowName)
	}

	_, err := w.startBuiltInWorkflow(ctx, builtIn)

	return err
}

func (w *WorkflowService) isEngineReady() error {
	select {
	case <-w.engineReady:
		return nil
	default:
		return domain.ErrWorkflowEngineNotReady
	}
}

func (w *WorkflowService) CreateWorkflow(ctx context.Context, definition domain.WorkflowDefinition) error {
	if _, ok := domain.GetBuiltInWorkflow(definition.Name); ok {
		return fmt.Errorf("create workflow: %w: the name %q is taken by a built-in workflow", domain.ErrInvalidWorkflow, definition.Name)
	}

	if err := definition.Validate(); err != nil {
		return fmt.Errorf("create workflow: %w", err)
	}

	definition.SetActions()

	// A wrong step fails when the admin saves it, not halfway through someone's run.
	// An identity has one account per system and tenant, so two create steps on the same one would fight over it.
	createdOn := map[string]string{}
	for _, step := range definition.Steps {
		managedSystem, ref, err := w.resolveOperation(ctx, step.Operation)
		if err != nil {
			return fmt.Errorf("create workflow: step %q: %w", step.Name, err)
		}

		if step.Operation.Kind == domain.AccountActionKind {
			accountKey := managedSystem.Id + "/" + ref.TenantId.String()

			if firstStep, taken := createdOn[accountKey]; taken {
				return fmt.Errorf("%w: steps %q and %q both create an account on system %q", domain.ErrInvalidWorkflow, firstStep, step.Name, step.Operation.System)
			}

			createdOn[accountKey] = step.Name
		}
	}

	if err := w.workflowRepository.CreateWorkflow(ctx, definition); err != nil {
		return fmt.Errorf("create workflow: %w", err)
	}

	return nil
}

func (w *WorkflowService) GetWorkflow(ctx context.Context, name string) (domain.WorkflowDefinition, error) {
	if builtIn, ok := domain.GetBuiltInWorkflow(name); ok {
		return domain.WorkflowDefinition{Name: name, Type: builtIn.Type, Steps: []domain.WorkflowStep{}}, nil
	}

	definition, err := w.workflowRepository.GetWorkflow(ctx, name)
	if err != nil {
		return domain.WorkflowDefinition{}, fmt.Errorf("get workflow: %w", err)
	}

	return definition, nil
}

func (w *WorkflowService) GetWorkflowSchedule(ctx context.Context, name string) (*domain.WorkflowSchedule, error) {
	if _, ok := domain.GetBuiltInWorkflow(name); !ok {
		return nil, nil
	}

	if err := w.isEngineReady(); err != nil {
		return nil, fmt.Errorf("get workflow schedule: %w", err)
	}

	schedule, err := w.workflowEngine.GetSchedule(ctx, name)
	if errors.Is(err, domain.ErrScheduleNotFound) {
		return nil, nil
	}

	if err != nil {
		return nil, fmt.Errorf("get workflow schedule: %w", err)
	}

	return &schedule, nil
}

func (w *WorkflowService) SetWorkflowSchedule(ctx context.Context, name string, schedule domain.WorkflowSchedule) error {
	if _, ok := domain.GetBuiltInWorkflow(name); !ok {
		return fmt.Errorf("%w: workflow %q has no schedule", domain.ErrInvalidWorkflow, name)
	}

	if err := w.isEngineReady(); err != nil {
		return fmt.Errorf("set workflow schedule: %w", err)
	}

	if err := w.workflowEngine.SetSchedule(ctx, name, schedule); err != nil {
		return fmt.Errorf("set workflow schedule: %w", err)
	}

	return nil
}

func (w *WorkflowService) StartWorkflow(ctx context.Context, name string, identityId uuid.UUID) (string, error) {
	if builtIn, ok := domain.GetBuiltInWorkflow(name); ok {
		return w.startBuiltInWorkflow(ctx, builtIn)
	}

	if err := w.isEngineReady(); err != nil {
		return "", fmt.Errorf("start workflow: %w", err)
	}

	definition, err := w.workflowRepository.GetWorkflow(ctx, name)
	if err != nil {
		return "", fmt.Errorf("start workflow: %w", err)
	}

	if _, err := w.identityRepository.GetIdentityById(ctx, identityId); err != nil {
		return "", fmt.Errorf("start workflow: %w", err)
	}

	runId := uuid.NewString()
	if err := w.workflowEngine.Start(ctx, runId, domain.WorkflowRun{Definition: definition, IdentityId: identityId}); err != nil {
		return "", fmt.Errorf("start workflow: %w", err)
	}

	return runId, nil
}

// startBuiltInWorkflow starts a run with one step per target; it starts nothing when there is no target.
func (w *WorkflowService) startBuiltInWorkflow(ctx context.Context, builtIn domain.BuiltInWorkflow) (string, error) {
	if err := w.isEngineReady(); err != nil {
		return "", fmt.Errorf("start %s: %w", builtIn.Name, err)
	}

	targets, err := w.discoveryService.ListTargets(ctx, builtIn.Kind)
	if err != nil {
		return "", fmt.Errorf("start %s: %w", builtIn.Name, err)
	}

	if len(targets) == 0 {
		return "", nil
	}

	definition := buildBuiltInDefinition(builtIn, targets)
	runId := uuid.NewString()
	if err := w.workflowEngine.Start(ctx, runId, domain.WorkflowRun{Definition: definition, IdentityId: uuid.Nil}); err != nil {
		return "", fmt.Errorf("start %s: %w", builtIn.Name, err)
	}

	return runId, nil
}

// buildBuiltInDefinition makes one step per target; the steps depend on none, so they start together.
func buildBuiltInDefinition(builtIn domain.BuiltInWorkflow, targets []domain.DiscoveryTarget) domain.WorkflowDefinition {
	definition := domain.WorkflowDefinition{Name: builtIn.Name, Type: builtIn.Type, Steps: make([]domain.WorkflowStep, 0, len(targets))}
	for _, target := range targets {
		operation := domain.WorkflowOperation{System: target.SystemName, Resource: target.Resource, Kind: builtIn.Kind, Action: "", Tenant: target.TenantName, Entitlement: uuid.Nil}
		definition.Steps = append(definition.Steps, domain.WorkflowStep{Name: buildTargetStepName(target), Operation: operation, After: nil, Gate: false})
	}
	definition.SetActions()

	return definition
}

// buildTargetStepName is unique per target, as it is made of ids and the resource.
func buildTargetStepName(target domain.DiscoveryTarget) string {
	return fmt.Sprintf("%s-%s-%s", target.SystemId, target.TenantId, target.Resource)
}

func (w *WorkflowService) Continue(ctx context.Context, workflowName string, runId string, stepName string) error {
	if _, err := w.GetRun(ctx, workflowName, runId); err != nil {
		return err
	}

	if err := w.workflowEngine.Continue(ctx, runId, stepName); err != nil {
		return fmt.Errorf("continue workflow: %w", err)
	}

	return nil
}

// GetRun treats a run of another workflow as not found.
func (w *WorkflowService) GetRun(ctx context.Context, workflowName string, runId string) (domain.WorkflowRunState, error) {
	if err := w.isEngineReady(); err != nil {
		return domain.WorkflowRunState{}, fmt.Errorf("get workflow run: %w", err)
	}

	state, err := w.workflowEngine.Get(ctx, runId)
	if err != nil {
		return domain.WorkflowRunState{}, fmt.Errorf("get workflow run: %w", err)
	}

	if state.Name != workflowName {
		return domain.WorkflowRunState{}, fmt.Errorf("%w: %s", domain.ErrWorkflowRunNotFound, runId)
	}

	return state, nil
}
