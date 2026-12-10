## Diagram

```mermaid
erDiagram

    account {
        id uuid PK "not null"
        identity_id uuid FK "not null"
        tenant_id uuid FK "not null"
        enabled boolean "not null"
        metadata jsonb "not null"
        external_id character_varying "null"
        created_at timestamp_with_time_zone "null"
        updated_at timestamp_with_time_zone "null"
    }

    account_entitlement {
        id uuid PK "not null"
        account_id uuid FK "not null"
        entitlement_catalog_id uuid FK "not null"
        metadata jsonb "not null"
        external_id character_varying "null"
        created_at timestamp_with_time_zone "null"
        updated_at timestamp_with_time_zone "null"
    }

    entitlement_catalog {
        id uuid PK "not null"
        tenant_id uuid FK "not null"
        display_name character_varying "not null"
        external_id character_varying "not null"
        resource character_varying "not null"
        metadata jsonb "not null"
        last_seen_at timestamp_with_time_zone "not null"
        description text "null"
        created_at timestamp_with_time_zone "null"
        updated_at timestamp_with_time_zone "null"
    }

    identity {
        id uuid PK "not null"
        email character_varying "not null"
        type identity_type "not null"
        first_name character_varying "null"
        last_name character_varying "null"
        created_at timestamp_with_time_zone "null"
        updated_at timestamp_with_time_zone "null"
    }

    identity_role {
        id uuid PK "not null"
        identity_id uuid FK "not null"
        role_id uuid FK "not null"
    }

    identity_source {
        id uuid PK "not null"
        identity_id uuid FK "not null"
        tenant_id uuid FK "not null"
        external_id character_varying "not null"
        metadata jsonb "not null"
        status source_identity_status "not null"
        last_seen_at timestamp_with_time_zone "not null"
        manager_external_id character_varying "null"
        created_at timestamp_with_time_zone "null"
        updated_at timestamp_with_time_zone "null"
    }

    managed_system {
        id uuid PK "not null"
        connector_hash character_varying "not null"
        name character_varying "not null"
        type connector_type "not null"
        connector_spec jsonb "not null"
        connector_url text "not null"
        created_at timestamp_with_time_zone "null"
        updated_at timestamp_with_time_zone "null"
    }

    managed_system_tenant {
        id uuid PK "not null"
        managed_system_id uuid FK "not null"
        external_id character_varying "not null"
        name character_varying "not null"
        created_at timestamp_with_time_zone "null"
        updated_at timestamp_with_time_zone "null"
    }

    role {
        id uuid PK "not null"
        name character_varying "not null"
        created_at timestamp_with_time_zone "null"
    }

    session {
        id uuid PK "not null"
        identity_id uuid FK "not null"
        active boolean "not null"
        session_id character_varying "not null"
        expires_at timestamp_with_time_zone "not null"
        created_at timestamp_with_time_zone "null"
    }

    workflow_definition {
        name character_varying PK "not null"
        definition jsonb "not null"
        created_at timestamp_with_time_zone "null"
        updated_at timestamp_with_time_zone "null"
    }

    account ||--o{ account_entitlement : "account_entitlement(account_id) -> account(id)"
    entitlement_catalog ||--o{ account_entitlement : "account_entitlement(entitlement_catalog_id) -> entitlement_catalog(id)"
    identity ||--o{ account : "account(identity_id) -> identity(id)"
    identity ||--o{ identity_role : "identity_role(identity_id) -> identity(id)"
    identity ||--o{ identity_source : "identity_source(identity_id) -> identity(id)"
    identity ||--o{ session : "session(identity_id) -> identity(id)"
    managed_system ||--o{ managed_system_tenant : "managed_system_tenant(managed_system_id) -> managed_system(id)"
    managed_system_tenant ||--o{ account : "account(tenant_id) -> managed_system_tenant(id)"
    managed_system_tenant ||--o{ entitlement_catalog : "entitlement_catalog(tenant_id) -> managed_system_tenant(id)"
    managed_system_tenant ||--o{ identity_source : "identity_source(tenant_id) -> managed_system_tenant(id)"
    role ||--o{ identity_role : "identity_role(role_id) -> role(id)"
```

## Indexes

### `account`

- `account_pkey`
- `idx_unique_account`

### `account_entitlement`

- `account_entitlement_pkey`
- `idx_unique_account_entitlement`

### `entitlement_catalog`

- `entitlement_catalog_pkey`
- `idx_entitlement_catalog_display_name_trgm`
- `idx_entitlement_catalog_external_id_trgm`
- `idx_unique_entitlement_catalog`

### `identity`

- `identity_email_key`
- `identity_pkey`

### `identity_role`

- `identity_role_pkey`
- `idx_unique_identity_role`

### `identity_source`

- `identity_source_pkey`
- `idx_unique_identity_source`
- `idx_unique_identity_source_identity`

### `managed_system`

- `managed_system_name_key`
- `managed_system_pkey`

### `managed_system_tenant`

- `idx_unique_managed_system_tenant`
- `idx_unique_managed_system_tenant_name`
- `managed_system_tenant_pkey`

### `role`

- `role_name_key`
- `role_pkey`

### `session`

- `idx_session_identity_id`
- `idx_unique_session`
- `session_pkey`
- `session_session_id_key`

### `workflow_definition`

- `workflow_definition_pkey`
