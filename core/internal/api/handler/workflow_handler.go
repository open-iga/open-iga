package handler

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/open-iga/core/internal/api/generated"
	"github.com/open-iga/core/internal/domain"
)

func (h *Handler) GetWorkflow(ctx context.Context, request generated.GetWorkflowRequestObject) (generated.GetWorkflowResponseObject, error) {
	spec, err := h.application.WorkflowService.GetWorkflow(ctx, request.Name)
	if err != nil {
		if errors.Is(err, domain.ErrWorkflowNotFound) {
			return generated.GetWorkflow404JSONResponse{Message: err.Error()}, nil
		}

		return generated.GetWorkflow500JSONResponse{Message: err.Error()}, nil
	}

	return generated.GetWorkflow200JSONResponse{Name: request.Name, Schedule: domain.WorkflowSchedule{Cron: spec.DefaultCron}}, nil
}

func (h *Handler) StartWorkflow(ctx context.Context, request generated.StartWorkflowRequestObject) (generated.StartWorkflowResponseObject, error) {
	runId, err := h.application.WorkflowService.StartWorkflow(ctx, request.Name)
	if err != nil {
		if errors.Is(err, domain.ErrWorkflowNotFound) {
			return generated.StartWorkflow404JSONResponse{Message: err.Error()}, nil
		}

		if errors.Is(err, domain.ErrWorkflowRunActive) {
			return generated.StartWorkflow409JSONResponse{Message: err.Error()}, nil
		}

		return generated.StartWorkflow500JSONResponse{Message: err.Error()}, nil
	}

	return generated.StartWorkflow201JSONResponse{Id: runId}, nil
}

func (h *Handler) GetWorkflowRun(ctx context.Context, request generated.GetWorkflowRunRequestObject) (generated.GetWorkflowRunResponseObject, error) {
	state, err := h.application.WorkflowService.GetRun(ctx, request.Name, request.Id)
	if err != nil {
		if errors.Is(err, domain.ErrWorkflowRunNotFound) {
			return generated.GetWorkflowRun404JSONResponse{Message: err.Error()}, nil
		}

		return generated.GetWorkflowRun500JSONResponse{Message: err.Error()}, nil
	}

	return generated.GetWorkflowRun200JSONResponse{
		Id:     state.Id,
		Status: state.Status,
		Error:  toOptionalString(state.Error),
		Output: toOptionalOutput(state.Output),
		Steps:  state.Steps,
	}, nil
}

// toOptionalOutput leaves out the output of a run that has none.
func toOptionalOutput(output json.RawMessage) *json.RawMessage {
	if len(output) == 0 {
		return nil
	}

	return &output
}
