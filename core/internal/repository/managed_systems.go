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

// CreateManagedSystemTenant serializes tenant creation per managed system, rejects normalized env suffix collisions,
// and returns the existing row with created=false when externalID already exists.
func (m *ManagedSystemRepository) CreateManagedSystemTenant(ctx context.Context, managedSystemID string, externalID string, name string) (tenant *domain.ManagedSystemTenant, created bool, err error) {
	id, err := uuid.Parse(managedSystemID)
	if err != nil {
		return nil, false, fmt.Errorf("%w: %s", domain.ErrManagedSystemNotFound, managedSystemID)
	}

	tx, err := m.pool.Begin(ctx)
	if err != nil {
		return nil, false, fmt.Errorf("begin managed system tenant transaction: %w", err)
	}
	defer m.rollback(ctx, tx)

	queries := m.queries.WithTx(tx)
	if err = lockManagedSystem(ctx, queries, id, managedSystemID); err != nil {
		return nil, false, err
	}

	existing, err := checkExistingTenantBeforeCreate(ctx, queries, id, externalID)
	if err != nil {
		return nil, false, err
	}

	if existing != nil {
		return existing, false, nil
	}

	row, err := queries.CreateManagedSystemTenant(ctx, db.CreateManagedSystemTenantParams{
		ManagedSystemID: id,
		ExternalID:      externalID,
		Name:            name,
	})
	if err != nil {
		return nil, false, toCreateTenantError(err, managedSystemID, name)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, false, fmt.Errorf("commit managed system tenant: %w", err)
	}

	return row.ToDomain(), true, nil
}

func lockManagedSystem(ctx context.Context, queries *db.Queries, id uuid.UUID, managedSystemID string) error {
	if _, err := queries.LockManagedSystem(ctx, id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("%w: %s", domain.ErrManagedSystemNotFound, managedSystemID)
		}

		return fmt.Errorf("lock managed system: %w", err)
	}

	return nil
}

func checkExistingTenantBeforeCreate(ctx context.Context, queries *db.Queries, managedSystemID uuid.UUID, externalID string) (*domain.ManagedSystemTenant, error) {
	rows, err := queries.ListManagedSystemTenants(ctx, managedSystemID)
	if err != nil {
		return nil, fmt.Errorf("list managed system tenants: %w", err)
	}

	tenants := make([]*domain.ManagedSystemTenant, len(rows))
	for i := range rows {
		tenant := rows[i].ToDomain()
		if tenant.ExternalId == externalID {
			return tenant, nil
		}

		tenants[i] = tenant
	}

	if err := domain.CheckTenantEnvSuffixCollision(tenants, externalID); err != nil {
		return nil, fmt.Errorf("check tenant env suffix collision: %w", err)
	}

	return nil, nil
}

func toCreateTenantError(err error, managedSystemID string, name string) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case pgForeignKeyViolation:
			return fmt.Errorf("%w: %s", domain.ErrManagedSystemNotFound, managedSystemID)
		case pgUniqueViolation:
			if pgErr.ConstraintName == "idx_unique_managed_system_tenant_name" {
				return fmt.Errorf("%w: %s", domain.ErrTenantNameExists, name)
			}
		}
	}

	return fmt.Errorf("failed to create managed system tenant: %w", err)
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
