---
id: workflow-account-discovery
title: Account discovery workflow
summary: The built-in account-discovery workflow reads the accounts of every sink system and tenant, for example AWS IAM users, with their email, enabled state and kind. It runs only as part of an identity drift run.
---

## Purpose

Account discovery reads the accounts that exist in the sink systems. Drift detection compares these accounts with the identities, to find accounts whose owner left and accounts that have no owner.

## Terms

- **Account**: a user in a sink system, for example an AWS IAM user, in one tenant.
- **Account kind**: `human` for the account of a person, `service` for the account of a workload. The connector decides the kind.
- **Discovery target**: one account resource of one managed system in one tenant.

## How it works

1. An [identity drift](workflow_identity_drift.md) run starts the account discovery steps. The API does not show or start `account-discovery`.
2. open-iga lists the targets: each account resource that declares `list`, of each managed system, once per tenant.
3. open-iga makes one step per target. All steps start at the same time.
4. Each step calls the `list` operation of the connector, and calls it again with the cursor until the connector returns no cursor.
5. open-iga saves each account of a page with its id in the system, email, enabled state and kind. An account that is already saved gets the new values and the time open-iga last saw it.
6. The admin reads the result of each step with `getWorkflowRun` of the drift run.

## Rules and limits

- `account-discovery` is a built-in workflow. An admin cannot create, change or delete it. Only the built-in workflows exist.
- Account discovery reads only the account resources of sink connectors.
- `account-discovery` is internal. It has no schedule, and the API does not show or start it.
- An account is unique per tenant, resource and id in the system.
- open-iga saves an account also when it has no email or no owner. An empty email is saved as no email.
- Account discovery does not link an account to an identity. Drift finds the owner by email.
- An account that is gone from the system keeps its row. The time open-iga last saw it stays old.
- open-iga does not write to the sink system.
- A connector that returns the same cursor two times fails the step.
- The `list` operation must be idempotent. Saving a page again only updates the rows.

## Interfaces

- API: `startWorkflow`, `getWorkflow` and `getWorkflowRun` with the name `identity-drift`. `getWorkflowRun` takes the id of the drift run.
- Connector: the `list` operation of each account resource.

## Errors

| Error | Cause | What to do |
| ----- | ----- | ---------- |
| Step `failed` | The connector failed, or it returned the same cursor two times. | Read the step `error`. Fix the connector or the system, then start a new run. |
