-- name: GetIdentitySourceByExternalId :one
SELECT * FROM identity_source
WHERE tenant_id = $1
  AND external_id = $2;

-- name: UpsertIdentitySource :one
-- A source person keeps the identity it was first linked to; a sync only refreshes what the source says.
INSERT INTO identity_source (identity_id, tenant_id, external_id, status, manager_external_id, metadata)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (tenant_id, external_id) DO UPDATE
SET status              = EXCLUDED.status,
    manager_external_id = EXCLUDED.manager_external_id,
    metadata            = EXCLUDED.metadata,
    last_seen_at        = CURRENT_TIMESTAMP,
    updated_at          = CURRENT_TIMESTAMP
RETURNING *;
