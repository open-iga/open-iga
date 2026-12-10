package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/open-iga/core/internal/domain"
	"github.com/open-iga/core/internal/repository/db"
)

// Postgres SQLSTATE codes. https://www.postgresql.org/docs/current/errcodes-appendix.html
const (
	pgUniqueViolation     = "23505"
	pgForeignKeyViolation = "23503"
)

type ManagedSystemRepository struct {
	pool    *pgxpool.Pool
	queries *db.Queries
	logger  *slog.Logger
}

func NewManagedSystemRepository(pool *pgxpool.Pool, queries *db.Queries, logger *slog.Logger) *ManagedSystemRepository {
	return &ManagedSystemRepository{pool: pool, queries: queries, logger: logger}
}

// CreateManagedSystem saves the system and its tenants in one transaction, so a system never exists without a tenant.
func (m *ManagedSystemRepository) CreateManagedSystem(ctx context.Context, name string, connectorUrl string, connectorHash string, spec *domain.ConnectorSpec, tenants []domain.NewTenant) (*domain.ManagedSystem, error) {
	specJSON, err := json.Marshal(spec)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal connector spec: %w", err)
	}

	tx, err := m.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin managed system transaction: %w", err)
	}
	defer m.rollback(ctx, tx)

	queries := m.queries.WithTx(tx)
	managedSystem, err := queries.CreateManagedSystem(ctx, db.CreateManagedSystemParams{
		Name:          name,
		Type:          db.ConnectorType(spec.Type),
		ConnectorUrl:  connectorUrl,
		ConnectorHash: connectorHash,
		ConnectorSpec: specJSON,
	})
	if err != nil {
		return nil, toCreateManagedSystemError(err, name)
	}

	if err := createTenants(ctx, queries, managedSystem.ID, tenants); err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit managed system: %w", err)
	}

	return managedSystem.ToDomain(m.logger), nil
}

func toCreateManagedSystemError(err error, name string) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == pgUniqueViolation {
		return fmt.Errorf("%w: %s", domain.ErrManagedSystemNameExists, name)
	}

	return fmt.Errorf("failed to create managed system: %w", err)
}

func createTenants(ctx context.Context, queries *db.Queries, managedSystemId uuid.UUID, tenants []domain.NewTenant) error {
	for _, tenant := range tenants {
		_, err := queries.CreateManagedSystemTenant(ctx, db.CreateManagedSystemTenantParams{
			ManagedSystemID: managedSystemId,
			ExternalID:      tenant.ExternalId,
			Name:            tenant.Name,
		})
		if err != nil {
			return fmt.Errorf("create tenant %q: %w", tenant.Name, err)
		}
	}

	return nil
}

func (m *ManagedSystemRepository) rollback(ctx context.Context, tx pgx.Tx) {
	if err := tx.Rollback(ctx); err != nil && !errors.Is(err, pgx.ErrTxClosed) {
		m.logger.Error("failed to roll back managed system transaction", "error", err)
	}
}

// CreateManagedSystemTenant is idempotent: if a tenant with the same external id
// already exists for the managed system, the existing row is returned with created=false.
func (m *ManagedSystemRepository) CreateManagedSystemTenant(ctx context.Context, managedSystemID string, externalID string, name string) (tenant *domain.ManagedSystemTenant, created bool, err error) {
	id, err := uuid.Parse(managedSystemID)
	if err != nil {
		return nil, false, fmt.Errorf("%w: %s", domain.ErrManagedSystemNotFound, managedSystemID)
	}

	row, err := m.queries.CreateManagedSystemTenant(ctx, db.CreateManagedSystemTenantParams{
		ManagedSystemID: id,
		ExternalID:      externalID,
		Name:            name,
	})
	if err == nil {
		return row.ToDomain(), true, nil
	}

	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case pgForeignKeyViolation:
			return nil, false, fmt.Errorf("%w: %s", domain.ErrManagedSystemNotFound, managedSystemID)
		case pgUniqueViolation:
			// A clashing name (distinct external id) is a real conflict, not an idempotent retry.
			if pgErr.ConstraintName == "idx_unique_managed_system_tenant_name" {
				return nil, false, fmt.Errorf("%w: %s", domain.ErrTenantNameExists, name)
			}
			// Same external id in the same system: idempotent, return the existing row.
			existing, getErr := m.queries.GetManagedSystemTenantByExternalId(ctx, db.GetManagedSystemTenantByExternalIdParams{
				ManagedSystemID: id,
				ExternalID:      externalID,
			})
			if getErr != nil {
				m.logger.Error("failed to get existing managed system tenant by external ID", "error", getErr)
				return nil, false, fmt.Errorf("failed to fetch existing managed system tenant: %w", getErr)
			}
			return existing.ToDomain(), false, nil
		}
	}

	return nil, false, fmt.Errorf("failed to create managed system tenant: %w", err)
}

func (m *ManagedSystemRepository) GetManagedSystem(ctx context.Context, managedSystemID string) (*domain.ManagedSystem, error) {
	id, err := uuid.Parse(managedSystemID)
	if err != nil {
		return nil, fmt.Errorf("%w: %s", domain.ErrManagedSystemNotFound, managedSystemID)
	}

	row, err := m.queries.GetManagedSystem(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("%w: %s", domain.ErrManagedSystemNotFound, managedSystemID)
		}
		return nil, fmt.Errorf("failed to get managed system: %w", err)
	}

	return row.ToDomain(m.logger), nil
}

func (m *ManagedSystemRepository) GetManagedSystemByName(ctx context.Context, name string) (*domain.ManagedSystem, error) {
	row, err := m.queries.GetManagedSystemByName(ctx, name)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("%w: %s", domain.ErrManagedSystemNotFound, name)
		}
		return nil, fmt.Errorf("failed to get managed system by name: %w", err)
	}

	return row.ToDomain(m.logger), nil
}

func (m *ManagedSystemRepository) GetManagedSystemTenant(ctx context.Context, tenantId uuid.UUID) (*domain.ManagedSystemTenant, error) {
	row, err := m.queries.GetManagedSystemTenant(ctx, tenantId)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("%w: %s", domain.ErrTenantNotFound, tenantId)
		}
		return nil, fmt.Errorf("failed to get managed system tenant: %w", err)
	}
	return row.ToDomain(), nil
}

func (m *ManagedSystemRepository) ListManagedSystemTenants(ctx context.Context, managedSystemID string) ([]*domain.ManagedSystemTenant, error) {
	id, err := uuid.Parse(managedSystemID)
	if err != nil {
		// Invalid UUID = not a valid managed system id
		return nil, fmt.Errorf("%w: %s", domain.ErrManagedSystemNotFound, managedSystemID)
	}

	managedSystemTenants, err := m.queries.ListManagedSystemTenants(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("failed to list managed system tenants: %w", err)
	}

	tenants := make([]*domain.ManagedSystemTenant, len(managedSystemTenants))
	for i := range managedSystemTenants {
		tenants[i] = managedSystemTenants[i].ToDomain()
	}

	return tenants, nil
}

func (m *ManagedSystemRepository) ListManagedSystems(ctx context.Context) ([]*domain.ManagedSystem, error) {
	listManagedSystems, err := m.queries.ListManagedSystems(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to list managed systems: %w", err)
	}

	managedSystems := make([]*domain.ManagedSystem, len(listManagedSystems))
	for i := range listManagedSystems {
		managedSystems[i] = listManagedSystems[i].ToDomain(m.logger)
	}

	return managedSystems, nil
}
