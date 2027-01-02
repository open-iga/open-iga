---
name: identity-drift
description: Find enabled human accounts of people who left HR (`owner_left`) or accounts without an HR owner (`no_owner`) using only the `open-iga` CLI, Docker or Podman, and connector credentials in `.env`. Use when asked to run identity drift or find orphaned or leaver accounts.
---

# Identity drift

Find identity drift with the `open-iga` binary and a temporary Postgres container. Do not change any account.

Reference: `open-iga <command> --help`, `open-iga docs docs/workflow_identity_drift.md`, `open-iga docs docs/connector_cli.md`, `open-iga docs docs/connector_onboarding.md`.

## Rules

- Never ask for secret values in chat. Never read, print, or write `.env`.
- Always inspect every connector first, show all `allowedDomains` and `endpoints` to the user, and wait for explicit approval before starting Postgres, running `connector add`, or running `drift run` — even if `.env` is already set.
- Always start a new, empty Postgres container. Never use an existing database; commands run migrations and save data.
- Never print `DATABASE_URL` or the Postgres password.
- Use `--wasm` only for a connector that the user built. For a connector from the internet, use `--url` with `--sha` from the publisher. Never download a `.wasm` file to pass with `--wasm`, and never compute the sha256 yourself for `--sha`.
- Run only one `drift run` at a time on a database. After an interrupted run, run `drift run` again to finish it and start a new one.
- Always remove the Postgres container that you started, also after a failure. Never touch any other container.

## Order

Follow the steps in this order. Do not start a step before the one before it is done.

1. Check the tools, and ask the user for the systems, tenants and connectors (steps 1 to 3).
2. Inspect each connector. Show all `allowedDomains` and `endpoints` (step 3) and the env vars (step 4).
3. Wait until the user explicitly approves the `allowedDomains` and `endpoints` of every connector and confirms `.env` is ready (steps 3 and 4).
4. Only after approval, start Postgres and onboard each connector with `connector add` (steps 5 and 6).
5. Run identity drift and report the findings (steps 7 and 8).
6. Clean up, also after a failure (step 9).

## Steps

### 1. Check tools

```sh
open-iga drift run --help >/dev/null && echo "open-iga ok"
docker info >/dev/null 2>&1 && echo "docker ok"
podman info >/dev/null 2>&1 && echo "podman ok"
```

You need `open-iga` and one of `docker` or `podman`. If one is missing, stop and tell the user what to install or start (binary: GitHub releases of `open-iga/open-iga`). Do not install anything without asking.

Shell variables may not persist between calls. In the snippets below, replace each `<...>` with the real value. `<runtime>` is `docker` or `podman`.

### 2. Ask the user for inputs

Ask for:
- The one HR source system.
- The sink systems to check.
- The tenants of each system (for AWS, the account id).

Do not ask for credentials or secrets.

### 3. Get and inspect each connector

open-iga accepts any connector WASM module, not only the ones from the `open-iga/plugins` repository. For each system, ask the user which connector to use:

- **From the `open-iga/plugins` repository:** read `connectors.json` and use the `url` and `sha256` of the connector.

  ```sh
  curl -fsSL https://github.com/open-iga/plugins/releases/latest/download/connectors.json
  ```

  It is a JSON array of objects with `name`, `type` (`source` or `sink`), `version`, `url` and `sha256`. If the system is not in the list, tell the user, and ask for one of the two options below.
- **From another publisher:** do not use `connectors.json`. Ask the user for the HTTPS URL of the `.wasm` file and the sha256 from its publisher. If the user has no sha256, stop: do not calculate it yourself.
- **Built by the user:** ask the user for the path of the `.wasm` file. Use `--wasm "<path>"` instead of `--url` and `--sha`, here and in step 6.

Never choose a connector from another publisher yourself. Then inspect each connector:

```sh
open-iga connector inspect --url "<wasm-url>" --sha "<sha256>"
```

Check `type` in the JSON output: you must have exactly one `source` and at least one `sink`.

`open-iga connector inspect` shows only the `list` operations of the enabled identity drift feature. open-iga rejects a sink connector if any `resource` of the `account-action` kind is missing `list`.

The output also has the egress of the connector: `allowedDomains` (the hosts that it can reach) and the `endpoints` of each operation (`method`, `url`, `description`). open-iga blocks all other requests.

- For **every** connector (including connectors from `open-iga/plugins`, another publisher, or built by the user), always show all `allowedDomains` and all `endpoints` (`method`, `url`, `description`) from the inspect output. For a local `--wasm` connector, also record its `sha256` from the inspect output.
- Ask the user to explicitly approve the `allowedDomains` and `endpoints` of every connector before continuing, because the connector can send credentials to these hosts and endpoints.
- Do **not** start Postgres or run `connector add` until the user explicitly approves them.

### 4. Ask the user to fill `.env`

List the `name`, `description` and `required` of every variable in the top-level `config` and in each operation's `config` from the inspect output.

When a system has two or more tenants, also list the exact tenant-scoped `<VAR>__<TENANT>` names alongside the shared names (where `<TENANT>` is the tenant `externalId` in uppercase with every character outside `A-Z0-9` replaced by `_`). Ask the user which values are shared across all tenants (for example `AWS_REGION`) and which belong to each tenant (for example credentials or role ARNs).

Ask the user to put the values in `.env` as `NAME=value` lines, and to keep `.env` out of git. Note that an empty scoped variable (like `VAR__TENANT=`) does not fall back to the shared `VAR`. Wait until the user explicitly approves the `allowedDomains` and `endpoints` from step 3 and confirms `.env` is ready (even if `.env` already exists, do not proceed without egress approval).

### 5. Start a temporary Postgres container

Use a unique container name, `--rm`, a random password, and a random port on `127.0.0.1` only:

```sh
RT=<runtime>
NAME="open-iga-drift-$(date +%s)-$$"
PW="$(head -c 24 /dev/urandom | od -An -tx1 | tr -d ' \n')"
"$RT" run -d --rm --name "$NAME" \
  -e POSTGRES_USER=openiga -e POSTGRES_PASSWORD="$PW" -e POSTGRES_DB=openiga \
  -p 127.0.0.1::5432 docker.io/library/postgres:19.0-alpine3.23 >/dev/null
echo "container: $NAME"
for i in $(seq 1 30); do
  "$RT" exec "$NAME" pg_isready -h 127.0.0.1 -U openiga -d openiga 2>/dev/null && break
  sleep 1
done
```

Continue only when it prints `accepting connections`. Remember the container name for the next steps.

### 6. Add each connector

Run this only after the user has explicitly approved every connector's `allowedDomains` and `endpoints` (step 3) and confirmed `.env` is ready (step 4). For a local `--wasm` connector, run `open-iga connector inspect --wasm "<path>"` again right before `connector add --wasm` and verify its `sha256` still matches step 3; if it changed, stop and repeat step 3 approval. Run `connector add` once per connector, one after the other. It reads the port and the password from the container, and sets `DATABASE_URL` only for this command (it wins over `.env`). Repeat `--tenant <externalId>[=<name>]` for multiple tenants.

```sh
RT=<runtime> NAME=<container-name>
PORT="$("$RT" port "$NAME" 5432/tcp | head -n 1)"
PW="$("$RT" exec "$NAME" printenv POSTGRES_PASSWORD)"
DATABASE_URL="postgres://openiga:${PW}@127.0.0.1:${PORT##*:}/openiga?sslmode=disable" \
  open-iga connector add --url "<wasm-url>" --sha "<sha256>" --tenant "<externalId>" --env-file .env --json
```

If a required variable is missing or a scoped variable is empty, `connector add` names it per tenant. Tell the user the missing variable names and wait.

After `connector add --json` succeeds, inspect the `tenants[].config` output (it maps each config name to the resolved environment variable name, never values). Verify that no tenant-specific credential fell back to a shared variable unexpectedly. If one did, stop and tell the user before running identity drift.

### 7. Run identity drift

Use a long timeout (a run can take minutes). Run only one at a time.

```sh
RT=<runtime> NAME=<container-name>
PORT="$("$RT" port "$NAME" 5432/tcp | head -n 1)"
PW="$("$RT" exec "$NAME" printenv POSTGRES_PASSWORD)"
DATABASE_URL="postgres://openiga:${PW}@127.0.0.1:${PORT##*:}/openiga?sslmode=disable" \
  open-iga drift run --env-file .env --json
```

### 8. Report the findings

On exit code `0`, show the count per finding type, then a table with columns: `type`, `system`, `tenant`, `account` (`externalId`), `email`.

- `owner_left`: the account's HR owner is `inactive` or no longer listed in HR.
- `no_owner`: no HR record matches the account's email, or the account has no email.

Empty `findings` (`[]`) is a good result ("no findings"). A failed run (exit code `1`) is not "no findings". Findings are personal data: show them only to the user and do not send them to another service. Recommend that a person reviews each finding; do not change any account.

### 9. Clean up

Always run this at the end, also after a failure:

```sh
<runtime> stop <container-name>
```

## Common errors

| Error | Cause | What to do |
| ----- | ----- | ---------- |
| `required env variables are not set` / `is empty: set a value or remove it` | One or more tenants are missing a required env var, or a scoped `<VAR>__<TENANT>` variable is set to an empty value. | Give the user the exact `<VAR>__<TENANT>` (or shared `<VAR>`) names to set, or ask them to remove empty scoped variables from `.env`, then retry. |
| `tenant external ids collide when normalized for env vars` | Two tenants of the same system normalize to the same `<TENANT>` env suffix (for example `a-b` and `a_b`, or `Prod` and `prod`). | Ask the user for distinct tenant `externalId` values that normalize to different suffixes. |
| `connector hash mismatch` | The module sha256 does not match `--sha`. | From `open-iga/plugins`: read `connectors.json` again and use the `url` and `sha256` of the same connector. From another publisher: ask the user to check the URL and the sha256. |
| System name already exists (`onboard system`) | The connector was already added to this database. | Stop this container and start again with a new, empty database. |
| `identity drift needs an identity source system` / `needs at least one system with accounts` / `supports only one identity source system` | Wrong mix of connectors added. | Add one `source` and at least one `sink`, in a new database if needed. |
| `identity drift run <id> failed: ...` | A connector step or detection failed (exit code `1`). | Report the step error from stderr; do not report "no findings". |
| `launch workflow engine` or connection error | Postgres is not reachable or stopped. | Check that the container is running and ready, and re-read port and password. |
