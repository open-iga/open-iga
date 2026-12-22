package workflow_engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/dbos-inc/dbos-transact-golang/dbos"
	"github.com/open-iga/core/internal/contract"
	"github.com/open-iga/core/internal/domain"
)

const (
	appName = "open-iga"
	// applicationVersion changes only when a code change would break the replay of a run in flight.
	// The default is a hash of the binary, which would orphan every run in flight on each deploy.
	applicationVersion = "1"
	// failedLaunchShutdownTimeout is how long a half-launched engine gets to release its resources.
	failedLaunchShutdownTimeout = 5 * time.Second

	runWorkflowName  = "run"
	stepWorkflowName = "step"
	startStepName    = "start"
	finishStepName   = "finish"
	// scheduledWorkflowName is the DBOS workflow every schedule fires; the schedule's context names the workflow to start.
	scheduledWorkflowName = "scheduled"
	// scheduleTimezone is the timezone the cron expressions are read in.
	scheduleTimezone = "UTC"

	// requestTimeout stops a call that DBOS keeps retrying while the database is down.
	requestTimeout = 10 * time.Second
)

// Engine runs workflow runs on DBOS, which keeps their state in the core's database (schema dbos).
// A run is one DBOS workflow that starts one child workflow per step, so each step has its own status.
type Engine struct {
	databaseUrl              string
	logger                   *slog.Logger
	workflowStepRunner       domain.WorkflowStepRunner
	workflowRunFinisher      domain.WorkflowRunFinisher
	scheduledWorkflowStarter domain.ScheduledWorkflowStarter
	queues                   map[domain.WorkflowType]dbos.Queue
	// mutex guards dbosCtx: Launch sets it in the background while Shutdown may read it.
	mutex   sync.Mutex
	dbosCtx dbos.Context
}

var _ contract.WorkflowEngine = (*Engine)(nil)

func NewEngine(databaseUrl string, logger *slog.Logger) *Engine {
	return &Engine{databaseUrl: databaseUrl, logger: logger, workflowStepRunner: nil, workflowRunFinisher: nil, scheduledWorkflowStarter: nil, queues: nil, mutex: sync.Mutex{}, dbosCtx: nil}
}

func (e *Engine) Launch(ctx context.Context, workflowStepRunner domain.WorkflowStepRunner, workflowRunFinisher domain.WorkflowRunFinisher, workflowTypes map[domain.WorkflowType]domain.WorkflowTypeSpec, scheduledWorkflowStarter domain.ScheduledWorkflowStarter) error {
	dbosCtx, err := dbos.NewContext(ctx, dbos.Config{
		AppName:            appName,
		DatabaseURL:        e.databaseUrl,
		ApplicationVersion: applicationVersion,
		Logger:             e.logger,
	})
	if err != nil {
		return fmt.Errorf("create dbos context: %w", err)
	}

	e.workflowStepRunner = workflowStepRunner
	e.workflowRunFinisher = workflowRunFinisher
	e.scheduledWorkflowStarter = scheduledWorkflowStarter
	dbos.RegisterWorkflow(dbosCtx, e.executeWorkflowRun, dbos.WithWorkflowName(runWorkflowName))
	dbos.RegisterWorkflow(dbosCtx, e.executeWorkflowStep, dbos.WithWorkflowName(stepWorkflowName))
	dbos.RegisterWorkflow(dbosCtx, e.executeScheduledWorkflow, dbos.WithWorkflowName(scheduledWorkflowName))

	if err := e.launchDbos(dbosCtx, workflowTypes); err != nil {
		// The context holds a database pool; release it so a later attempt starts clean.
		if shutdownErr := dbos.Shutdown(dbosCtx, failedLaunchShutdownTimeout); shutdownErr != nil {
			e.logger.Error("failed to release the workflow engine after a failed launch", "err", shutdownErr)
		}

		return err
	}

	e.mutex.Lock()
	e.dbosCtx = dbosCtx
	e.mutex.Unlock()

	return nil
}

// launchDbos registers a queue per workflow type, launches DBOS, then saves the schedules.
func (e *Engine) launchDbos(dbosCtx dbos.Context, workflowTypes map[domain.WorkflowType]domain.WorkflowTypeSpec) error {
	registeredQueues, err := registerQueues(dbosCtx, workflowTypes)
	if err != nil {
		return err
	}
	e.queues = registeredQueues

	if err := dbos.Launch(dbosCtx); err != nil {
		return fmt.Errorf("launch dbos: %w", err)
	}

	return applySchedules(dbosCtx, workflowTypes)
}

func (e *Engine) Start(_ context.Context, runId string, run domain.WorkflowRun) error {
	if err := run.Validate(); err != nil {
		return fmt.Errorf("start run %s: %w", runId, err)
	}

	options := []dbos.WorkflowOption{dbos.WithWorkflowID(runId)}
	if queue, ok := e.queues[run.Type]; ok {
		// DBOS refuses a second queued run with the same deduplication id until the first one ends.
		options = append(options, dbos.WithQueue(queue), dbos.WithDeduplicationID(string(run.Type)))
	}

	_, err := dbos.RunWorkflow(e.dbosCtx, e.executeWorkflowRun, run, options...)
	if errors.Is(err, dbos.ErrQueueDeduplicated) {
		return fmt.Errorf("start run %s: %w: %s", runId, domain.ErrWorkflowRunActive, run.Type)
	}

	if err != nil {
		return fmt.Errorf("start run %s: %w", runId, err)
	}

	return nil
}

// registerQueues creates one queue of one run per workflow type, named as the type, so only one run of it runs at a time.
// The code is the source of truth, so it overwrites a saved queue.
func registerQueues(dbosCtx dbos.Context, workflowTypes map[domain.WorkflowType]domain.WorkflowTypeSpec) (map[domain.WorkflowType]dbos.Queue, error) {
	registeredQueues := make(map[domain.WorkflowType]dbos.Queue, len(workflowTypes))
	for workflowType := range workflowTypes {
		registeredQueue, err := dbos.RegisterQueue(dbosCtx, string(workflowType), dbos.WithGlobalConcurrency(1), dbos.WithQueueOnConflict(dbos.QueueConflictAlwaysUpdate))
		if err != nil {
			return nil, fmt.Errorf("register queue %s: %w", workflowType, err)
		}

		registeredQueues[workflowType] = registeredQueue
	}

	return registeredQueues, nil
}

func (e *Engine) Get(_ context.Context, runId string) (domain.WorkflowRunState, error) {
	readCtx, cancel := dbos.WithTimeout(e.dbosCtx, requestTimeout)
	defer cancel()

	runs, err := dbos.ListWorkflows(readCtx, dbos.WithFilterWorkflowIDs(runId), dbos.WithFilterLoadInput(true), dbos.WithFilterLoadOutput(true))
	if err != nil {
		return domain.WorkflowRunState{}, fmt.Errorf("get run %s: %w", runId, err)
	}

	if len(runs) == 0 {
		return domain.WorkflowRunState{}, fmt.Errorf("%w: %s", domain.ErrWorkflowRunNotFound, runId)
	}

	run, err := decodeInput[domain.WorkflowRun](runs[0].Input)
	if err != nil {
		return domain.WorkflowRunState{}, fmt.Errorf("decode run %s: %w", runId, err)
	}

	workflowSteps, err := dbos.ListWorkflows(readCtx, dbos.WithFilterWorkflowIDPrefix(runId+"/"))
	if err != nil {
		return domain.WorkflowRunState{}, fmt.Errorf("get steps of run %s: %w", runId, err)
	}

	// This additional step is to preserve ordering
	workflowStepById := make(map[string]dbos.WorkflowStatus, len(workflowSteps))
	for _, workflowStep := range workflowSteps {
		workflowStepById[workflowStep.ID] = workflowStep
	}

	output, err := toOutput(runs[0].Output)
	if err != nil {
		return domain.WorkflowRunState{}, fmt.Errorf("decode output of run %s: %w", runId, err)
	}

	runStatus, runError := toStatus(runs[0])
	workflowRunState := domain.WorkflowRunState{
		Id:     runId,
		Name:   string(run.Type),
		Status: runStatus,
		Error:  runError,
		Steps:  make([]domain.WorkflowStepState, 0, len(run.Steps)),
		Output: output,
	}
	for _, step := range run.Steps {
		workflowStep := workflowStepById[buildStepWorkflowId(runId, step.Name)]
		workflowRunState.Steps = append(workflowRunState.Steps, toWorkflowStepState(workflowStep, step.Name))
	}

	return workflowRunState, nil
}

func (e *Engine) Shutdown(timeout time.Duration) {
	e.mutex.Lock()
	dbosCtx := e.dbosCtx
	e.mutex.Unlock()

	if dbosCtx == nil {
		return
	}

	if err := dbos.Shutdown(dbosCtx, timeout); err != nil {
		e.logger.Error("failed to shut down workflow engine", "err", err)
	}
}

func toWorkflowStepState(workflowStatus dbos.WorkflowStatus, name string) domain.WorkflowStepState {
	status, statusError := toStatus(workflowStatus)

	return domain.WorkflowStepState{
		Name:      name,
		Status:    status,
		Error:     statusError,
		CreatedAt: workflowStatus.CreatedAt,
		UpdatedAt: workflowStatus.UpdatedAt,
		StartedAt: workflowStatus.StartedAt,
	}
}

// toStatus gives the status of a run or a step workflow, and its error when it failed.
func toStatus(workflowStatus dbos.WorkflowStatus) (domain.WorkflowStepStatus, string) {
	switch workflowStatus.Status {
	case dbos.WorkflowStatusSuccess:
		return domain.WorkflowStepSucceeded, ""
	case dbos.WorkflowStatusError, dbos.WorkflowStatusCancelled, dbos.WorkflowStatusMaxRecoveryAttemptsExceeded:
		if workflowStatus.Error != nil {
			return domain.WorkflowStepFailed, workflowStatus.Error.Error()
		}

		return domain.WorkflowStepFailed, ""
	default:
		return domain.WorkflowStepPending, ""
	}
}

// toOutput gives the stored run output as JSON; it is nil while the run has none.
func toOutput(stored any) (json.RawMessage, error) {
	if stored == nil {
		return nil, nil
	}

	return decodeInput[json.RawMessage](stored)
}

func buildStepWorkflowId(runId, stepName string) string {
	return runId + "/" + stepName
}

// decodeInput reads a stored workflow input or output; DBOS returns it either as generic JSON or as a JSON string.
func decodeInput[T any](stored any) (T, error) {
	var input T
	raw, ok := stored.(string)
	if !ok {
		marshaled, err := json.Marshal(stored)
		if err != nil {
			return input, fmt.Errorf("marshal: %w", err)
		}
		raw = string(marshaled)
	}

	if err := json.Unmarshal([]byte(raw), &input); err != nil {
		return input, fmt.Errorf("unmarshal: %w", err)
	}

	return input, nil
}
