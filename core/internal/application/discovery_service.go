package application

import (
	"context"
	"fmt"
	"slices"

	"github.com/google/uuid"
	"github.com/open-iga/core/internal/contract"
	"github.com/open-iga/core/internal/domain"
)

type DiscoveryService struct {
	managedSystemRepository      contract.ManagedSystemRepository
	entitlementCatalogRepository contract.EntitlementCatalogRepository
}

// discoveryTenant is a tenant of a system as discovery needs it.
type discoveryTenant struct {
	id   uuid.UUID
	name string
}

func (d *DiscoveryService) SearchEntitlements(ctx context.Context, search domain.EntitlementSearch) ([]*domain.EntitlementCatalog, int64, error) {
	entitlements, total, err := d.entitlementCatalogRepository.SearchEntitlementCatalog(ctx, search)
	if err != nil {
		return nil, 0, fmt.Errorf("search entitlements: %w", err)
	}

	return entitlements, total, nil
}

var _ contract.DiscoveryService = (*DiscoveryService)(nil)

func NewDiscoveryService(managedSystemRepository contract.ManagedSystemRepository, entitlementCatalogRepository contract.EntitlementCatalogRepository) *DiscoveryService {
	return &DiscoveryService{managedSystemRepository: managedSystemRepository, entitlementCatalogRepository: entitlementCatalogRepository}
}

// ListTargets lists every resource of the kind that declares the action, of every managed system, once per tenant.
func (d *DiscoveryService) ListTargets(ctx context.Context, kind domain.ConnectorKind, action string) ([]domain.DiscoveryTarget, error) {
	managedSystems, err := d.managedSystemRepository.ListManagedSystems(ctx)
	if err != nil {
		return nil, fmt.Errorf("list targets: %w", err)
	}

	var targets []domain.DiscoveryTarget
	for _, managedSystem := range managedSystems {
		if managedSystem.ConnectorSpec == nil {
			continue
		}

		resources := slices.DeleteFunc(managedSystem.ConnectorSpec.ListResources(kind), func(resource string) bool {
			return !managedSystem.ConnectorSpec.SupportsAction(kind, resource, action)
		})
		if len(resources) == 0 {
			continue
		}

		tenants, err := d.listDiscoveryTenants(ctx, managedSystem.Id)
		if err != nil {
			return nil, fmt.Errorf("list targets: %w", err)
		}

		for _, resource := range resources {
			for _, tenant := range tenants {
				targets = append(targets, domain.DiscoveryTarget{SystemId: managedSystem.Id, SystemName: managedSystem.Name, TenantId: tenant.id, TenantName: tenant.name, Resource: resource})
			}
		}
	}

	return targets, nil
}

func (d *DiscoveryService) listDiscoveryTenants(ctx context.Context, managedSystemId string) ([]discoveryTenant, error) {
	tenants, err := d.managedSystemRepository.ListManagedSystemTenants(ctx, managedSystemId)
	if err != nil {
		return nil, fmt.Errorf("tenants of system %s: %w", managedSystemId, err)
	}

	discoveryTenants := make([]discoveryTenant, 0, len(tenants))
	for _, tenant := range tenants {
		tenantId, err := uuid.Parse(tenant.Id)
		if err != nil {
			return nil, fmt.Errorf("tenant id %q: %w", tenant.Id, err)
		}

		discoveryTenants = append(discoveryTenants, discoveryTenant{id: tenantId, name: tenant.Name})
	}

	return discoveryTenants, nil
}
