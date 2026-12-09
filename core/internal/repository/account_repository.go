package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/open-iga/core/internal/domain"
	"github.com/open-iga/core/internal/repository/db"
)

type AccountRepository struct {
	queries *db.Queries
}

func NewAccountRepository(queries *db.Queries) *AccountRepository {
	return &AccountRepository{queries: queries}
}

func (a *AccountRepository) GetAccount(ctx context.Context, tenantId uuid.UUID, identityId uuid.UUID) (*domain.Account, error) {
	row, err := a.queries.GetAccount(ctx, db.GetAccountParams{TenantID: tenantId, IdentityID: identityId})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("%w: identity %s on tenant %s", domain.ErrAccountNotFound, identityId, tenantId)
		}

		return nil, fmt.Errorf("failed to get account: %w", err)
	}

	return row.ToDomain(), nil
}

func (a *AccountRepository) UpsertAccount(ctx context.Context, tenantId uuid.UUID, identityId uuid.UUID, externalId string) (*domain.Account, error) {
	row, err := a.queries.UpsertAccount(ctx, db.UpsertAccountParams{
		TenantID:   tenantId,
		IdentityID: identityId,
		ExternalID: pgtype.Text{String: externalId, Valid: true},
	})
	if err != nil {
		// No row comes back when the identity already has an account with another id: it is never overwritten.
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("%w: tenant %s, identity %s", domain.ErrAccountConflict, tenantId, identityId)
		}

		return nil, fmt.Errorf("failed to save account: %w", err)
	}

	return row.ToDomain(), nil
}
