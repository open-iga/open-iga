package application

import (
	"context"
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
	entitlementCatalogRepository contract.EntitlementCatalogRepository
	identityRepository           contract.IdentityRepository
	accountRepository            contract.AccountRepository
	// engineReady is closed once the engine has launched; the calls that need the engine fail until then.
	engineReady chan struct{}
	// engineLaunchRetryInterval is the wait before launching the engine again after a failed launch.
	engineLaunchRetryInterval time.Duration
}

var _ contract.WorkflowService = (*WorkflowService)(nil)

func NewWorkflowService(logger *slog.Logger, workflowEngine contract.WorkflowEngine, connectorService contract.ConnectorService, discoveryService contract.DiscoveryService, entitlementCatalogRepository contract.EntitlementCatalogRepository, identityRepository contract.IdentityRepository, accountRepository contract.AccountRepository) *WorkflowService {
	return &WorkflowService{
		logger,
		workflowEngine,
		connectorService,
		discoveryService,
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
		err := w.workflowEngine.Launch(ctx, w.ExecuteConnectorOperation, domain.ListWorkflowTypes(), w.startScheduledWorkflow)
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
}

// startScheduledWorkflow is what the engine calls on a schedule tick. Only the built-in workflows have a schedule.
func (w *WorkflowService) startScheduledWorkflow(ctx context.Context, workflowName string) error {
	workflowType, spec, ok := domain.GetWorkflowType(workflowName)
	if !ok {
		return fmt.Errorf("%w: workflow %q has no schedule", domain.ErrInvalidWorkflow, workflowName)
	}

	_, err := w.startWorkflowRun(ctx, workflowType, spec)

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

func (w *WorkflowService) GetWorkflow(_ context.Context, name string) (domain.WorkflowTypeSpec, error) {
	_, spec, ok := domain.GetWorkflowType(name)
	if !ok {
		return domain.WorkflowTypeSpec{}, fmt.Errorf("get workflow: %w: %s", domain.ErrWorkflowNotFound, name)
	}

	return spec, nil
}

func (w *WorkflowService) StartWorkflow(ctx context.Context, name string) (string, error) {
	workflowType, spec, ok := domain.GetWorkflowType(name)
	if !ok {
		return "", fmt.Errorf("start workflow: %w: %s", domain.ErrWorkflowNotFound, name)
	}

	return w.startWorkflowRun(ctx, workflowType, spec)
}

// startWorkflowRun starts a run with one step per target; it starts nothing when there is no target.
func (w *WorkflowService) startWorkflowRun(ctx context.Context, workflowType domain.WorkflowType, spec domain.WorkflowTypeSpec) (string, error) {
	if err := w.isEngineReady(); err != nil {
		return "", fmt.Errorf("start %s: %w", workflowType, err)
	}

	targets, err := w.discoveryService.ListTargets(ctx, spec.Kind, spec.Action)
	if err != nil {
		return "", fmt.Errorf("start %s: %w", workflowType, err)
	}

	if len(targets) == 0 {
		return "", nil
	}

	runId := uuid.NewString()
	if err := w.workflowEngine.Start(ctx, runId, buildWorkflowRun(workflowType, spec, targets)); err != nil {
		return "", fmt.Errorf("start %s: %w", workflowType, err)
	}

	return runId, nil
}

// buildWorkflowRun makes one step per target; the steps start together.
func buildWorkflowRun(workflowType domain.WorkflowType, spec domain.WorkflowTypeSpec, targets []domain.DiscoveryTarget) domain.WorkflowRun {
	run := domain.WorkflowRun{Type: workflowType, Steps: make([]domain.WorkflowStep, 0, len(targets))}
	for _, target := range targets {
		run.Steps = append(run.Steps, domain.WorkflowStep{
			Name:     buildTargetStepName(target),
			System:   target.SystemName,
			TenantId: target.TenantId,
			Resource: target.Resource,
			Kind:     spec.Kind,
			Action:   spec.Action,
			Stage:    0,
		})
	}

	return run
}

// buildTargetStepName is unique per target, as it is made of ids and the resource.
func buildTargetStepName(target domain.DiscoveryTarget) string {
	return fmt.Sprintf("%s-%s-%s", target.SystemId, target.TenantId, target.Resource)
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
