---
id: workflow-discovery
title: Discovery workflow
summary: The built-in discovery workflow reads the entitlements of every managed system and tenant into the entitlement catalog, every day at midnight UTC by default, or when an admin starts it.
---

## Purpose

Discovery fills the entitlement catalog. The catalog is the list of entitlements, for example AWS IAM groups, that onboarding workflows can grant. Discovery keeps the catalog up to date with the systems.

## Terms

- **Entitlement**: a permission in a system that open-iga can grant, for example an IAM group.
- **Entitlement catalog**: the entitlements that open-iga knows, per tenant and resource.
- **Discovery target**: one entitlement resource of one managed system in one tenant.
- **Cursor**: a token that a connector returns when it has more pages.

## How it works

1. A run starts on the schedule, or when an admin calls `startWorkflow` with the name `discovery`.
2. open-iga lists the targets: each entitlement resource of each managed system, once per tenant.
3. open-iga makes one step per target. All steps start at the same time.
4. Each step calls the `discover` operation of the connector. open-iga saves each page into the catalog and calls `discover` again with the cursor, until the connector returns no cursor.
5. For a run started with `startWorkflow`, the admin reads the result with `getWorkflowRun` and the returned run id. The admin reads the catalog with `searchEntitlements`.

## Rules and limits

- `discovery` is a built-in workflow. An admin cannot create, change or delete it, and cannot create another workflow with the name `discovery`.
- Discovery reads only entitlements of sink connectors. The [identity sync workflow](workflow_identity_sync.md) reads identities from source connectors.
- The default schedule is every day at midnight UTC (`0 0 0 * * *`). The cron has a seconds field first and uses UTC.
- An admin can change or disable the schedule. open-iga sets the default only when there is no schedule, so it does not overwrite a change.
- Only one discovery run runs at a time. Other runs wait in a queue.
- A discovery step has no gate.
- open-iga does not return the run id of a scheduled run, and the API cannot list runs. So the admin cannot follow a scheduled run. To follow a run, start it with `startWorkflow`.
- If no managed system has an entitlement resource, open-iga does not start a run.
- open-iga adds and updates entitlements in the catalog. It does not remove an entitlement that is gone from the system.
- A connector that returns the same cursor two times fails the step.
- The `discover` operation must be idempotent. open-iga can run it again after a crash.

## Interfaces

- API: `startWorkflow`, `getWorkflowRun`, `getWorkflow`, `setWorkflowSchedule` (all with the name `discovery`), `searchEntitlements`.
- Connector: the `discover` operation of each entitlement resource.

## Errors

| Error | Cause | What to do |
| ----- | ----- | ---------- |
| `204` on `startWorkflow` | No managed system has an entitlement resource. | Onboard a sink connector first. |
| `400` on `setWorkflowSchedule` | The cron is not valid. | Use a cron with six fields, seconds first. |
| `500` `workflow engine is not ready` | The workflow engine has not started yet, for example the database is not reachable. | Wait, then try again. Check the database. |
| Step `failed` | The connector failed, or it returned the same cursor two times. | Read the step `error`. Fix the connector or the system, then start a new run. |
