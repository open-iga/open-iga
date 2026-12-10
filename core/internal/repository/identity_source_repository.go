package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/open-iga/core/internal/domain"
	"github.com/open-iga/core/internal/repository/db"
)

const identitySourceIdentityIndex = "idx_unique_identity_source_identity"

// SaveSourceIdentity saves one person of a source tenant in one transaction. A person seen before keeps its identity and
// gets its name updated; a new person is linked to the identity with its email, which is created when there is none.
func (i *IdentityRepository) SaveSourceIdentity(ctx context.Context, tenantId uuid.UUID, person domain.SourceIdentity) error {
	metadata, err := toMetadataJSON(person.Metadata)
	if err != nil {
		return err
	}

	tx, err := i.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin source identity transaction: %w", err)
	}
	defer i.rollback(ctx, tx)

	queries := i.queries.WithTx(tx)
	identityId, err := saveSourcePersonIdentity(ctx, queries, tenantId, person)
	if err != nil {
		return err
	}

	_, err = queries.UpsertIdentitySource(ctx, db.UpsertIdentitySourceParams{
		IdentityID:        identityId,
		TenantID:          tenantId,
		ExternalID:        person.IdentityID,
		Status:            db.SourceIdentityStatus(person.Status),
		ManagerExternalID: pgtype.Text{String: person.ManagerID, Valid: person.ManagerID != ""},
		Metadata:          metadata,
	})
	if err != nil {
		return toSaveIdentitySourceError(err, person)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit source identity %s: %w", person.IdentityID, err)
	}

	return nil
}

// saveSourcePersonIdentity returns the identity of the person: the linked one, else the one with the email, else a new one.
func saveSourcePersonIdentity(ctx context.Context, queries *db.Queries, tenantId uuid.UUID, person domain.SourceIdentity) (uuid.UUID, error) {
	firstName := pgtype.Text{String: person.Firstname, Valid: true}
	lastName := pgtype.Text{String: person.Lastname, Valid: true}

	linked, err := queries.GetIdentitySourceByExternalId(ctx, db.GetIdentitySourceByExternalIdParams{TenantID: tenantId, ExternalID: person.IdentityID})
	if err == nil {
		if err := queries.UpdateIdentityName(ctx, db.UpdateIdentityNameParams{ID: linked.IdentityID, FirstName: firstName, LastName: lastName}); err != nil {
			return uuid.Nil, fmt.Errorf("update identity of source person %s: %w", person.IdentityID, err)
		}

		return linked.IdentityID, nil
	}

	if !errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, fmt.Errorf("get source person %s: %w", person.IdentityID, err)
	}

	identity, err := queries.UpsertIdentity(ctx, db.UpsertIdentityParams{FirstName: firstName, LastName: lastName, Type: db.IdentityTypeUser, Email: person.Email})
	if err != nil {
		return uuid.Nil, fmt.Errorf("save identity of source person %s: %w", person.IdentityID, err)
	}

	return identity.ID, nil
}

func toSaveIdentitySourceError(err error, person domain.SourceIdentity) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == pgUniqueViolation && pgErr.ConstraintName == identitySourceIdentityIndex {
		return fmt.Errorf("%w: person %s, email %s", domain.ErrIdentityLinkedToOtherSourcePerson, person.IdentityID, person.Email)
	}

	return fmt.Errorf("save source person %s: %w", person.IdentityID, err)
}

func toMetadataJSON(metadata domain.Metadata) ([]byte, error) {
	if metadata == nil {
		return []byte("{}"), nil
	}

	raw, err := json.Marshal(metadata)
	if err != nil {
		return nil, fmt.Errorf("marshal metadata: %w", err)
	}

	return raw, nil
}

func (i *IdentityRepository) rollback(ctx context.Context, tx pgx.Tx) {
	if err := tx.Rollback(ctx); err != nil && !errors.Is(err, pgx.ErrTxClosed) {
		i.logger.Error("failed to roll back source identity transaction", "error", err)
	}
}
