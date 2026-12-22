package domain

import (
	"context"
	"encoding/json"
	"errors"
	"time"
)

var (
	ErrWorkflowEngineNotReady = errors.New("workflow engine is not ready")
	ErrWorkflowRunNotFound    = errors.New("workflow run not found")
	ErrWorkflowNotFound       = errors.New("workflow not found")
	ErrWorkflowRunActive      = errors.New("a run of the workflow is already active")
)

// WorkflowStepRunner runs one step of a run; the engine calls it, it knows nothing of what a step does.
type WorkflowStepRunner func(ctx context.Context, step WorkflowStep) error

// WorkflowRunFinisher finishes a run after all its steps succeeded; the engine calls it, it knows nothing of what it does.
// startedAt is when the run started. The engine saves the returned JSON as the run output.
type WorkflowRunFinisher func(ctx context.Context, run WorkflowRun, startedAt time.Time) (json.RawMessage, error)

// ScheduledWorkflowStarter starts a run of the named workflow; the engine calls it on each tick of the workflow's schedule.
type ScheduledWorkflowStarter func(ctx context.Context, workflowName string) error

// WorkflowSchedule says when a workflow starts on its own: a cron expression in UTC.
type WorkflowSchedule struct {
	Cron string `json:"cron"`
}

type WorkflowStepStatus string

const (
	// WorkflowStepPending covers waiting in the queue and running.
	WorkflowStepPending   WorkflowStepStatus = "pending"
	WorkflowStepSucceeded WorkflowStepStatus = "succeeded"
	WorkflowStepFailed    WorkflowStepStatus = "failed"
)

type WorkflowStepState struct {
	Name   string             `json:"name"`
	Status WorkflowStepStatus `json:"status"`
	Error  string             `json:"error,omitempty"`
	// The times come from the step's workflow; StartedAt is empty until the step starts.
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
	StartedAt time.Time `json:"startedAt,omitzero"`
}

// WorkflowRunState is where a run stands, step by step in run order.
type WorkflowRunState struct {
	Id   string
	Name string // name of the workflow the run belongs to
	// Status and Error are of the whole run: a run whose steps all succeeded fails when its finish step fails.
	Status WorkflowStepStatus
	Error  string
	Steps  []WorkflowStepState
	// Output is what the finish step returned; empty until the run succeeds, and for a workflow with no output.
	Output json.RawMessage
}
