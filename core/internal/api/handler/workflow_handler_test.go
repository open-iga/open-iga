package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/open-iga/core/internal/contract"
	"github.com/open-iga/core/internal/domain"
	"github.com/open-iga/core/internal/testutil"
	"github.com/stretchr/testify/assert"
	"go.uber.org/mock/gomock"
)

func setupRouterWithMockWorkflowService(t *testing.T) (*chi.Mux, *testutil.MockWorkflowService) {
	t.Helper()

	ctrl := gomock.NewController(t)
	t.Cleanup(ctrl.Finish)

	workflowServiceMock := testutil.NewMockWorkflowService(ctrl)
	applicationMock := &contract.RuntimeApplication{WorkflowService: workflowServiceMock}

	return testutil.NewMockRouter(NewHandler(testutil.NewTestAppConfig(), testutil.NewTestLogger(), applicationMock)), workflowServiceMock
}

func sendRequest(router *chi.Mux, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func TestHandler_GetWorkflow(t *testing.T) {
	t.Run("returns the workflow and its schedule", func(t *testing.T) {
		router, service := setupRouterWithMockWorkflowService(t)
		service.EXPECT().GetWorkflow(gomock.Any(), "discovery").Return(domain.WorkflowTypeSpec{Action: "discover", Kind: domain.EntitlementKind, DefaultCron: "0 0 0 * * *"}, nil)

		rec := sendRequest(router, http.MethodGet, "/api/v1/workflows/discovery", "")
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.JSONEq(t, `{"name": "discovery", "schedule": {"cron": "0 0 0 * * *"}}`, rec.Body.String())
	})

	t.Run("returns 404 when there is no such workflow", func(t *testing.T) {
		router, service := setupRouterWithMockWorkflowService(t)
		service.EXPECT().GetWorkflow(gomock.Any(), "nope").Return(domain.WorkflowTypeSpec{}, domain.ErrWorkflowNotFound)

		assert.Equal(t, http.StatusNotFound, sendRequest(router, http.MethodGet, "/api/v1/workflows/nope", "").Code)
	})
}

func TestHandler_StartWorkflow(t *testing.T) {
	t.Run("returns 201 with the run id", func(t *testing.T) {
		router, service := setupRouterWithMockWorkflowService(t)
		service.EXPECT().StartWorkflow(gomock.Any(), "identity-drift").Return("run-1", nil)

		rec := sendRequest(router, http.MethodPost, "/api/v1/workflows/identity-drift/runs", "")
		assert.Equal(t, http.StatusCreated, rec.Code)
		assert.JSONEq(t, `{"id": "run-1"}`, rec.Body.String())
	})

	t.Run("returns 409 while a run is active", func(t *testing.T) {
		router, service := setupRouterWithMockWorkflowService(t)
		service.EXPECT().StartWorkflow(gomock.Any(), "identity-drift").Return("", domain.ErrWorkflowRunActive)

		assert.Equal(t, http.StatusConflict, sendRequest(router, http.MethodPost, "/api/v1/workflows/identity-drift/runs", "").Code)
	})

	t.Run("returns 404 for an unknown workflow", func(t *testing.T) {
		router, service := setupRouterWithMockWorkflowService(t)
		service.EXPECT().StartWorkflow(gomock.Any(), "onboarding").Return("", domain.ErrWorkflowNotFound)

		assert.Equal(t, http.StatusNotFound, sendRequest(router, http.MethodPost, "/api/v1/workflows/onboarding/runs", "").Code)
	})
}

func TestHandler_GetWorkflowRun(t *testing.T) {
	t.Run("returns the state and the times of every step", func(t *testing.T) {
		router, service := setupRouterWithMockWorkflowService(t)
		created := time.Date(2026, 11, 15, 10, 0, 0, 0, time.UTC)
		started := created.Add(time.Second)
		service.EXPECT().GetRun(gomock.Any(), "discovery", "run-1").Return(domain.WorkflowRunState{Id: "run-1", Status: domain.WorkflowStepFailed, Error: "boom", Steps: []domain.WorkflowStepState{
			{Name: "aws-groups", Status: domain.WorkflowStepSucceeded, CreatedAt: created, UpdatedAt: started, StartedAt: started},
			{Name: "keycloak-roles", Status: domain.WorkflowStepFailed, Error: "boom", CreatedAt: created, UpdatedAt: created},
		}}, nil)

		rec := sendRequest(router, http.MethodGet, "/api/v1/workflows/discovery/runs/run-1", "")
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.JSONEq(t, `{"id": "run-1", "status": "failed", "error": "boom", "steps": [
			{"name": "aws-groups", "status": "succeeded", "createdAt": "2026-11-15T10:00:00Z", "updatedAt": "2026-11-15T10:00:01Z", "startedAt": "2026-11-15T10:00:01Z"},
			{"name": "keycloak-roles", "status": "failed", "error": "boom", "createdAt": "2026-11-15T10:00:00Z", "updatedAt": "2026-11-15T10:00:00Z"}
		]}`, rec.Body.String())
	})

	t.Run("returns the findings of a drift run", func(t *testing.T) {
		router, service := setupRouterWithMockWorkflowService(t)
		report := `{"detectedAt": "2026-12-22T08:05:00Z", "findings": [
			{"type": "owner_left", "system": "aws", "tenant": "production", "resource": "iam-user", "externalId": "arn:bob", "email": "bob@acme.com"}
		]}`
		service.EXPECT().GetRun(gomock.Any(), "identity-drift", "run-1").Return(domain.WorkflowRunState{
			Id: "run-1", Status: domain.WorkflowStepSucceeded, Steps: []domain.WorkflowStepState{}, Output: json.RawMessage(report),
		}, nil)

		rec := sendRequest(router, http.MethodGet, "/api/v1/workflows/identity-drift/runs/run-1", "")
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.JSONEq(t, `{"id": "run-1", "status": "succeeded", "steps": [], "output": `+report+`}`, rec.Body.String())
	})

	t.Run("returns 404 for an unknown run", func(t *testing.T) {
		router, service := setupRouterWithMockWorkflowService(t)
		service.EXPECT().GetRun(gomock.Any(), "discovery", "run-1").Return(domain.WorkflowRunState{}, domain.ErrWorkflowRunNotFound)

		assert.Equal(t, http.StatusNotFound, sendRequest(router, http.MethodGet, "/api/v1/workflows/discovery/runs/run-1", "").Code)
	})
}
