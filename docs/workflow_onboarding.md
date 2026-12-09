---
id: workflow-onboarding
title: Onboarding workflow
summary: An admin defines an onboarding workflow of steps that create accounts and grant entitlements on managed systems, then starts a run for one identity; steps can depend on other steps and can wait at a gate for a manual continue.
---

## Purpose

An onboarding workflow gives a new person the accounts and entitlements they need. The admin defines the steps one time and starts a run for each person.

## Terms

- **Workflow**: a named list of steps with the type `onboarding`.
- **Run**: one execution of a workflow for one identity.
- **Step**: one connector operation. The `kind` is `account-action` (create an account) or `entitlement` (grant an entitlement).
- **`after`**: the names of earlier steps that must succeed before this step starts.
- **Gate**: a step with `gate: true` waits until someone continues it.

## How it works

1. The admin calls `createWorkflow` with a name, the type `onboarding` and the steps. Each step names the `system`, `resource` and `kind`, and an `entitlement` id for a grant.
2. open-iga validates the workflow against the managed systems and saves it. It sets the action from the kind: `account-action` runs `create`, `entitlement` runs `grant`.
3. The admin calls `startWorkflow` with the `identityId`. open-iga returns the run id.
4. All steps start at the same time. Each step waits for its `after` steps, then for its gate, then calls the connector.
5. After a `create` step, open-iga saves the account id. Later steps on the same system and tenant use it.
6. The admin reads the step status with `getWorkflowRun`, and continues a gated step with `continueWorkflowStep`.

## Rules and limits

- `createWorkflow` accepts only the type `onboarding`.
- Workflow and step names cannot be empty and cannot contain `/`. Step names are unique in a workflow.
- A step can list only earlier steps in `after`. Steps without `after` run in parallel, also when they come later in the list.
- A grant step needs the account. Put the create step of the same system and tenant in its `after`. If not, the grant can run first and fail because the account does not exist.
- A grant step needs an `entitlement` id from the catalog. A create step cannot have one. Run discovery first to fill the catalog.
- The system must declare the resource and the action in its manifest.
- If a system has more than one tenant, the step must name the `tenant`, unless the entitlement already tells which tenant.
- Two create steps cannot create an account on the same system and tenant.
- A run needs an identity that exists.
- A gated step waits at most 30 days, then fails.
- A failed step is not retried. Each step that depends on it gets the status `blocked`.
- open-iga saves only the result of `create`. It does not save the result of `grant` yet.
- Every connector operation must be idempotent. open-iga can run a step again after a crash.

## Interfaces

- API: `createWorkflow`, `getWorkflow`, `startWorkflow`, `getWorkflowRun`, `continueWorkflowStep`. All need the role `admin`.
- Step status in `getWorkflowRun`: `pending`, `gated`, `succeeded`, `failed`, `blocked`.

## Errors

| Error | Cause | What to do |
| ----- | ----- | ---------- |
| `400` on `createWorkflow` | The workflow is not valid, or a system, resource, action, tenant or entitlement does not exist. | Read the message and fix the step. |
| `409` on `createWorkflow` | A workflow with the same name exists. | Use another name. |
| `400` on `startWorkflow` | `identityId` is missing or is not a UUID. | Send a valid `identityId`. |
| `404` on `startWorkflow` | The workflow or the identity does not exist. | Check the name and the identity id. |
| `404` on `getWorkflowRun` or `continueWorkflowStep` | The run does not exist, or it belongs to another workflow. | Check the workflow name and the run id. |
| `409` on `continueWorkflowStep` | The step is not waiting at a gate, or open-iga could not read the gate state in time. | If the step status is `gated`, try again. If not, continue only a step with the status `gated`. |
| `500` `workflow engine is not ready` | The workflow engine has not started yet, for example the database is not reachable. | Wait, then try again. Check the database. |
| Step `failed` | The connector failed, or the gate waited 30 days. | Read the step `error`. Fix the cause, then start a new run. |
| Step `blocked` | A step in `after` failed. | Fix the failed step, then start a new run. |
