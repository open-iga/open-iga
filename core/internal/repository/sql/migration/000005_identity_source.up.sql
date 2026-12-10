CREATE TYPE source_identity_status AS ENUM ('pending', 'active', 'inactive');

-- A person as a source system of record lists them, linked to the core identity
CREATE TABLE identity_source (
    id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    identity_id         uuid REFERENCES identity(id) NOT NULL,
    tenant_id           uuid REFERENCES managed_system_tenant(id) NOT NULL,
    -- the person's stable id in the source, never the email
    external_id         VARCHAR(255)           NOT NULL,
    status              source_identity_status NOT NULL,
    -- external id of the manager in the same source
    manager_external_id VARCHAR(255),
    metadata            JSONB                  NOT NULL DEFAULT '{}',
    -- set on every sync run that finds it; a row a complete run did not find is stale
    last_seen_at        TIMESTAMPTZ(6)         NOT NULL DEFAULT CURRENT_TIMESTAMP,
    created_at          TIMESTAMPTZ(6)         DEFAULT CURRENT_TIMESTAMP,
    updated_at          TIMESTAMPTZ(6)         DEFAULT CURRENT_TIMESTAMP
);
CREATE UNIQUE INDEX idx_unique_identity_source ON identity_source(tenant_id, external_id);
CREATE UNIQUE INDEX idx_unique_identity_source_identity ON identity_source(identity_id, tenant_id);
