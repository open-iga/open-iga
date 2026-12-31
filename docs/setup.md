---
id: setup
title: Setup and configuration
summary: Run open-iga with `open-iga serve`; it needs PostgreSQL, a Google OAuth2 client and a few environment variables, which `open-iga env` lists; SMTP and OpenTelemetry are optional.
---

## Purpose

This doc tells how to start open-iga and which configuration it needs.

## Terms

- **core**: the open-iga server. The `open-iga` CLI runs it.
- **console**: the web app. It sends `/api` requests to core.
- **Env file**: a file with `NAME=value` lines. `open-iga serve` reads it.

## How it works

1. Create a PostgreSQL database.
2. Create a Google OAuth2 client in GCP. Add `HOST_URL/auth/google/callback` as an authorized redirect URI. Set the user type of the consent screen to "Internal" (see `auth.md`).
3. Run `open-iga env` to list the environment variables. Set the required ones.
4. Run `open-iga serve`.
5. On start, open-iga:
   1. validates the environment variables,
   2. runs the database migrations,
   3. creates the admin identity from `ADMIN_USER_EMAIL` if no admin exists,
   4. loads the onboarded connectors,
   5. starts the workflow engine in the background and saves the schedules of the built-in workflows,
   6. starts the HTTP server on `PORT`.
6. Sign in to the console with the admin email.

## Rules and limits

- Required variables in `normal` mode: `DATABASE_URL`, `HOST_URL`, `GOOGLE_OAUTH_CLIENT_ID`, `GOOGLE_OAUTH_CLIENT_SECRET`. `ADMIN_USER_EMAIL` is required on the first run. `PORT` has the default `8080`.
- Lean mode reads only `DATABASE_URL` (required). It ignores normal-only variables (`HOST_URL`, `GOOGLE_OAUTH_CLIENT_ID`, `GOOGLE_OAUTH_CLIENT_SECRET`, `PORT`, `ADMIN_USER_EMAIL`, `OTEL_EXPORTER_OTLP_*`, `SMTP_*`). `open-iga connector add` and `open-iga drift run` use lean mode. They run database migrations and save data in the database of `DATABASE_URL`, so an LLM must use a new, empty database.
- `HOST_URL` is the URL where users open the console. The Google callback goes to a console page.
- `open-iga serve` serves both the API (`/api` and `/api/*`) and the embedded console (all other paths, falling back to `index.html` for SPA routes) on `PORT`. Both share the same origin, which the `SameSite=Lax` and `Secure` session cookie needs.
- `open-iga serve` reads the env file given with `--env-file` (default `.env`). A variable that is already set in the environment wins over the file. If open-iga cannot read the file, it skips it.
- Connector variables, for example `AWS_REGION` or tenant-scoped `AWS_ACCESS_KEY_ID__123456789012`, go in the same environment. See `connector-onboarding`.
- SMTP is optional: no `SMTP_*` variable is required. For now no connector operation sends an email, so SMTP has no effect. Without `SMTP_HOST`, open-iga does not send emails, so connectors cannot send credentials. If `SMTP_HOST` is set, `SMTP_FROM` is required. open-iga uses STARTTLS on `SMTP_PORT` (default `587`). If the server does not support STARTTLS, open-iga does not send. The exception is an SMTP server on `localhost`, `127.0.0.1` or `::1`: open-iga then sends without TLS.
- OpenTelemetry is optional. Set `OTEL_EXPORTER_OTLP_TRACES_ENDPOINT`, `OTEL_EXPORTER_OTLP_METRICS_ENDPOINT` and `OTEL_EXPORTER_OTLP_LOGS_ENDPOINT` to export each signal. An empty value disables that signal.
- The workflow engine uses the same database, in the schema `dbos`. If it cannot start, open-iga tries again every 10 seconds. The workflow API fails until it starts.
- On stop (`SIGINT` or `SIGTERM`), open-iga gives requests and workflow steps 10 seconds each to finish. Unfinished steps continue on the next start.

## Interfaces

- CLI:
  - `open-iga serve [--env-file <path>]`: start core.
  - `open-iga connector add (--wasm <path> | --url <url> --sha <sha256>) --tenant <externalId>[=<name>] [--env-file <path>] [--json]`: validate a local or remote connector and add it as a managed system without a server. A local `--wasm` file must stay at the same path and must not change after it is added. See `connector_onboarding.md`.
  - `open-iga drift run [--env-file <path>] [--json]`: run the `identity-drift` workflow and print the findings without a server. See `workflow_identity_drift.md`.
  - `open-iga env [--json]`: list the environment variables with name, modes, required, default and description.
  - `open-iga docs [path] [--json]`: print the embedded `llms.txt` index, or one file by its relative path from `llms.txt` (for example `docs/setup.md` or `openapi-spec/openapi.yml`). With `--json`, print a JSON object with `path` and `content` (and `docs` on the index).
  - `open-iga skills [name] [--json]`: print the list of the embedded skills, or one skill by its name (for example `identity-drift`). A skill is a step-by-step guide that an LLM follows. With `--json`, print a JSON object with `content`, and `skills` (the list) or `name` (one skill).
  - `open-iga version [--json]` or `open-iga --version [--json]`: print the version.
  - `open-iga [command] --help [--json]`: print the help. With `--json`, print a JSON object with `command`, `description`, `usage`, `example`, `commands` and `flags`. A flag that has a short form also has `shorthand` (for example `-h`).
- All commands accept `--json`. With it, an error is one JSON line on stderr: `{"error": "..."}`. `open-iga completion` always prints a shell script.
- Exit codes: `0` success, `1` error. Data goes to stdout, errors to stderr. `open-iga serve` writes its logs to stdout as JSON lines.
- `open-iga serve` prints a banner to stderr when stderr is a terminal, but not with `--json`. No other command prints it.

## Errors

| Error | Cause | What to do |
| ----- | ----- | ---------- |
| Start fails: `invalid configuration` | A required variable is missing, or a value is not valid (for example `HOST_URL` is not a URL). | Run `open-iga env`. Set the variable. |
| Start fails: `ADMIN_USER is required` | No admin exists and `ADMIN_USER_EMAIL` is not set. | Set `ADMIN_USER_EMAIL`. |
| Start fails: `error running migration` | open-iga cannot reach the database, or a migration failed. | Check `DATABASE_URL` and the database. |
| Start fails: `missing required env vars` / `connector config check failed` | An onboarded connector needs a variable that is not set, or a scoped `<VAR>__<TENANT>` variable is empty for a tenant. | Set `<VAR>__<TENANT>` (or shared `<VAR>`) or remove empty scoped variables. |
| Google shows `redirect_uri_mismatch` | The redirect URI in GCP does not match `HOST_URL/auth/google/callback`. | Add the exact URI to the OAuth client. |
| `500` `workflow engine is not ready` | The workflow engine has not started yet. | Wait, then check the database. |
