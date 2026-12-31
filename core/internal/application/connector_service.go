package application

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/open-iga/core/internal/contract"
	"github.com/open-iga/core/internal/domain"
)

type ConnectorService struct {
	connectorRuntime        contract.ConnectorRuntime
	managedSystemRepository contract.ManagedSystemRepository
	logger                  *slog.Logger
	mu                      sync.RWMutex
	onboardingResults       map[string]domain.ConnectorValidationResult
}

const validationTimeout = 2 * time.Minute

var _ contract.ConnectorService = (*ConnectorService)(nil)

func NewConnectorService(connectorRuntime contract.ConnectorRuntime, managedSystemRepository contract.ManagedSystemRepository, logger *slog.Logger) *ConnectorService {
	return &ConnectorService{
		connectorRuntime:        connectorRuntime,
		managedSystemRepository: managedSystemRepository,
		logger:                  logger,
		onboardingResults:       make(map[string]domain.ConnectorValidationResult),
		mu:                      sync.RWMutex{}, // for exhaustruct lint
	}
}

// LoadConnectorsOnStartup checks required config for every tenant of every onboarded connector,
// collects any missing config errors across all systems, and compiles each system once.
// A connector with no spec is skipped with an error log.
func (c *ConnectorService) LoadConnectorsOnStartup(ctx context.Context) error {
	managedSystems, err := c.managedSystemRepository.ListManagedSystems(ctx)
	if err != nil {
		return fmt.Errorf("list managed systems: %w", err)
	}

	var loadable []*domain.ManagedSystem
	var configErrs []error
	for _, managedSystem := range managedSystems {
		if managedSystem.ConnectorSpec == nil {
			c.logger.Error("skipping connector with no spec", "managedSystemId", managedSystem.Id)
			continue
		}

		if err := c.checkSystemRequiredConfig(ctx, managedSystem); err != nil {
			configErrs = append(configErrs, err)
			continue
		}

		loadable = append(loadable, managedSystem)
	}

	if len(configErrs) > 0 {
		return fmt.Errorf("connector config check failed:\n%w", errors.Join(configErrs...))
	}

	for _, managedSystem := range loadable {
		c.CompileConnector(ctx, managedSystem.ConnectorUrl, managedSystem.ConnectorHash, managedSystem.ConnectorSpec)
		c.logger.Info("loading connector", "managedSystemId", managedSystem.Id, "name", managedSystem.Name)
	}

	return nil
}

func (c *ConnectorService) checkSystemRequiredConfig(ctx context.Context, managedSystem *domain.ManagedSystem) error {
	tenants, err := c.managedSystemRepository.ListManagedSystemTenants(ctx, managedSystem.Id)
	if err != nil {
		return fmt.Errorf("list tenants for connector %q (%s): %w", managedSystem.Name, managedSystem.Id, err)
	}

	externalIds := make([]string, 0, len(tenants))
	for _, tenant := range tenants {
		externalIds = append(externalIds, tenant.ExternalId)
	}

	if err := managedSystem.ConnectorSpec.CheckRequiredConfig(externalIds); err != nil {
		return fmt.Errorf("connector %q (%s): %w", managedSystem.Name, managedSystem.Id, err)
	}

	return nil
}

func (c *ConnectorService) ValidateByUrl(ctx context.Context, connectorUrl string, connectorHash string) string {
	c.mu.Lock()
	id := uuid.New().String()
	c.onboardingResults[id] = domain.ConnectorValidationResult{
		Error:         nil,
		ConnectorHash: connectorHash,
		ConnectorUrl:  connectorUrl,
		Status:        domain.ConnectorValidationPending,
		ConnectorSpec: nil,
	}
	c.mu.Unlock()

	go func() {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), validationTimeout)
		defer cancel()

		connectorSpec, err := c.connectorRuntime.ValidateConnectorByURL(ctx, connectorUrl, connectorHash)
		status := domain.ConnectorValidationSuccess
		if err != nil {
			c.logger.Error("Validation failed", "err", err)
			status = domain.ConnectorValidationFailed
		}

		c.logger.Debug("Validation completed", "connectorUrl", connectorUrl, "id", id, "status", status)
		c.mu.Lock()
		c.onboardingResults[id] = domain.ConnectorValidationResult{
			Error:         err,
			ConnectorHash: connectorHash,
			ConnectorUrl:  connectorUrl,
			Status:        status,
			ConnectorSpec: connectorSpec,
		}
		c.mu.Unlock()
	}()

	return id
}

// ValidateLocal validates a local connector module synchronously and saves the result under a new onboarding id.
func (c *ConnectorService) ValidateLocal(ctx context.Context, path string, wasmData []byte) string {
	id := uuid.New().String()
	connectorSpec, _, connectorHash, err := c.connectorRuntime.ValidateLocalConnector(ctx, path, wasmData)
	status := domain.ConnectorValidationSuccess
	if err != nil {
		c.logger.Error("Local validation failed", "path", path, "err", err)
		status = domain.ConnectorValidationFailed
	}

	c.logger.Debug("Local validation completed", "path", path, "id", id, "status", status)
	c.mu.Lock()
	c.onboardingResults[id] = domain.ConnectorValidationResult{
		Error:         err,
		ConnectorHash: connectorHash,
		ConnectorUrl:  path,
		Status:        status,
		ConnectorSpec: connectorSpec,
	}
	c.mu.Unlock()

	return id
}

// CompileConnector compiles the connector into the runtime cache (which resolves its endpoints
// from the environment). Called post-approval (onboarding) and at startup.
func (c *ConnectorService) CompileConnector(ctx context.Context, connectorUrl string, connectorHash string, spec *domain.ConnectorSpec) {
	c.connectorRuntime.CompileConnector(ctx, connectorUrl, connectorHash, spec)
}

// Execute looks up the connector by name, builds the typed input of the kind and action only from rows loaded from the DB, runs it on the connector and returns the typed output.
func (c *ConnectorService) Execute(ctx context.Context, connectorName string, managedResource string, kind domain.ConnectorKind, action string, ref domain.OperationRef) (domain.ConnectorOutput, error) {
	managedSystem, err := c.managedSystemRepository.GetManagedSystemByName(ctx, connectorName)
	if err != nil {
		return nil, fmt.Errorf("execute connector %s: %w", connectorName, err)
	}

	data, err := c.loadOperationData(ctx, managedSystem, ref)
	if err != nil {
		return nil, fmt.Errorf("execute connector %s: %w", connectorName, err)
	}

	operation, err := domain.NewConnectorOperation(kind, action, *data)
	if err != nil {
		return nil, fmt.Errorf("execute connector %s: %w", connectorName, err)
	}

	input, err := json.Marshal(operation)
	if err != nil {
		return nil, fmt.Errorf("execute connector %s: marshal input: %w", connectorName, err)
	}

	// A failed compile leaves no cache entry. Asking again starts a new compile, and does nothing when the connector is cached.
	if managedSystem.ConnectorSpec != nil {
		c.CompileConnector(ctx, managedSystem.ConnectorUrl, managedSystem.ConnectorHash, managedSystem.ConnectorSpec)
	}

	raw, err := c.connectorRuntime.Execute(ctx, managedSystem.ConnectorUrl, managedSystem.ConnectorHash, domain.ConnectorInvocation{
		Kind:             operation.Kind(),
		ManagedResource:  managedResource,
		Type:             operation.Type(),
		Input:            input,
		TenantExternalId: data.Tenant.ExternalId,
		EmailRecipient:   toEmailRecipient(data.Identity),
	})
	if err != nil {
		return nil, fmt.Errorf("execute connector %s: %w", connectorName, err)
	}

	output, err := operation.DecodeOutput(raw)
	if err != nil {
		return nil, fmt.Errorf("execute connector %s: %w", connectorName, err)
	}

	return output, nil
}

// toEmailRecipient returns the identity's address, or "" when the operation has no identity.
func toEmailRecipient(identity *domain.Identity) string {
	if identity == nil {
		return ""
	}

	return identity.Email
}

// loadOperationData loads the rows the ref points to. The tenant must belong to the connector's managed system.
func (c *ConnectorService) loadOperationData(ctx context.Context, managedSystem *domain.ManagedSystem, ref domain.OperationRef) (*domain.OperationData, error) {
	tenant, err := c.loadTenant(ctx, managedSystem, ref.TenantId)
	if err != nil {
		return nil, err
	}

	return &domain.OperationData{Tenant: tenant, Identity: nil, Account: nil, Entitlement: nil, Cursor: ref.Cursor}, nil
}

// loadTenant loads the tenant and checks it belongs to the managed system.
func (c *ConnectorService) loadTenant(ctx context.Context, managedSystem *domain.ManagedSystem, tenantId uuid.UUID) (*domain.ManagedSystemTenant, error) {
	tenant, err := c.managedSystemRepository.GetManagedSystemTenant(ctx, tenantId)
	if err != nil {
		return nil, fmt.Errorf("load tenant: %w", err)
	}
	if tenant.ManagedSystemId != managedSystem.Id {
		return nil, fmt.Errorf("%w: %s is not a tenant of %s", domain.ErrTenantNotFound, tenantId, managedSystem.Name)
	}

	return tenant, nil
}

func (c *ConnectorService) GetOnboardedConnectorDetails(_ context.Context, onboardingId string) (*domain.ConnectorValidationResult, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	value, ok := c.onboardingResults[onboardingId]
	if !ok {
		return nil, false
	}
	return &value, true
}
