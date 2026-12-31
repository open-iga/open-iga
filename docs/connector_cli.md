---
id: connector-cli
title: Connector CLI
summary: `open-iga connector inspect` lists the operations, config, endpoints and sha256 of a connector WASM module from a local file or a verified HTTPS URL; `open-iga connector test` runs one operation of a connector WASM module with the same runtime rules as `open-iga serve`, without a database, and prints the output and the emails as JSON.
---

## Purpose

Developers and LLMs test a connector before they publish it, or inspect a published connector before onboarding it. The CLI runs the connector the same way as the core does in production, except that `connector test` can also run operations of disabled features.

## Terms

- **Operation**: `<kind>.<resource>.<action>`, for example `account-action.iam-user.list`. The kind is `account-action`, `entitlement` or `identity`.

## How it works

Run `open-iga connector inspect` first to find the operations and the config of a connector. Pass `--wasm` for a local file, or `--url` and `--sha` for an HTTPS URL. It validates the manifest, shows only the operations of the enabled features, and runs no operation.

For `--url`, pass `--sha` with the 64-character hex sha256 from the publisher (for the open-iga connectors, the `.wasm.hash.txt` file of the GitHub release). open-iga downloads the module over HTTPS (up to 32 MiB), blocks non-public addresses, and verifies the sha256 before reading, caching or running the module, the same as connector onboarding (see `connector-onboarding`).

`open-iga connector test` runs any declared operation, including operations of disabled features:

1. open-iga reads the env file given with `--env-file`. Env vars that are already set win.
2. open-iga reads the module from `--wasm`, or downloads and verifies it from `--url` with `--sha`, and validates its manifest. When the module's sha256 is already in the user cache (`open-iga/connector-manifests`), open-iga reuses the cached manifest and skips WASM validation.
3. open-iga checks that the required config is set and that the connector declares the operation.
4. open-iga compiles the module and runs the operation, the same as `open-iga serve` (see `connector-runtime`).
5. open-iga prints the result as JSON to stdout.

## Rules and limits

- `connector inspect` and `connector test` need no database and no core env vars. `connector add` saves the connector as a managed system, validates required config per tenant, and needs `DATABASE_URL` (see `connector-onboarding`).
- `connector inspect`, `connector test` and `connector add` accept either `--wasm` or `--url`, not both. `--url` requires `--sha` (bare 64-character hex sha256 from the publisher), HTTPS on a public address, and a module up to 32 MiB. `--sha` cannot be used with `--wasm`.
- Use `--wasm` only for a connector that you built yourself. open-iga trusts the local file and does not check it against a sha256 from the publisher. For a connector from the internet, use `--url` with `--sha`; do not download it and pass it with `--wasm`.
- A local connector added with `connector add --wasm` must stay at the same path and must not change after it is added. Later commands read the file from that path and check its sha256.
- On a sha256 mismatch, open-iga rejects the module before reading, caching or running it, and does not print the calculated sha256.
- The runtime rules are the same as in production: scoped config, the memory and time limits, and egress only over https to the declared endpoints on public addresses (see `egress`). The CLI has no option to relax them.
- To send the requests to a local emulator, make the hostnames resolve to it, the same as `local-dev/forward.ts` does.
- `sendEmail` sends nothing. The CLI records the email and prints it in `sentEmails`. Give the identity email with `--email-recipient`. Without it, `sendEmail` fails, the same as in production.
- The first run caches the validated manifest and the compiled module in the user cache directory. Repeat runs on an unchanged module reuse them.

## Interfaces

- CLI: `open-iga connector inspect (--wasm <path> | --url <https-url> --sha <sha256>) [--verbose]`
  - Pass either `--wasm` or `--url` with `--sha`, not both.
  - `--sha` is the 64-character hex sha256 from the publisher (for the open-iga connectors, the `.wasm.hash.txt` file of the GitHub release).
  - Output on success, to stdout: `{"name", "type", "description", "sha256", "allowedDomains", "config", "operations": [{"kind", "resource", "action", "description", "endpoints", "config"}]}`. The top-level `config` applies to all operations.
- CLI: `open-iga connector test (--wasm <path> | --url <https-url> --sha <sha256>) --kind <kind> --resource <resource> --action <action> [--input <json> | --input -] [--email-recipient <email>] [--env-file <path>] [--verbose]`
  - Pass either `--wasm` or `--url` with `--sha`, not both.
  - `--input` is the operation input as JSON. The default is `{}`. `-` reads it from stdin. When `tenant.id` is present in `--input`, open-iga resolves tenant-scoped env vars (`<VAR>__<TENANT>`, then `<VAR>`, then the manifest `default`); without `tenant.id`, it uses only unscoped vars.
  - `--verbose` also prints the runtime info logs to stderr. Without it, stderr has only warnings and errors.
  - Output on success, to stdout: `{"output": <connector output>, "sentEmails": [{"to", "subject", "body"}]}`.
- Exit codes: `0` success, `1` error. On an error, stderr has the cause and what to do.
- The output is always JSON. With `--json`, stderr is also JSON lines: the logs, and the error as `{"error": "..."}`.
- Config: the connector config as env vars, or in the file given with `--env-file`.

## Errors

| Error | Cause | What to do |
| ----- | ----- | ---------- |
| `at least one of the flags in the group [wasm url] is required` | Neither `--wasm` nor `--url` was passed. | Pass either `--wasm` or `--url` with `--sha`. |
| `if any flags in the group [wasm url] are set none of the others can be` | Both `--wasm` and `--url` were passed. | Pass either `--wasm` or `--url` with `--sha`, not both. |
| `if any flags in the group [url sha] are set they must all be set; missing [sha]` | `--url` was passed without `--sha`. | Pass `--sha` with the sha256 from the publisher. |
| `if any flags in the group [url sha] are set they must all be set; missing [url]` | `--sha` was passed without `--url` (for example with `--wasm`). | Remove `--sha`, or use `--url` instead of `--wasm`. |
| `--sha must be a 64-character hex sha256 from the publisher` | `--sha` is empty or not a 64-character hex sha256. | Pass the bare 64-character hex sha256 from the publisher (without a `sha256:` prefix). |
| `connector hash mismatch` | The sha256 of the downloaded module does not match `--sha`. | Get the expected sha256 from the publisher (for the open-iga connectors, the `.wasm.hash.txt` file of the GitHub release) and check the URL. |
| `local connector <path> was not found: the file was moved or deleted` | A local connector added with `connector add --wasm` is no longer at its saved path. | Put the file back at that path, or start again with a new, empty database. |
| `local connector <path> hash mismatch: the file changed after it was added` | A local connector added with `connector add --wasm` changed on disk after it was added. | Restore the original file, or start again with a new, empty database. |
| `connector url must use https` | The `--url` value does not use HTTPS. | Pass an HTTPS URL. |
| `failed to fetch connector` | The host is not public, or the network failed. | Use a public HTTPS URL and check that it works. |
| `unexpected status 404 fetching connector` | The URL returned HTTP 404 (not found). | Check that the connector URL and release version exist. |
| `connector exceeds max size` | The module is larger than 32 MiB. | Make the module smaller. |
| `required config ... is not set` / `required env variables are not set` | The connector needs config that is not set, or a scoped `<VAR>__<TENANT>` variable is empty. | Set the env var (or remove an empty scoped var), or update the `--env-file` file. |
| `the connector declares no operation ...` | The kind, resource or action is wrong. | Use one of the operations that the error lists. |
| `is not a valid connector` | The file is not a WASM module, or its manifest is missing or not valid. | Build the connector with the connector SDK. |
| `--input is not valid JSON` | The input cannot be parsed. | Pass a JSON object. |
| `the operation failed: connector dispatch failed` | The connector returned an error, ran out of memory or ran longer than 60 seconds. | Read the message. Fix the connector or the input. |
| `egress blocked` in the output or the logs | The connector called a URL that the operation does not declare. | Declare the endpoint in the connector. |
