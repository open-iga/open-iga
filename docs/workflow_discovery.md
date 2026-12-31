---
id: workflow-discovery
title: Discovery workflow
summary: The built-in discovery workflow reads the entitlements of every managed system and tenant into the entitlement catalog. It does not run yet: it has no schedule, and the API does not show or start it.
---

## Purpose

Discovery fills the entitlement catalog. The catalog is the list of entitlements that open-iga knows, for example AWS IAM groups. Discovery keeps the catalog up to date with the systems.

## Terms

- **Entitlement**: a permission in a system that open-iga can grant, for example an IAM group.
- **Entitlement catalog**: the entitlements that open-iga knows, per tenant and resource.
- **Discovery target**: one entitlement resource of one managed system in one tenant.
- **Cursor**: a token that a connector returns when it has more pages.

## How it works

1. Nothing starts a discovery run yet. The steps below are what a run does.
2. open-iga lists the targets: each entitlement resource that declares `discover`, of each managed system, once per tenant.
3. open-iga makes one step per target. All steps start at the same time.
4. Each step calls the `discover` operation of the connector. open-iga saves each page into the catalog and calls `discover` again with the cursor, until the connector returns no cursor.
5. The admin reads the catalog with `searchEntitlements`.

## Rules and limits

- `discovery` is a built-in workflow. An admin cannot create, change or delete it. Only the built-in workflows exist.
- Discovery reads only entitlements of sink connectors. The [identity sync workflow](workflow_identity_sync.md) reads identities from source connectors, and the [account discovery workflow](workflow_account_discovery.md) reads accounts from sink connectors.
- `discovery` is disabled by its feature flag. It has no schedule, and the API does not show or start it.
- A failed step does not stop the other steps. A failed step is not retried.
- If no managed system has an entitlement resource with `discover`, open-iga does not start a run.
- open-iga adds and updates entitlements in the catalog. It does not remove an entitlement that is gone from the system.
- A connector that returns the same cursor two times fails the step.
- The `discover` operation must be idempotent. open-iga can run it again after a crash.

## Interfaces

- API: `searchEntitlements`.
- Connector: the `discover` operation of each entitlement resource.

## Errors

| Error | Cause | What to do |
| ----- | ----- | ---------- |
| Step `failed` | The connector failed, or it returned the same cursor two times. | Read the step `error`. Fix the connector or the system, then start a new run. |
