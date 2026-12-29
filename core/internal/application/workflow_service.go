package application

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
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

// LaunchEngine launches the workflow engine once, then opens the engine calls.
// Pass a context that is not cancelled; cancelling it marks runs in flight as failed.
func (w *WorkflowService) LaunchEngine(ctx context.Context) error {
	if err := w.workflowEngine.Launch(ctx, w.ExecuteConnectorOperation, w.FinishWorkflowRun, domain.ListWorkflowTypes(), w.startScheduledWorkflow); err != nil {
		return fmt.Errorf("launch workflow engine: %w", err)
	}

	close(w.engineReady)
	w.logger.Info("workflow engine launched")

	return nil
}

// LaunchEngineWithRetry launches the workflow engine, trying again until it works, then opens the engine calls.
// Run it in the background so the server need not wait.
func (w *WorkflowService) LaunchEngineWithRetry(ctx context.Context) {
	for {
		err := w.LaunchEngine(ctx)
		if err == nil {
			return
		}

		w.logger.Error("failed to launch the workflow engine, workflow runs stay unavailable", "err", err, "retryIn", w.engineLaunchRetryInterval)
		select {
		case <-ctx.Done():
			return
		case <-time.After(w.engineLaunchRetryInterval):
		}
	}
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

// getPublicWorkflowType treats a workflow type that is not public as not found.
func getPublicWorkflowType(name string) (domain.WorkflowType, domain.WorkflowTypeSpec, error) {
	workflowType, spec, ok := domain.GetWorkflowType(name)
	if !ok || !spec.Public {
		return "", domain.WorkflowTypeSpec{}, fmt.Errorf("%w: %s", domain.ErrWorkflowNotFound, name)
	}

	return workflowType, spec, nil
}

func (w *WorkflowService) GetWorkflow(_ context.Context, name string) (domain.WorkflowTypeSpec, error) {
	_, spec, err := getPublicWorkflowType(name)
	if err != nil {
		return domain.WorkflowTypeSpec{}, fmt.Errorf("get workflow: %w", err)
	}

	return spec, nil
}

func (w *WorkflowService) StartWorkflow(ctx context.Context, name string) (string, error) {
	workflowType, spec, err := getPublicWorkflowType(name)
	if err != nil {
		return "", fmt.Errorf("start workflow: %w", err)
	}

	if workflowType == domain.WorkflowTypeIdentityDrift {
		return w.startIdentityDrift(ctx)
	}

	return w.startWorkflowRun(ctx, workflowType, spec)
}

// startIdentityDrift starts a drift run with the steps of identity-sync and account-discovery.
// It needs exactly one identity source system and at least one system with accounts. Otherwise the report is wrong: all accounts have no owner, or there are no findings.
func (w *WorkflowService) startIdentityDrift(ctx context.Context) (string, error) {
	if err := w.isEngineReady(); err != nil {
		return "", fmt.Errorf("start identity drift: %w", err)
	}

	identitySync, err := w.buildTargetsRun(ctx, domain.WorkflowTypeIdentitySync)
	if err != nil {
		return "", fmt.Errorf("start identity drift: %w", err)
	}

	systems := countSystems(identitySync)
	if systems == 0 {
		return "", fmt.Errorf("start identity drift: %w", domain.ErrNoIdentitySource)
	}

	if systems > 1 {
		return "", fmt.Errorf("start identity drift: %w: found %d", domain.ErrMultipleIdentitySources, systems)
	}

	accountDiscovery, err := w.buildTargetsRun(ctx, domain.WorkflowTypeAccountDiscovery)
	if err != nil {
		return "", fmt.Errorf("start identity drift: %w", err)
	}

	if len(accountDiscovery.Steps) == 0 {
		return "", fmt.Errorf("start identity drift: %w", domain.ErrNoAccountSystem)
	}

	runId := uuid.NewString()
	drift := domain.WorkflowRun{Type: domain.WorkflowTypeIdentityDrift, Steps: slices.Concat(identitySync.Steps, accountDiscovery.Steps)}
	if err := w.workflowEngine.Start(ctx, runId, drift); err != nil {
		return "", fmt.Errorf("start identity drift: %w", err)
	}

	return runId, nil
}

// countSystems counts the managed systems the steps of a run call.
func countSystems(run domain.WorkflowRun) int {
	systems := map[string]bool{}
	for _, step := range run.Steps {
		systems[step.System] = true
	}

	return len(systems)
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

// buildTargetsRun lists the targets of a workflow type and makes a run with one step per target.
func (w *WorkflowService) buildTargetsRun(ctx context.Context, workflowType domain.WorkflowType) (domain.WorkflowRun, error) {
	_, spec, _ := domain.GetWorkflowType(string(workflowType))
	targets, err := w.discoveryService.ListTargets(ctx, spec.Kind, spec.Action)
	if err != nil {
		return domain.WorkflowRun{}, fmt.Errorf("list targets of %s: %w", workflowType, err)
	}

	return buildWorkflowRun(workflowType, spec, targets), nil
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
		})
	}

	return run
}

// buildTargetStepName is unique per target, as it is made of ids and the resource.
func buildTargetStepName(target domain.DiscoveryTarget) string {
	return fmt.Sprintf("%s-%s-%s", target.SystemId, target.TenantId, target.Resource)
}

// GetRun treats a run of another workflow, or of a workflow that is not public, as not found.
func (w *WorkflowService) GetRun(ctx context.Context, workflowName string, runId string) (domain.WorkflowRunState, error) {
	if err := w.isEngineReady(); err != nil {
		return domain.WorkflowRunState{}, fmt.Errorf("get workflow run: %w", err)
	}

	if _, _, err := getPublicWorkflowType(workflowName); err != nil {
		return domain.WorkflowRunState{}, fmt.Errorf("%w: %s", domain.ErrWorkflowRunNotFound, runId)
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
