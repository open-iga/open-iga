-- name: UpsertAccount :one
INSERT INTO account (tenant_id, identity_id, external_id)
VALUES ($1, $2, $3)
ON CONFLICT (tenant_id, identity_id) DO UPDATE
SET updated_at = CURRENT_TIMESTAMP
WHERE account.external_id = EXCLUDED.external_id
RETURNING *;
