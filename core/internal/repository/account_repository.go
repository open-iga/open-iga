package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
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

func (a *AccountRepository) UpsertDiscoveredAccount(ctx context.Context, tenantId uuid.UUID, resource string, listed domain.ListedAccount) (*domain.Account, error) {
	row, err := a.queries.UpsertDiscoveredAccount(ctx, db.UpsertDiscoveredAccountParams{
		TenantID:   tenantId,
		Resource:   resource,
		ExternalID: listed.AccountID,
		Email:      listed.Email,
		Enabled:    listed.Enabled,
		Kind:       db.AccountKind(listed.Kind),
	})
	if err != nil {
		return nil, fmt.Errorf("save account %q: %w", listed.AccountID, err)
	}

	return row.ToDomain(), nil
}

func (a *AccountRepository) ListIdentityDrift(ctx context.Context, seenSince time.Time) ([]domain.IdentityDriftFinding, error) {
	rows, err := a.queries.ListIdentityDrift(ctx, pgtype.Timestamptz{Time: seenSince, Valid: true, InfinityModifier: pgtype.Finite})
	if err != nil {
		return nil, fmt.Errorf("list identity drift: %w", err)
	}

	findings := make([]domain.IdentityDriftFinding, 0, len(rows))
	for _, row := range rows {
		findings = append(findings, row.ToDomain())
	}

	return findings, nil
}
