---
id: connector-cli
title: Connector CLI
summary: `open-iga connector inspect` lists the operations, config and endpoints of a local connector WASM module; `open-iga connector test` runs one operation of a local connector WASM module with the same runtime rules as `open-iga serve`, without a database, and prints the output and the emails as JSON.
---

## Purpose

Developers and LLMs test a connector before they publish it. The CLI runs the connector the same way as the core does in production, so a test that passes in the CLI passes in production.

## Terms

- **Operation**: `<kind>.<resource>.<action>`, for example `account-action.iam-user.list`. The kind is `account-action`, `entitlement` or `identity`.

## How it works

Run `open-iga connector inspect` first to find the operations and the config that the connector needs. It validates the manifest and runs no operation.

`open-iga connector test` runs an operation:

1. open-iga reads the env file given with `--env-file`. Env vars that are already set win.
2. open-iga reads the module from `--wasm` and validates its manifest. When the module's sha256 is already in the user cache (`open-iga/connector-manifests`), open-iga reuses the cached manifest and skips WASM validation.
3. open-iga checks that the required config is set and that the connector declares the operation.
4. open-iga compiles the module and runs the operation, the same as `open-iga serve` (see `connector-runtime`).
5. open-iga prints the result as JSON to stdout.

## Rules and limits

- No database and no core env vars are needed.
- The runtime rules are the same as in production: scoped config, the memory and time limits, and egress only over https to the declared endpoints on public addresses (see `egress`). The CLI has no option to relax them.
- To send the requests to a local emulator, make the hostnames resolve to it, the same as `local-dev/forward.ts` does.
- `sendEmail` sends nothing. The CLI records the email and prints it in `sentEmails`. Give the identity email with `--email-recipient`. Without it, `sendEmail` fails, the same as in production.
- The first run caches the validated manifest and the compiled module in the user cache directory. Repeat runs on an unchanged module reuse them.

## Interfaces

- CLI: `open-iga connector inspect --wasm <path> [--verbose]`
  - Output on success, to stdout: `{"name", "type", "description", "sha256", "allowedDomains", "config", "operations": [{"kind", "resource", "action", "description", "endpoints", "config"}]}`. The top-level `config` applies to all operations.
- CLI: `open-iga connector test --wasm <path> --kind <kind> --resource <resource> --action <action> [--input <json> | --input -] [--email-recipient <email>] [--env-file <path>] [--verbose]`
  - `--input` is the operation input as JSON. The default is `{}`. `-` reads it from stdin.
  - `--verbose` also prints the runtime info logs to stderr. Without it, stderr has only warnings and errors.
  - Output on success, to stdout: `{"output": <connector output>, "sentEmails": [{"to", "subject", "body"}]}`.
- Exit codes: `0` success, `1` error. On an error, stderr has the cause and what to do.
- The output is always JSON. With `--json`, stderr is also JSON lines: the logs, and the error as `{"error": "..."}`.
- Config: the connector config as env vars, or in the file given with `--env-file`.

## Errors

| Error | Cause | What to do |
| ----- | ----- | ---------- |
| `required config ... is not set` | The connector needs config that is not in the env. | Set the env var, or add it to the `--env-file` file. |
| `the connector declares no operation ...` | The kind, resource or action is wrong. | Use one of the operations that the error lists. |
| `is not a valid connector` | The file is not a WASM module, or its manifest is missing or not valid. | Build the connector with the connector SDK. |
| `--input is not valid JSON` | The input cannot be parsed. | Pass a JSON object. |
| `the operation failed: connector dispatch failed` | The connector returned an error, ran out of memory or ran longer than 60 seconds. | Read the message. Fix the connector or the input. |
| `egress blocked` in the output or the logs | The connector called a URL that the operation does not declare. | Declare the endpoint in the connector. |
