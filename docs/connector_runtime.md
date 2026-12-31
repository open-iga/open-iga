---
id: connector-runtime
title: Connector runtime
summary: open-iga runs each connector operation in a new WASM sandbox with 50 MiB of memory and 60 seconds; the connector gets only its scoped config and can reach the outside only through the host functions fetch and sendEmail.
---

## Purpose

The connector runtime runs connector code safely. A connector is code from outside open-iga, so the runtime gives it only what the admin approved and nothing more.

## Terms

- **Host**: open-iga, which runs the connector.
- **Host function**: a function that open-iga gives to the connector. There are two: `fetch` and `sendEmail`.
- **Operation**: one action on one resource, for example `entitlement.group.grant`.
- **Dispatch**: the one entry point of the connector. The SDK creates it and sends each call to the right operation.

## How it works

1. After approval, and on each start, open-iga downloads the module, checks its sha256 and compiles it in the background.
2. open-iga keeps the compiled module in memory, by URL and sha256.
3. For each operation, open-iga makes a new instance with its own memory and calls `dispatch`.
4. The input has the operation, the scoped config and the data: the tenant and, for a next page, the cursor.
5. The connector does its work through `fetch` and `sendEmail`.
6. The connector returns JSON. An output with an `error` field is a failure.
7. open-iga saves the result: the entitlements after `discover`, and the people after identity `list`.

## Rules and limits

- Each operation can use at most 50 MiB of memory and 60 seconds.
- The connector has no direct network access. All requests go through `fetch` (see `egress.md`).
- The connector gets only the config that the manifest declares for the operation, resolved for the running tenant (`<VAR>__<TENANT>`, then `<VAR>`, then the manifest `default` for optional config). An empty scoped variable does not fall back to `<VAR>` (see `connector-onboarding`).
- `sendEmail` sends a credentials email only to the identity of the operation. The connector cannot choose the recipient.
- The email uses a fixed template with these fields: `system`, `loginUrl`, `username`, `password`, `passwordChangeRequired` and `reason` (`reenabled` for an account that is enabled again).
- `sendEmail` fails if the operation has no identity or SMTP is not set (see `setup`). The connector gets only a result code, not the cause. open-iga logs the cause.
- Account `list` returns a `kind` for each account: `human` for the account of a person, `service` for the account of a workload.
- Never return a secret, for example a password, in the output. open-iga logs the output. Send credentials with `sendEmail`.
- The connector gets the real system time, so time-based request signing (for example AWS SigV4) works.
- The connector URL must stay available and its file must not change. open-iga downloads the module again on each start and checks the sha256. If the file changed, the connector does not load.
- If a compile fails, open-iga tries again on the next call to that connector.
- Every operation must be idempotent. open-iga can run an operation more than one time.

## Interfaces

- SDK: `fetch` and `sendEmail` in `@open-iga/connector-sdk`. Do not use the Extism globals directly.
- WASM: the `dispatch` export and the `openiga:manifest` custom section. The SDK makes both.

## Errors

| Error | Cause | What to do |
| ----- | ----- | ---------- |
| `connector not loaded` | The connector is not onboarded, or it was not compiled yet. | Onboard the connector. Check the start logs. |
| `connector not compiled` | The download, the sha256 check or the compile failed. | Check that the URL works and the file did not change. |
| `declares no operation` | The manifest does not declare the operation, or the operation's feature is disabled. | Declare the operation in the connector and onboard it again. If the feature is disabled, enable it in a release and onboard the connector again. Restarting Core does not apply the change. |

| `connector dispatch failed` | The connector returned an `error`, ran out of memory or ran longer than 60 seconds. | Read the message. Fix the connector. |
| `sendEmail` result code `1` | No identity, SMTP not set, or the payload is not valid. | Read the open-iga logs. |
