---
id: workflow-account-discovery
title: Account discovery workflow
summary: The built-in account-discovery workflow reads the accounts of every sink system and tenant, for example AWS IAM users, with their email, enabled state and kind, every day at midnight UTC by default, or when an admin starts it.
---

## Purpose

Account discovery reads the accounts that exist in the sink systems. Drift detection compares these accounts with the identities, to find accounts whose owner left and accounts that have no owner.

## Terms

- **Account**: a user in a sink system, for example an AWS IAM user, in one tenant.
- **Account kind**: `human` for the account of a person, `service` for the account of a workload. The connector decides the kind.
- **Discovery target**: one account resource of one managed system in one tenant.

## How it works

1. A run starts on the schedule, or when an admin calls `startWorkflow` with the name `account-discovery`.
2. open-iga lists the targets: each account resource that declares `list`, of each managed system, once per tenant.
3. open-iga makes one step per target. All steps start at the same time.
4. Each step calls the `list` operation of the connector, and calls it again with the cursor until the connector returns no cursor.
5. open-iga saves each account of a page with its id in the system, email, enabled state and kind. An account that is already saved gets the new values and the time open-iga last saw it.
6. The admin reads the result with `getWorkflowRun` and the returned run id.

## Rules and limits

- `account-discovery` is a built-in workflow. An admin cannot create, change or delete it. Only the built-in workflows exist.
- Account discovery reads only the account resources of sink connectors.
- The schedule is every day at midnight UTC (`0 0 0 * * *`). The schedule is set in the code. open-iga saves it at each start and replaces the saved one. The API cannot change or disable it. To run account discovery at another time, start it with `startWorkflow`.
- Only one account discovery run runs at a time. Other runs wait in a queue.
- An account is unique per tenant, resource and id in the system.
- open-iga saves an account also when it has no email or no owner. An empty email is saved as no email.
- Account discovery does not link an account to an identity. Drift finds the owner by email.
- An account that is gone from the system keeps its row. The time open-iga last saw it stays old.
- open-iga does not write to the sink system.
- A connector that returns the same cursor two times fails the step.
- The `list` operation must be idempotent. Saving a page again only updates the rows.

## Interfaces

- API: `startWorkflow`, `getWorkflowRun`, `getWorkflow` (all with the name `account-discovery`).
- Connector: the `list` operation of each account resource.

## Errors

| Error | Cause | What to do |
| ----- | ----- | ---------- |
| `204` on `startWorkflow` | No managed system has an account resource with `list`. | Onboard a sink connector with `list` first. |
| `404` on `startWorkflow` or `getWorkflow` | The name is not a built-in workflow. | Use `discovery`, `identity-sync`, `account-discovery` or `identity-drift`. |
| `500` `workflow engine is not ready` | The workflow engine has not started yet, for example the database is not reachable. | Wait, then try again. Check the database. |
| Step `failed` | The connector failed, or it returned the same cursor two times. | Read the step `error`. Fix the connector or the system, then start a new run. |
