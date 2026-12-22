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

-- name: ListIdentityDrift :many
-- Enabled human accounts seen since seen_since whose owner left the HR source or that have no owner.
-- hr_owner has one row per email of a person in HR. is_present is true when one of their HR records is not inactive and was listed since seen_since.
WITH hr_owner AS (SELECT lower(identity.email) AS email,
                         bool_or(identity_source.status <> 'inactive' AND identity_source.last_seen_at >= sqlc.arg('seen_since')) AS is_present
                  FROM identity
                           JOIN identity_source ON identity_source.identity_id = identity.id
                  GROUP BY lower(identity.email))
SELECT managed_system.name AS system_name,
       managed_system_tenant.name AS tenant_name,
       account.resource,
       account.external_id,
       COALESCE(account.email, '')::text AS email,
       (CASE WHEN hr_owner.email IS NULL THEN 'no_owner' ELSE 'owner_left' END)::text AS drift_type
FROM account
         JOIN managed_system_tenant ON managed_system_tenant.id = account.tenant_id
         JOIN managed_system ON managed_system.id = managed_system_tenant.managed_system_id
         LEFT JOIN hr_owner ON hr_owner.email = lower(account.email)
WHERE account.kind = 'human'
  AND account.enabled
  AND account.last_seen_at >= sqlc.arg('seen_since')
  AND hr_owner.is_present IS NOT TRUE
ORDER BY managed_system.name, managed_system_tenant.name, account.resource, account.external_id;
