package workflow_engine

import (
	"context"
	"errors"
	"fmt"

	"github.com/dbos-inc/dbos-transact-golang/dbos"
	"github.com/open-iga/core/internal/domain"
)

// stepInput is the input of a step workflow: one step of a run.
type stepInput struct {
	RunId string              `json:"runId"`
	Step  domain.WorkflowStep `json:"step"`
}

// executeWorkflowRun starts every step at once and waits for all of them, then finishes the run.
func (e *Engine) executeWorkflowRun(ctx dbos.Context, run domain.WorkflowRun) (string, error) {
	workflowId, err := dbos.GetWorkflowID(ctx)
	if err != nil {
		return "", fmt.Errorf("get run id: %w", err)
	}

	handles := make([]dbos.WorkflowHandle[string], 0, len(run.Steps))
	for _, step := range run.Steps {
		handle, err := dbos.RunWorkflow(
			ctx,
			e.executeWorkflowStep,
			stepInput{RunId: workflowId, Step: step},
			dbos.WithWorkflowID(buildStepWorkflowId(workflowId, step.Name)),
		)
		if err != nil {
			return "", fmt.Errorf("start step %s: %w", step.Name, err)
		}

		handles = append(handles, handle)
	}

	var failures []error
	for _, handle := range handles {
		if _, err := handle.GetResult(); err != nil {
			failures = append(failures, err)
		}
	}

	if err := errors.Join(failures...); err != nil {
		return "", err
	}

	// The finish step runs only when every step succeeded, so it reads complete data.
	_, err = dbos.RunAsStep(ctx, func(stepCtx context.Context) (string, error) {
		return "", e.workflowRunFinisher(stepCtx, run)
	}, dbos.WithStepName(finishStepName))
	if err != nil {
		return "", fmt.Errorf("finish run %s: %w", workflowId, err)
	}

	return "", nil
}

// executeWorkflowStep runs one step. It is a workflow of its own so each step has its own status, and a failed step stops no other.
func (e *Engine) executeWorkflowStep(ctx dbos.Context, input stepInput) (string, error) {
	// A returned error is not retried. A crash can still replay the step, so connector operations must be idempotent.
	_, err := dbos.RunAsStep(ctx, func(stepCtx context.Context) (string, error) {
		return "", e.workflowStepRunner(stepCtx, input.Step)
	}, dbos.WithStepName(input.Step.Name))
	if err != nil {
		return "", fmt.Errorf("run step %s: %w", input.Step.Name, err)
	}

	return "", nil
}

// executeScheduledWorkflow is what a schedule fires on each tick: it starts a run of the workflow the schedule is for.
func (e *Engine) executeScheduledWorkflow(ctx dbos.Context, input dbos.ScheduledWorkflowInput) (any, error) {
	workflowName, err := dbos.DecodeScheduleContext[string](input)
	if err != nil {
		return nil, fmt.Errorf("read the schedule: %w", err)
	}

	if err := e.scheduledWorkflowStarter(ctx, workflowName); err != nil {
		return nil, fmt.Errorf("start scheduled workflow %q: %w", workflowName, err)
	}

	return nil, nil
}
