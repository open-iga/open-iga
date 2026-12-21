-- A source is a system of record the core reads identities from; a sink is a system the core provisions into
CREATE TYPE connector_type AS ENUM ('source', 'sink');

-- A managed system is an external target, onboarded with a WASM connector
CREATE TABLE managed_system (
    id              uuid PRIMARY KEY    DEFAULT gen_random_uuid(),
    name            VARCHAR(255) UNIQUE NOT NULL,
    type            connector_type      NOT NULL,
    connector_url   TEXT                NOT NULL,
    connector_hash  VARCHAR(64)         NOT NULL,
    connector_spec  JSONB               NOT NULL,
    created_at      TIMESTAMPTZ(6)      DEFAULT CURRENT_TIMESTAMP,
    updated_at      TIMESTAMPTZ(6)      DEFAULT CURRENT_TIMESTAMP
);

-- A tenant/scope within a managed system: a Keycloak realm, etc.
-- Every system has one or more; a single-tenant system (e.g. one AWS account) has exactly one.
CREATE TABLE managed_system_tenant (
    id                uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    managed_system_id uuid REFERENCES managed_system(id) NOT NULL,
    -- tenant id in the target system (realm name, account id, ...)
    external_id       VARCHAR(255)   NOT NULL,
    name              VARCHAR(255)   NOT NULL,
    created_at        TIMESTAMPTZ(6) DEFAULT CURRENT_TIMESTAMP,
    updated_at        TIMESTAMPTZ(6) DEFAULT CURRENT_TIMESTAMP
);
CREATE UNIQUE INDEX idx_unique_managed_system_tenant ON managed_system_tenant(managed_system_id, external_id);
CREATE UNIQUE INDEX idx_unique_managed_system_tenant_name ON managed_system_tenant(managed_system_id, name);

-- The entitlement catalog: what each connector resource of a system tenant can grant, as found by discovery
CREATE TABLE entitlement_catalog (
    id                uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id         uuid REFERENCES managed_system_tenant(id) NOT NULL,
    -- connector resource that offers it
    resource     VARCHAR(255)     NOT NULL,
    -- entitlement id in the target system, sent by grant and revoke
    external_id  VARCHAR(255)     NOT NULL,
    display_name VARCHAR(255)     NOT NULL,
    description  TEXT,
    metadata     JSONB            NOT NULL DEFAULT '{}',
    -- set on every discovery run that finds it; a row a complete run did not find is stale
    last_seen_at TIMESTAMPTZ(6)   NOT NULL DEFAULT CURRENT_TIMESTAMP,
    created_at   TIMESTAMPTZ(6)   DEFAULT CURRENT_TIMESTAMP,
    updated_at   TIMESTAMPTZ(6)   DEFAULT CURRENT_TIMESTAMP
);
CREATE UNIQUE INDEX idx_unique_entitlement_catalog ON entitlement_catalog(tenant_id, resource, external_id);
-- Trigram indexes make the substring search (ILIKE '%text%') on name and external id use an index
CREATE EXTENSION IF NOT EXISTS pg_trgm;
CREATE INDEX idx_entitlement_catalog_display_name_trgm ON entitlement_catalog USING GIN (display_name gin_trgm_ops);
CREATE INDEX idx_entitlement_catalog_external_id_trgm ON entitlement_catalog USING GIN (external_id gin_trgm_ops);

-- A human account belongs to a person, a service account to a workload
CREATE TYPE account_kind AS ENUM ('human', 'service');

-- An account on a system tenant, as account discovery finds it. Drift finds its owner by email.
CREATE TABLE account (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id    uuid REFERENCES managed_system_tenant(id) NOT NULL,
    -- connector resource that holds it
    resource     VARCHAR(255)     NOT NULL,
    -- account id in the target system
    external_id  VARCHAR(255)     NOT NULL,
    email        VARCHAR(255),
    enabled      BOOLEAN          NOT NULL,
    kind         account_kind     NOT NULL,
    metadata     JSONB            NOT NULL DEFAULT '{}',
    -- set on every discovery run that finds it; a row a complete run did not find is stale
    last_seen_at TIMESTAMPTZ(6)   NOT NULL DEFAULT CURRENT_TIMESTAMP,
    created_at   TIMESTAMPTZ(6)   DEFAULT CURRENT_TIMESTAMP,
    updated_at   TIMESTAMPTZ(6)   DEFAULT CURRENT_TIMESTAMP
);
CREATE UNIQUE INDEX idx_unique_account ON account(tenant_id, resource, external_id);

-- An entitlement assigned to an account
CREATE TABLE account_entitlement (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    account_id     uuid REFERENCES account(id) NOT NULL,
    entitlement_catalog_id uuid REFERENCES entitlement_catalog(id) NOT NULL,
    external_id    VARCHAR(255),
    metadata       JSONB            NOT NULL DEFAULT '{}',
    created_at     TIMESTAMPTZ(6)   DEFAULT CURRENT_TIMESTAMP,
    updated_at     TIMESTAMPTZ(6)   DEFAULT CURRENT_TIMESTAMP
);
CREATE UNIQUE INDEX idx_unique_account_entitlement ON account_entitlement(account_id, entitlement_catalog_id);
