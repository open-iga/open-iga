package handler

import (
	"errors"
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

func setupRouterWithMockManagedSystemService(t *testing.T) (*chi.Mux, *testutil.MockManagedSystemService) {
	t.Helper()

	ctrl := gomock.NewController(t)
	t.Cleanup(ctrl.Finish)

	managedSystemServiceMock := testutil.NewMockManagedSystemService(ctrl)
	applicationMock := &contract.RuntimeApplication{ManagedSystemService: managedSystemServiceMock}

	handler := NewHandler(testutil.NewTestAppConfig(), testutil.NewTestLogger(), applicationMock)

	router := testutil.NewMockRouter(handler)

	return router, managedSystemServiceMock
}

func TestHandler_OnboardManagedSystem(t *testing.T) {
	const onboardBody = `{"connectorOnboardingId": "onboard-id", "tenants": [{"externalId": "123456789012", "name": "Production"}]}`
	tenants := []domain.NewTenant{{ExternalId: "123456789012", Name: "Production"}}

	t.Run("returns 404 when connector is not found", func(t *testing.T) {
		router, managedSystemServiceMock := setupRouterWithMockManagedSystemService(t)
		managedSystemServiceMock.EXPECT().Onboard(gomock.Any(), "onboard-id", tenants).Return(nil, domain.ErrConnectorNotFound)

		req := httptest.NewRequest(http.MethodPost, "/api/v1/managed-systems", strings.NewReader(onboardBody))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusNotFound, rec.Code)
		assert.JSONEq(t, `{"message": "connector not found"}`, rec.Body.String())
	})

	t.Run("returns 404 when connector is not onboardable", func(t *testing.T) {
		router, managedSystemServiceMock := setupRouterWithMockManagedSystemService(t)
		managedSystemServiceMock.EXPECT().Onboard(gomock.Any(), "onboard-id", tenants).Return(nil, domain.ErrConnectorNotOnboardable)

		req := httptest.NewRequest(http.MethodPost, "/api/v1/managed-systems", strings.NewReader(onboardBody))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusNotFound, rec.Code)
		assert.JSONEq(t, `{"message": "connector cannot be onboarded"}`, rec.Body.String())
	})

	t.Run("returns 404 when required env vars are missing on the core", func(t *testing.T) {
		router, managedSystemServiceMock := setupRouterWithMockManagedSystemService(t)
		managedSystemServiceMock.EXPECT().Onboard(gomock.Any(), "onboard-id", tenants).Return(nil, domain.ErrMissingRequiredEnvVars)

		req := httptest.NewRequest(http.MethodPost, "/api/v1/managed-systems", strings.NewReader(onboardBody))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusNotFound, rec.Code)
	})

	t.Run("returns 400 without a tenant", func(t *testing.T) {
		router, _ := setupRouterWithMockManagedSystemService(t)

		req := httptest.NewRequest(http.MethodPost, "/api/v1/managed-systems", strings.NewReader(`{"connectorOnboardingId": "onboard-id", "tenants": []}`))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusBadRequest, rec.Code)
	})

	t.Run("returns 400 when the tenants are invalid", func(t *testing.T) {
		router, managedSystemServiceMock := setupRouterWithMockManagedSystemService(t)
		managedSystemServiceMock.EXPECT().Onboard(gomock.Any(), "onboard-id", tenants).Return(nil, domain.ErrInvalidTenants)

		req := httptest.NewRequest(http.MethodPost, "/api/v1/managed-systems", strings.NewReader(onboardBody))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusBadRequest, rec.Code)
	})

	t.Run("returns 500 when onboarding fails", func(t *testing.T) {
		router, managedSystemServiceMock := setupRouterWithMockManagedSystemService(t)
		managedSystemServiceMock.EXPECT().Onboard(gomock.Any(), "onboard-id", tenants).Return(nil, errors.New("failed to onboard"))

		req := httptest.NewRequest(http.MethodPost, "/api/v1/managed-systems", strings.NewReader(onboardBody))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusInternalServerError, rec.Code)
		assert.JSONEq(t, `{"message": "failed to onboard"}`, rec.Body.String())
	})

	t.Run("returns 200 with the managed system id when onboarding succeeds", func(t *testing.T) {
		router, managedSystemServiceMock := setupRouterWithMockManagedSystemService(t)
		managedSystemServiceMock.EXPECT().Onboard(gomock.Any(), "onboard-id", tenants).Return(&domain.ManagedSystem{Id: "system-id"}, nil)

		req := httptest.NewRequest(http.MethodPost, "/api/v1/managed-systems", strings.NewReader(onboardBody))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)
		assert.JSONEq(t, `{"id": "system-id"}`, rec.Body.String())
	})
}

func TestHandler_OnboardManagedSystemTenant(t *testing.T) {
	const path = "/api/v1/managed-systems/system-id/tenant"
	const body = `{"externalId": "realm-a", "name": "Realm A"}`

	t.Run("returns 404 when the managed system is not found", func(t *testing.T) {
		router, managedSystemServiceMock := setupRouterWithMockManagedSystemService(t)
		managedSystemServiceMock.EXPECT().
			OnboardTenant(gomock.Any(), "system-id", "realm-a", "Realm A").
			Return(nil, false, domain.ErrManagedSystemNotFound)

		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusNotFound, rec.Code)
		assert.JSONEq(t, `{"message": "managed system not found"}`, rec.Body.String())
	})

	t.Run("returns 200 with the existing tenant id when the tenant already exists", func(t *testing.T) {
		router, managedSystemServiceMock := setupRouterWithMockManagedSystemService(t)
		managedSystemServiceMock.EXPECT().
			OnboardTenant(gomock.Any(), "system-id", "realm-a", "Realm A").
			Return(&domain.ManagedSystemTenant{Id: "tenant-id"}, false, nil)

		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)
		assert.JSONEq(t, `{"id": "tenant-id"}`, rec.Body.String())
	})

	t.Run("returns 422 when required env vars are missing for the tenant", func(t *testing.T) {
		router, managedSystemServiceMock := setupRouterWithMockManagedSystemService(t)
		managedSystemServiceMock.EXPECT().
			OnboardTenant(gomock.Any(), "system-id", "realm-a", "Realm A").
			Return(nil, false, domain.ErrMissingRequiredEnvVars)

		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
		assert.JSONEq(t, `{"message": "required env variables are not set on the core"}`, rec.Body.String())
	})

	t.Run("returns 409 when the tenant external id collides on env var suffix", func(t *testing.T) {
		router, managedSystemServiceMock := setupRouterWithMockManagedSystemService(t)
		managedSystemServiceMock.EXPECT().
			OnboardTenant(gomock.Any(), "system-id", "realm-a", "Realm A").
			Return(nil, false, domain.ErrTenantEnvSuffixCollision)

		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusConflict, rec.Code)
		assert.JSONEq(t, `{"message": "tenant external ids collide when normalized for env vars"}`, rec.Body.String())
	})

	t.Run("returns 201 with the tenant id when a new tenant is onboarded", func(t *testing.T) {
		router, managedSystemServiceMock := setupRouterWithMockManagedSystemService(t)
		managedSystemServiceMock.EXPECT().
			OnboardTenant(gomock.Any(), "system-id", "realm-a", "Realm A").
			Return(&domain.ManagedSystemTenant{Id: "tenant-id"}, true, nil)

		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusCreated, rec.Code)
		assert.JSONEq(t, `{"id": "tenant-id"}`, rec.Body.String())
	})
}

func TestHandler_ListManagedSystems(t *testing.T) {
	t.Run("returns 200 with the onboarded managed systems", func(t *testing.T) {
		router, managedSystemServiceMock := setupRouterWithMockManagedSystemService(t)
		createdAt := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
		managedSystemServiceMock.EXPECT().ListManagedSystems(gomock.Any()).Return([]*domain.ManagedSystem{
			{
				Id:            "system-id",
				Name:          "aws",
				ConnectorUrl:  "https://example.com/aws.wasm",
				ConnectorHash: "hash",
				CreatedAt:     createdAt,
			},
		}, nil)

		req := httptest.NewRequest(http.MethodGet, "/api/v1/managed-systems", nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusOK, rec.Code)
		assert.JSONEq(t, `[{
			"id": "system-id",
			"name": "aws",
			"connectorUrl": "https://example.com/aws.wasm",
			"connectorHash": "hash",
			"createdAt": "2026-01-02T03:04:05Z"
		}]`, rec.Body.String())
	})

	t.Run("returns 500 when listing fails", func(t *testing.T) {
		router, managedSystemServiceMock := setupRouterWithMockManagedSystemService(t)
		managedSystemServiceMock.EXPECT().ListManagedSystems(gomock.Any()).Return(nil, errors.New("failed to list"))

		req := httptest.NewRequest(http.MethodGet, "/api/v1/managed-systems", nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusInternalServerError, rec.Code)
		assert.JSONEq(t, `{"message": "failed to list"}`, rec.Body.String())
	})
}
