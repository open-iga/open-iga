-- name: GetAccount :one
SELECT * FROM account
WHERE tenant_id = $1
  AND identity_id = $2;

-- name: UpsertAccount :one
INSERT INTO account (tenant_id, identity_id, external_id)
VALUES ($1, $2, $3)
ON CONFLICT (tenant_id, identity_id) DO UPDATE
SET updated_at = CURRENT_TIMESTAMP
WHERE account.external_id = EXCLUDED.external_id
RETURNING *;
