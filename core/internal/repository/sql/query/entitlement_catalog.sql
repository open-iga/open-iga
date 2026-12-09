-- name: GetEntitlementCatalog :one
SELECT sqlc.embed(entitlement_catalog), managed_system_tenant.managed_system_id
FROM entitlement_catalog
JOIN managed_system_tenant ON managed_system_tenant.id = entitlement_catalog.tenant_id
WHERE entitlement_catalog.id = $1
  AND managed_system_tenant.managed_system_id = $2
  AND entitlement_catalog.resource = $3;

-- name: UpsertEntitlementCatalog :one
INSERT INTO entitlement_catalog (tenant_id, resource, external_id, display_name, description, metadata)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (tenant_id, resource, external_id) DO UPDATE
SET display_name = EXCLUDED.display_name, description = EXCLUDED.description, metadata = EXCLUDED.metadata, last_seen_at = CURRENT_TIMESTAMP, updated_at = CURRENT_TIMESTAMP
RETURNING *, (SELECT managed_system_id FROM managed_system_tenant WHERE managed_system_tenant.id = entitlement_catalog.tenant_id)::uuid AS managed_system_id;

-- name: SearchEntitlementCatalog :many
-- query_pattern is the query with its LIKE wildcards escaped; query is the query as typed, for ranking.
SELECT sqlc.embed(entitlement_catalog), managed_system_tenant.managed_system_id, COUNT(*) OVER () AS total
FROM entitlement_catalog
JOIN managed_system_tenant ON managed_system_tenant.id = entitlement_catalog.tenant_id
WHERE (sqlc.narg('managed_system_id')::uuid IS NULL OR managed_system_tenant.managed_system_id = sqlc.narg('managed_system_id'))
  AND (sqlc.narg('tenant_id')::uuid IS NULL OR entitlement_catalog.tenant_id = sqlc.narg('tenant_id'))
  AND (sqlc.narg('resource')::text IS NULL OR entitlement_catalog.resource = sqlc.narg('resource'))
  AND (sqlc.narg('query_pattern')::text IS NULL OR entitlement_catalog.display_name ILIKE '%' || sqlc.narg('query_pattern')::text || '%' OR entitlement_catalog.external_id ILIKE '%' || sqlc.narg('query_pattern')::text || '%')
ORDER BY
  (entitlement_catalog.display_name ILIKE sqlc.narg('query_pattern')::text || '%' OR entitlement_catalog.external_id ILIKE sqlc.narg('query_pattern')::text || '%') DESC,
  GREATEST(word_similarity(sqlc.narg('query')::text, entitlement_catalog.display_name), word_similarity(sqlc.narg('query')::text, entitlement_catalog.external_id)) DESC,
  entitlement_catalog.display_name, entitlement_catalog.id
LIMIT sqlc.arg('page_size') OFFSET sqlc.arg('page_offset');
