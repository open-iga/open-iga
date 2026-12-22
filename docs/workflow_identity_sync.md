---
id: workflow-identity-sync
title: Identity sync workflow
summary: The built-in identity-sync workflow reads the people of every source system and tenant, for example Personio, into the identities. It runs only as part of an identity drift run.
---

## Purpose

Identity sync imports the people of the HR systems into open-iga. Drift detection compares these people with the accounts in the sink systems. The first run is the backfill; the next runs keep the identities up to date.

## Terms

- **Source system**: a managed system with a source connector, for example Personio. It is the system of record for people.
- **Source person**: one person as a source tenant lists them, with a stable id in the source.
- **Identity**: a person in open-iga. People who sign in and people from a source are the same identities.
- **Identity source**: the link between an identity and a source person, with what the source says: the status, the manager and the metadata.
- **Sync target**: one identity resource of one source system in one tenant.

## How it works

1. An [identity drift](workflow_identity_drift.md) run starts the identity sync steps. The API does not show or start `identity-sync`.
2. open-iga lists the targets: each identity resource that declares `list`, of each source system, once per tenant.
3. open-iga makes one step per target. All steps start at the same time.
4. Each step calls the `list` operation of the connector, and calls it again with the cursor until the connector returns no cursor.
5. For each person of a page, open-iga saves the person in one transaction:
   1. If the source person is already linked, open-iga updates the first and last name of its identity.
   2. Else, if an identity has the same email, open-iga links the person to it.
   3. Else, open-iga creates an identity.
   4. open-iga saves the status, the manager id, the metadata and the time it saw the person.
6. The admin reads the result of each step with `getWorkflowRun` of the drift run.

## Rules and limits

- `identity-sync` is a built-in workflow. An admin cannot create, change or delete it. Only the built-in workflows exist.
- Identity sync reads only the identity resources of source connectors.
- `identity-sync` is internal. It has no schedule, and the API does not show or start it.
- An identity has at most one source person per source tenant.
- open-iga skips a person without an email and logs a warning. Example: a new hire who has no email yet.
- open-iga skips a new person whose email belongs to another person of the same tenant, and logs a warning. Example: a rehire with a new record and the old email.
- A sync does not change the email of a linked identity.
- A person who is gone from the source keeps their identity and link. The time open-iga last saw the person stays old.
- open-iga does not write to the source system.
- A connector that returns the same cursor two times fails the step.
- The `list` operation must be idempotent. Saving a page again only updates the rows.

## Interfaces

- API: `startWorkflow`, `getWorkflow` and `getWorkflowRun` with the name `identity-drift`. `getWorkflowRun` takes the id of the drift run.
- Connector: the `list` operation of each identity resource.

## Errors

| Error | Cause | What to do |
| ----- | ----- | ---------- |
| Step `failed` | The connector failed, it returned the same cursor two times, or it returned a status that is not `pending`, `active` or `inactive`. | Read the step `error`. Fix the connector or the system, then start a new run. |
| Warning log `skipped a source person ...` | The person has no email, or the person is new and another person of the tenant has the email. | Fix the record in the source system. The next run picks it up. |
