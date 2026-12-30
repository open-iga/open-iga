---
id: workflow-identity-drift
title: Identity drift workflow
summary: The built-in identity-drift workflow syncs the people of the HR source and discovers the accounts of all sink systems, then reports the enabled human accounts whose owner left HR or that have no owner. Start it via the API or `open-iga drift run`.
---

## Purpose

Identity drift finds access that should not exist: accounts of people who left the company, and accounts that belong to nobody in HR. The admin reads the findings of a run as JSON.

## Terms

- **HR source**: the one source system, for example Personio, that lists the people of the company. See [Identity sync workflow](workflow_identity_sync.md).
- **Owner**: the person in HR with the same email as the account. The email match ignores case. An identity without an HR record is not an owner, for example a person who only signs in to the console.
- **Present owner**: an owner with at least one HR record that is `active` or `pending`, and that the identity sync of the run listed.
- **Finding**: one enabled human account with no present owner.
- **`owner_left`**: the account has an owner, but the owner is not present. The owner is `inactive` in HR, or the HR source no longer lists them.
- **`no_owner`**: no person in HR has the email of the account. An account without an email is always `no_owner`.

## How it works

1. An admin calls `startWorkflow` with the name `identity-drift`. open-iga returns the run id.
2. open-iga builds one run with the steps of [identity sync](workflow_identity_sync.md) and of [account discovery](workflow_account_discovery.md). All steps start at the same time.
3. When all steps succeed, the run finishes with the detection. open-iga compares the accounts with the people in HR:
   1. It reads only enabled human accounts that the run discovered.
   2. It removes each account that has a present owner.
   3. It labels each account that is left `owner_left` or `no_owner`.
4. open-iga saves the report as the output of the run.
5. The admin calls `getWorkflowRun` with the name `identity-drift` and the run id. When the run `status` is `succeeded`, `output` has the report:

```json
{
  "detectedAt": "2026-12-22T08:05:00Z",
  "findings": [
    {"type": "owner_left", "system": "aws", "tenant": "production", "resource": "iam-user", "externalId": "arn:aws:iam::123:user/bob", "email": "bob@acme.com"}
  ]
}
```

## Rules and limits

- `identity-drift` is a built-in workflow. It has no schedule. Only an admin starts it.
- open-iga supports only one HR source system. A run with two source systems does not start.
- A run starts only with one HR source system and at least one sink system with accounts. Without an HR source, all accounts are `no_owner`. Without a sink, the report has no findings. Both results are wrong, so open-iga does not start the run.
- If a step fails, the detection does not run and the run has no output. Missing data must not show up as false findings.
- Only enabled human accounts count. A disabled account gives no access. Service accounts are ignored.
- Only rows that the run saw count. An account that is gone from the sink is not a finding. A person that is gone from HR is not present.
- open-iga compares by email only. It does not compare entitlements.
- `identity-drift` is the only workflow that the API shows and starts.
- Only one drift run can be active. `startWorkflow` returns `409` while a drift run waits or runs.
- Only drift runs write identity sources and accounts, so no other run changes the rows during the detection.
- open-iga does not change any account. The report is read-only.
- The core compares the start time of the run with the time the database saved each row. The two clocks must be in sync.

## Interfaces

- API: `startWorkflow`, `getWorkflowRun`, `getWorkflow` (all with the name `identity-drift`). The report schema is `openapi-spec/schemas/identity-drift-report.yml`.
- CLI: `open-iga drift run [--env-file <path>] [--json]`. It loads the env file, opens the database in lean mode, launches the workflow engine, starts `identity-drift`, and waits until the run ends. No server is needed.
  - On success (exit code `0`, also with findings), `--json` prints the saved report JSON (empty `findings` is `[]`). Without `--json`, it prints one tab-separated line per finding (`type`, `system`, `tenant`, `resource`, `externalId`, `email`), or `no findings`.
  - If an interrupted run is still active, it waits and tries to start again.
- Connector: the `list` operation of each identity resource of the HR source, and of each account resource of the sink systems.

## Errors

| Error | Cause | What to do |
| ----- | ----- | ---------- |
| `500` `identity drift supports only one identity source system` on `startWorkflow` (or exit code `1` on `drift run`) | More than one source system has an identity resource with `list`. | Keep one HR source system. |
| `500` `identity drift needs an identity source system` on `startWorkflow` (or exit code `1` on `drift run`) | No system has an identity resource with `list`. | Add the connector of the HR source. |
| `500` `identity drift needs at least one system with accounts` on `startWorkflow` (or exit code `1` on `drift run`) | No system has an account resource with `list`. | Add at least one sink connector. |
| `409` `a run of the workflow is already active` on `startWorkflow` | A drift run waits or runs. | Wait until its `status` is `succeeded` or `failed`, then start a new run. `drift run` retries automatically. |
| `404` on `startWorkflow`, `getWorkflow` or `getWorkflowRun` | The name is not `identity-drift`. | Use `identity-drift`. |
| `500` `workflow engine is not ready` | The workflow engine has not started yet, for example the database is not reachable. | Wait, then try again. Check the database. |
| Step `failed`, run `failed`, no `output` (exit code `1` on `drift run`, nothing on stdout) | A connector of the HR source or of a sink failed. | Read the step `error`. Fix the connector or the system, then start a new run. |
| Run `failed`, all steps `succeeded`, no `output` (exit code `1` on `drift run`, nothing on stdout) | The detection failed, for example the database is not reachable. | Read the run `error`, then start a new run. |
| `drift run` fails with `launch workflow engine` | The workflow engine could not start, for example the database is not reachable. | Check `DATABASE_URL` and the database. |
