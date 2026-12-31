---
id: connector-onboarding
title: Connector onboarding
summary: An admin gives the URL and sha256 of a connector WASM module built with the open-iga connector SDK, open-iga validates its manifest, and the admin onboards it as a managed system with its tenants.
---

## Purpose

A connector connects open-iga to a system, for example AWS or Personio. Connector onboarding loads a connector into open-iga and creates a managed system for it.

Use the open-iga connector SDK (`@open-iga/connector-sdk`) to build connectors. open-iga can run a WASM module from any language. But the module must have the manifest custom section and follow the host contract, and the SDK does these low-level parts for you. Support for other languages will come later, based on adoption.

## Terms

- **Connector**: a WASM module that runs the operations on a system.
- **Manifest**: the connector spec in JSON. The SDK writes it into the `openiga:manifest` custom section of the WASM module.
- **Sink connector**: open-iga provisions accounts and entitlements into the system.
- **Source connector**: open-iga reads people (identities) from the system.
- **Managed system**: a system that open-iga manages through one connector.
- **Tenant**: one instance of the managed system, for example an AWS account. A managed system has one or more tenants.
- **Onboarding id**: the id of one validation request.

## How it works

1. Build the connector with the SDK: `bun run compile` (`open-iga-sdk compile`). Publish the `.wasm` file at a public HTTPS URL and get its sha256.
2. The admin calls `onboardConnector` with `connectorUrl` and `connectorSha`. open-iga returns an `onboardingId` and validates in the background.
3. open-iga downloads the module, checks the sha256, reads the manifest and validates it. open-iga does not run the module in this step. It only reads the manifest custom section.
4. The admin calls `getConnectorOnboardingRequestDetails` until `status` is `success` or `failed`. On `success`, the response has the `connectorSpec` and the `missingEnvVars`. `missingEnvVars` lists required variables with no shared value (it is informational; tenant-scoped variables are validated when onboarding the system or adding a tenant). The admin reviews the `connectorSpec` before approval.
5. The admin sets each missing environment variable on the open-iga server (shared `<VAR>` or tenant-scoped `<VAR>__<TENANT>`) and restarts it. open-iga reads the variables from its process environment. After a restart the onboarding id is gone, so the admin calls `onboardConnector` again.
6. The admin approves: the admin calls `onboardManagedSystem` with the `connectorOnboardingId` and the tenants. open-iga saves the approved manifest, creates the managed system with the name from the manifest and compiles the connector.
7. On each start, open-iga loads all onboarded connectors.

## Rules and limits

- Use the open-iga connector SDK. A module from another toolchain must write the manifest custom section and follow the host contract itself.
- open-iga runs the connector only after the admin approves it. Before approval, open-iga only reads the manifest custom section.
- At runtime, the connector can use only what the admin approved in the manifest: its operations, endpoints, `allowedDomains` and `config`.
- The connector URL must use HTTPS. open-iga blocks private (RFC 1918 and IPv6 unique local), loopback, link-local, multicast and unspecified addresses, also after a redirect. It does not block shared address space (`100.64.0.0/10`). An internal registry on a blocked address does not work.
- The module can be at most 32 MiB. Validation stops after 2 minutes.
- The sha256 of the downloaded module must match `connectorSha`. Send `connectorSha` as bare lowercase hex, without a `sha256:` prefix. Only the console removes that prefix for you.
- A sink connector must declare account actions (`list` on every account resource) and cannot declare identities. Operations of disabled features (`create`, `enable`, `disable`, `delete`, `read` on account actions, and all entitlement operations) are ignored: open-iga does not save them, cannot run them, and does not check their config.
- A source connector must declare identities (`list`). It cannot declare account actions or entitlements.
- A resource name cannot have a `/`. open-iga rejects the manifest, so the connector cannot be onboarded.
- The connector gets its config only from environment variables of the open-iga server. A config name cannot be one of the variables of open-iga itself, for example `DATABASE_URL`.
- A config name cannot contain `__` or end in `_`.
- A connector gets only the environment variables that its manifest declares in `config`.
- A variable in the top-level `config` goes to all operations of the connector. A variable in the `config` of an operation goes only to that operation.
- Environment variables can be scoped to one tenant with `<VAR>__<TENANT>`. `<TENANT>` is the tenant `externalId` in uppercase with every character outside `A-Z0-9` replaced by `_` (for example `AWS_ACCESS_KEY_ID__123456789012`, `KEYCLOAK_CLIENT_SECRET__ACME_COM`).
- Two tenants of the same managed system cannot normalize to the same env suffix (for example `a-b` and `a_b`, or `Prod` and `prod`).
- For each tenant and declared config variable `VAR`, open-iga resolves the value in this order:
  1. `VAR__TENANT` (if set, even if empty).
  2. `VAR` (shared value for all tenants).
  3. The manifest `default` (for optional config when neither is set).
- An empty scoped variable (`VAR__TENANT=""`) does not fall back to `VAR`. For required config, it is treated as missing. For optional config, it is sent as empty and the default is not used.
- An optional config can have a `default`. A required config cannot, and open-iga rejects the manifest. The connector uses the default when neither `VAR__TENANT` nor `VAR` is set. A variable set to an empty value is sent as empty, and the connector does not use the default. The `connectorSpec` shows the default.
- A connector cannot send every request. open-iga allows only requests to the `allowedDomains` and the `endpoints` that the manifest declares for the operation. See `egress.md` for details.
- An endpoint URL can contain `{{VAR}}`, where `VAR` uses only letters, digits, and underscores (`A-Z`, `a-z`, `0-9`, `_`). Every `{{VAR}}` placeholder must be declared in the top-level `config` or that operation's `config`. open-iga rejects the manifest if an endpoint contains a malformed placeholder (an invalid name or unbalanced `{{`/`}}`) or references an undeclared variable. open-iga replaces `{{VAR}}` using the tenant-scoped lookup order (`VAR__TENANT`, then `VAR`). The manifest `default` does not resolve endpoint placeholders, and each placeholder requires a non-empty value.
- open-iga validates required config for each tenant. It cannot onboard a connector or add a tenant while a required variable is missing or its scoped variable is empty. open-iga does not start while an onboarded connector has a missing required variable or an empty scoped required variable for any of its tenants.
- The managed system name comes from the manifest and must be unique.
- open-iga keeps onboarding ids in memory. After a restart, they are gone; call `onboardConnector` again.
- Every connector operation must be idempotent. open-iga can run an operation more than one time.

## Interfaces

- API: `onboardConnector`, `getConnectorOnboardingRequestDetails`, `onboardManagedSystem`, `onboardManagedSystemTenant`. All need the role `admin`, except `getConnectorOnboardingRequestDetails`, which also allows `member`.
  - On `getConnectorOnboardingRequestDetails`, `missingEnvVars` lists required variables with no shared value (informational; tenant-scoped variables are validated when onboarding the system or adding a tenant).
  - `onboardManagedSystemTenant` validates required config for the new tenant and rejects tenant env suffix collisions.
- CLI (core): `open-iga connector add (--wasm <path> | --url <url> --sha <sha256>) --tenant <externalId>[=<name>] [--env-file <path>] [--json]`. It validates the connector and onboards the managed system without a server. Pass either `--wasm` for a local file or `--url` with `--sha` for an HTTPS URL, not both. `--sha` is not allowed with `--wasm`. Use `--wasm` only for a connector that you built yourself; for a connector from the internet, use `--url` with `--sha`. With `--wasm`, open-iga saves the absolute path and the sha256 of the file; the file must stay at that path and must not change after it is added, because later commands read it again and check the sha256. Repeat `--tenant` for multiple tenants; the name defaults to the external id, and a value splits at the first `=`. It validates required config for each tenant and rejects tenant env suffix collisions. It prints `added <name> <id>` on stdout (or `{"id":"...","name":"...","tenants":[{"externalId":"...","config":{"VAR":"VAR__TENANT"}}]}` with `--json`, listing only the resolved variable names, never values, so fallback to a shared variable is visible). Logs go to stderr (warnings and errors only). The command reads `DATABASE_URL` (and connector config from the environment or `--env-file`), runs database migrations, and saves data in that database, so an LLM must use a new, empty database.
- CLI (plugins repo): `open-iga-sdk compile`.
- Config: the environment variables that the manifest declares in `config`.

## Errors

| Error | Cause | What to do |
| ----- | ----- | ---------- |
| `failed`: `connector url must use https` | The URL is not HTTPS. | Publish the module at an HTTPS URL. |
| `failed`: `failed to fetch connector` | The host is not public, or the network failed. | Use a public URL. Check that the URL works. |
| `failed`: `connector hash mismatch` | The sha256 does not match the module. | Get the sha256 from the publisher again and check the URL. Do not compute it from the downloaded file. |
| `failed`: `connector exceeds max size` | The module is larger than 32 MiB. | Make the module smaller. |
| `failed`: `failed to find custom section` | The module has no `openiga:manifest` section. | Build the connector with the SDK, or write the section with your toolchain. |
| `failed`: `connector spec validation failed` | The manifest is not valid (for example, a config name contains `__` or ends in `_`, or an endpoint `{{VAR}}` is not declared in `config`). | Fix the connector definition and build again. |
| `failed`: `operation <kind>.<resource>.<action> is required` | A resource does not declare an operation of an enabled feature (for example `account-action.<resource>.list`). | Add the operation to the resource and build again. |
| `failed`: `a sink connector must declare account actions` / `a sink connector must declare entitlements` / `a source connector must declare identities` | A connector is missing a section that an enabled feature needs. | Add the section for that connector type and build again. |
| `failed`: `no enabled feature uses a sink connector` / `no enabled feature uses a source connector` | No enabled feature uses that connector type. | Enable a feature that uses it, or onboard a connector of an enabled type. |
| `404` on `getConnectorOnboardingRequestDetails` | The onboarding id does not exist, or open-iga restarted. | Call `onboardConnector` again. |
| `404` on `onboardManagedSystem` | The onboarding id does not exist, validation did not succeed, or a required env var is missing or empty for a tenant. | Read the message. Set each missing `<VAR>__<TENANT>` (or shared `<VAR>`) or remove empty scoped variables, then try again. |
| `409` on `onboardManagedSystem` | A managed system with the same name exists. | Change the name in the manifest. |
| `400` on `onboardManagedSystem` | The tenants are not valid, or two tenants normalize to the same env suffix. | Give at least one tenant with a unique `externalId`, `name` and normalized env suffix. |
| `422` on `onboardManagedSystemTenant` | A required env var is missing or empty for the new tenant. | Set `<VAR>__<TENANT>` (or shared `<VAR>`) or remove empty scoped variables, then try again. |
| `409` on `onboardManagedSystemTenant` | Another tenant in the system already has the same name, or its `externalId` collides with the new tenant's normalized env suffix. | Use a different `name` or an `externalId` that normalizes to a distinct env suffix. |
| `open-iga connector add`: `required env variables are not set` | One or more tenants are missing a required env var, or a scoped variable is set to an empty value. | Set `<VAR>__<TENANT>` (or shared `<VAR>`), or remove empty scoped variables, in the environment or in the `--env-file` file. |
| `open-iga connector add`: `tenant external ids collide when normalized for env vars` | Two tenants normalize to the same `<TENANT>` env suffix (for example `a-b` and `a_b`, or `Prod` and `prod`). | Use tenant external IDs that normalize to distinct env suffixes. |
| `open-iga connector add`: `read the --wasm file` | The `--wasm` file does not exist or cannot be read. | Check the path and file permissions. |
| `local connector <path> was not found: the file was moved or deleted` | A local connector added with `connector add --wasm` is no longer at its saved path. | Put the file back at that path, or start again with a new, empty database. |
| `local connector <path> hash mismatch: the file changed after it was added` | A local connector added with `connector add --wasm` changed on disk after it was added. | Restore the original file, or start again with a new, empty database. |
| Start fails: `missing required env vars` / `connector config check failed` | An onboarded connector has a missing required env var or an empty scoped variable for a tenant. | Set `<VAR>__<TENANT>` (or shared `<VAR>`) or remove empty scoped variables, then start again. |
