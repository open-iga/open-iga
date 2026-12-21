-- name: UpsertDiscoveredAccount :one
-- An empty email is saved as NULL, so drift does not match it to an identity.
INSERT INTO account (tenant_id, resource, external_id, email, enabled, kind)
VALUES ($1, $2, $3, NULLIF(sqlc.arg('email')::text, ''), $4, $5)
ON CONFLICT (tenant_id, resource, external_id) DO UPDATE
SET email        = EXCLUDED.email,
    enabled      = EXCLUDED.enabled,
    kind         = EXCLUDED.kind,
    last_seen_at = CURRENT_TIMESTAMP,
    updated_at   = CURRENT_TIMESTAMP
RETURNING *;
