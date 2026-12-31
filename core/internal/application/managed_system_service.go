package application

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/open-iga/core/internal/contract"
	"github.com/open-iga/core/internal/domain"
)

type ManagedSystemService struct {
	logger                  *slog.Logger
	connectorService        *ConnectorService
	managedSystemRepository contract.ManagedSystemRepository
}

var _ contract.ManagedSystemService = (*ManagedSystemService)(nil)

func NewManagedSystemService(logger *slog.Logger, connectorService *ConnectorService, managedSystemRepository contract.ManagedSystemRepository) *ManagedSystemService {
	return &ManagedSystemService{logger: logger, connectorService: connectorService, managedSystemRepository: managedSystemRepository}
}

func (m *ManagedSystemService) Onboard(ctx context.Context, connectorOnboardId string, tenants []domain.NewTenant) (*domain.ManagedSystem, error) {
	if err := domain.ValidateNewTenants(tenants); err != nil {
		return nil, fmt.Errorf("onboard connector '%s': %w", connectorOnboardId, err)
	}

	connectorDetails, ok := m.connectorService.GetOnboardedConnectorDetails(ctx, connectorOnboardId)
	if !ok {
		return nil, fmt.Errorf("connector '%s': %w", connectorOnboardId, domain.ErrConnectorNotFound)
	}

	if !connectorDetails.CanBeOnboarded() {
		return nil, fmt.Errorf("connector '%s' in state %s: %w", connectorOnboardId, connectorDetails.Status, domain.ErrConnectorNotOnboardable)
	}

	externalIds := make([]string, 0, len(tenants))
	for _, tenant := range tenants {
		externalIds = append(externalIds, tenant.ExternalId)
	}

	if err := connectorDetails.ConnectorSpec.CheckRequiredConfig(externalIds); err != nil {
		return nil, fmt.Errorf("connector '%s': %w", connectorOnboardId, err)
	}

	managedSystem, err := m.managedSystemRepository.CreateManagedSystem(ctx, connectorDetails.ConnectorSpec.Name, connectorDetails.ConnectorUrl, connectorDetails.ConnectorHash, connectorDetails.ConnectorSpec, tenants)
	if err != nil {
		m.logger.Warn("failed to create managed system", "connector", connectorDetails.ConnectorSpec.Name)
		return nil, fmt.Errorf("failed to create managed system: %w", err)
	}

	// Approval is the point it's safe to compile: the required env is confirmed present (checked above).
	m.connectorService.CompileConnector(ctx, connectorDetails.ConnectorUrl, connectorDetails.ConnectorHash, connectorDetails.ConnectorSpec)

	return managedSystem, nil
}

func (m *ManagedSystemService) GetManagedSystem(ctx context.Context, managedSystemId string) (*domain.ManagedSystem, error) {
	managedSystem, err := m.managedSystemRepository.GetManagedSystem(ctx, managedSystemId)
	if err != nil {
		return nil, fmt.Errorf("get managed system: %w", err)
	}

	return managedSystem, nil
}

func (m *ManagedSystemService) ListManagedSystems(ctx context.Context) ([]*domain.ManagedSystem, error) {
	managedSystems, err := m.managedSystemRepository.ListManagedSystems(ctx)
	if err != nil {
		return nil, fmt.Errorf("list managed systems: %w", err)
	}

	return managedSystems, nil
}

func (m *ManagedSystemService) ListTenants(ctx context.Context, managedSystemId string) ([]*domain.ManagedSystemTenant, error) {
	tenants, err := m.managedSystemRepository.ListManagedSystemTenants(ctx, managedSystemId)
	if err != nil {
		return nil, fmt.Errorf("list managed system tenants: %w", err)
	}

	return tenants, nil
}

func (m *ManagedSystemService) OnboardTenant(ctx context.Context, managedSystemId string, externalId string, name string) (*domain.ManagedSystemTenant, bool, error) {
	managedSystem, err := m.managedSystemRepository.GetManagedSystem(ctx, managedSystemId)
	if err != nil {
		return nil, false, fmt.Errorf("onboard tenant: %w", err)
	}

	existing, err := m.managedSystemRepository.ListManagedSystemTenants(ctx, managedSystemId)
	if err != nil {
		return nil, false, fmt.Errorf("onboard tenant: %w", err)
	}

	if !hasTenantExternalId(existing, externalId) {
		if err := domain.CheckTenantEnvSuffixCollision(existing, externalId); err != nil {
			return nil, false, fmt.Errorf("onboard tenant: %w", err)
		}

		if managedSystem.ConnectorSpec != nil {
			if err := managedSystem.ConnectorSpec.CheckRequiredConfig([]string{externalId}); err != nil {
				return nil, false, fmt.Errorf("onboard tenant: %w", err)
			}
		}
	}

	tenant, created, err := m.managedSystemRepository.CreateManagedSystemTenant(ctx, managedSystemId, externalId, name)
	if err != nil {
		return nil, false, fmt.Errorf("onboard tenant: %w", err)
	}

	return tenant, created, nil
}

func hasTenantExternalId(tenants []*domain.ManagedSystemTenant, externalId string) bool {
	for _, tenant := range tenants {
		if tenant.ExternalId == externalId {
			return true
		}
	}

	return false
}
