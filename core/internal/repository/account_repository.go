package repository

import (
	"context"
	"fmt"

	"github.com/google/uuid"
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
