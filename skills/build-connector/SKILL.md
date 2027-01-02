---
name: build-connector
description: Author, compile to WASM, inspect, and test an OpenIGA connector (plugin) in TypeScript with `@open-iga/connector-sdk` (uses Bun for build/test tooling only; the compiled `.wasm` runs in QuickJS, not Bun). Use when creating or updating a source or sink connector for any system (standalone project or monorepo), fixing QuickJS/Extism WASM build or runtime errors, validating with `open-iga connector inspect`, or testing with `@open-iga/connector-sdk/test` or `open-iga connector test`.
---

# Build a connector

Write, compile, and test an OpenIGA connector in TypeScript. Today OpenIGA has one connector SDK: `@open-iga/connector-sdk` (TypeScript; **Bun >= 1.5.0 is used for build and test tooling only, never as the connector runtime**). A connector compiles to `.wasm` and runs in **QuickJS** inside `open-iga` — not Bun, not Node.js, and not a browser.

You do **not** need `open-iga/plugins`. Build in any standalone folder or repository the user chooses.

Reference: `open-iga docs docs/egress.md`, `connector_cli.md`, `connector_runtime.md`, `connector_onboarding.md`, `workflow_identity_drift.md`, installed schemas in `node_modules/@open-iga/connector-sdk/lib/iga/connector/validation-schema/`, and reference connectors in `https://github.com/open-iga/plugins` (`source-connectors/personio` for source, `sink-connectors/aws` for sink). Checked with `open-iga` `0.5.0`, `@open-iga/connector-sdk` `0.2.0`, `extism-js` `1.5.1`, Bun `1.5.0`.

## Rules

- **Security product — never assume:** OpenIGA is a security product; a wrong assumption can hide unauthorized access or over-privilege credentials. **Never decide or assume anything on your own.** Whenever anything is missing, ambiguous, or a security/policy choice — target folder, beta (`list`) vs full connector scope, `allowedDomains` / self-hosted hosts, credential scopes, how `enabled` is determined (e.g., password vs active API keys/tokens), how `service` vs `human` accounts are classified, how missing emails or unknown statuses are handled, or installing any tool/dependency — **stop and ask the user explicitly before acting.**
- **Secrets:** Never ask for secrets in chat. Never read, print, or commit `.env`. Never return secrets or include tokens or vendor response bodies in errors.
- **QuickJS WASM sandbox:** Not Bun, not Node.js, and not a browser. No Bun/Node APIs (`Bun.*`, `node:*`, `fs`, `process`, `require`, `Buffer`) and no browser APIs (`setTimeout`, `setInterval`, `AbortController`, `FormData`, `Blob`, `ReadableStream`, `Response`, `btoa`, `atob`, `structuredClone`, `crypto.randomUUID`, `DOMParser`, `Intl`, `WebAssembly`).
- **Extism is synchronous, not truly async:** Every host call (`fetch`, `sendEmail`) blocks the single WASM thread until it returns. `async`/`await` works (microtasks drain before `dispatch` returns) and `fetch` returns a `Promise` for compatibility, **but `Promise.all` has zero concurrency effect** — all HTTP calls run strictly sequentially inside the 60s total budget (30s per request).
- **SDK boundary:** Use `@open-iga/connector-sdk` only. Never call Extism globals (`Host`, `Config`, `Var`, `Memory`, `Http`).
- **Build snapshot:** Top-level code runs at build time and freezes into `.wasm`. Never call `fetch`, `console`, `Date.now()`, `Math.random()`, or host functions at top level. Put all work inside handlers.
- **Randomness and state:** `Math.random()` repeats the same sequence per call; never use it for secrets or IDs. Every call runs in a fresh WASM instance; never cache tokens across calls.
- **Compile vs inspect:** `open-iga-sdk compile` builds the `.wasm` and embeds its manifest; `open-iga connector inspect --wasm` validates it against Core's manifest rules (non-empty `config`/`allowedDomains`/`endpoints`/descriptions, `__`/trailing `_`/reserved config names, `{{VAR}}` host syntax, `/` in resources, enabled ops) and prints `sha256`. Always run both.
- **Vendor data:** Link official API docs above each schema/call. Parse every response with `zod/mini`; never cast with `as` or guess shapes.
- **Dependencies:** Always install the latest version (`@latest`) with exact pinning (`bun add --exact`, never `^` or `~`).
- **Tools:** Ask before installing any missing tool.

## Order

1. Check tools (step 1) and ask the user for inputs (step 2).
2. Read the API docs, map fields, and check stop conditions (step 3).
3. Scaffold the project (step 4).
4. Write `list` first (step 5), then pass Gate A: `bun check`, compile, `open-iga connector inspect` (step 6).
5. Pass Gate B: test the compiled `.wasm` on the real `open-iga` runtime (step 7).
6. Implement the remaining schema operations (write/entitlements) if building a complete connector rather than beta-only `list` (step 8), then repeat Gate A and Gate B before handoff.
7. Hand off `.wasm`, sha256, config, egress, and unverified items (step 9).

## Steps

### 1. Check tools

```sh
bun --version && extism-js --version && open-iga --version
wasm-merge --version >/dev/null && wasm-opt --version >/dev/null && echo "binaryen ok"
docker info >/dev/null 2>&1 && echo "docker ok" || (podman info >/dev/null 2>&1 && echo "podman ok")
```

Required: **Bun** `>= 1.5.0`, **`extism-js` `1.5.1`** (pin `1.5.1`; newer versions can emit incompatible WASM) + Binaryen (`wasm-merge`, `wasm-opt`), and **`open-iga`** (GitHub releases of `open-iga/open-iga`). Optional: **Docker** or **Podman** (only for `@open-iga/connector-sdk/test`). Ask before installing anything.

### 2. Ask the user

Do not assume any answer below or skip asking. Ask in one message (never ask for credentials), and **wait for the user's answers before scaffolding or writing code**:
- **System & docs:** Target system name and official API docs (URL or local spec).
- **Type:** `source` (HR / identity system) or `sink` (app/cloud with accounts).
- **Folder:** Where to create the project (default: a new standalone folder, e.g. `./<system>-connector`).
- **Scope:** OpenIGA beta focuses on read-only `list` operations (`identity.<resource>.list` for sources, `account-action.<resource>.list` for sinks) for identity drift. Ask whether to target **beta (`list` only)** or build a **complete connector** based on the full source/sink schema for future releases (write and entitlement operations can already be tested via `open-iga connector test`, while `inspect` and `add` ignore disabled beta features).
- **For sinks:** How to separate `service` from `human` accounts, what counts as `enabled` (for example password login, SSO, or active API keys/PATs), and how to find email if omitted.
- **For sources:** Which statuses count as active/pending/inactive, and how to handle unknown or custom statuses.
- **For self-hosted / per-tenant domains:** Which domain pattern to put in `allowedDomains` (cannot use `{{VAR}}`; `*.acme.example` does not match `acme.example`).
- **Testing target:** Mock upstream/local emulator (use `@open-iga/connector-sdk/test` with Docker/Podman, which wraps `open-iga connector test` and routes vendor hostnames to your mock) or a real HTTPS upstream such as a vendor sandbox (use `open-iga connector test` CLI directly, no container).

### 3. Read API docs and check stop conditions

Map auth, endpoints, pagination (keep `pageSize * perItemCalls * latency` well under 60s), stable IDs (never email), email fields, error payloads (including `200 OK` errors), and for sources: status values and **how to include terminated leavers**. If the docs reveal any new ambiguity or policy choice (such as extra account types, token-only access, custom statuses, or multiple API endpoints/domains), **stop and ask the user** instead of deciding yourself.

**Stop and report to the user** before coding if:
- **Header-only pagination:** Pagination exists only in response headers (e.g. `Link`) with no body cursor or page/offset query params (`fetch` returns no response headers).
- **Unsupported path param characters:** A required path param can contain characters outside `[A-Za-z0-9._~@:-]+` (`+`, `|`, space, `=`, `,`, non-ASCII like `auth0|123` or `a+b@x.com`) with no query-param alternative. Core checks the decoded segment, so URL-encoding does not help.
- **Non-HTTPS or private IP:** Requires `http://` or loopback, link-local, multicast, or RFC 1918 private IPs.
- **Binary-only responses:** Returns only non-UTF-8 binary data.

**HTTP client:** Use plain `fetch` + `zod/mini` for REST/JSON APIs. Use an official vendor SDK only for complex signing/protocols (e.g. AWS SigV4): compile and test one call in WASM early, bridge gaps one at a time (custom `fetch` transport, minimal shim, Bun `--plugin <file>` module swap, max retries `1`; see AWS connector in `open-iga/plugins`). Never add HTTP wrappers like `ky`.

### 4. Scaffold the project

Standalone files (inside `open-iga/plugins`, follow its `AGENTS.md` for `workspace:*`, catalog, and changesets):

`package.json` (`<slug>` = lowercase name):

```json
{
  "name": "<slug>-connector",
  "private": true,
  "type": "module",
  "scripts": {
    "compile": "open-iga-sdk compile --entryPoint src/<slug>-connector.ts",
    "typecheck": "bun check",
    "test": "bun test"
  }
}
```

Install the **latest** version of every dependency with **exact** versions (`--exact`, never `^` or `~` ranges; do not copy old versions):

```sh
bun add --exact zod@latest
bun add -d --exact @open-iga/connector-sdk@latest @types/bun@latest bun-types@latest typescript@latest
```

`tsconfig.json` — set `"types": []` and do **not** set `"files"` (it drops the SDK's `runtime-env.d.ts`). With `src/runtime-globals.d.ts`, `bun check` accepts QuickJS globals while still rejecting `btoa`, `Buffer`, `setTimeout`, `crypto.randomUUID`, and `response.headers` even with `@types/bun` installed:

```json
{
  "extends": "@open-iga/connector-sdk/tsconfig.connector.json",
  "compilerOptions": {
    "strict": true, "noEmit": true, "skipLibCheck": true, "target": "esnext",
    "module": "preserve", "moduleResolution": "bundler", "allowImportingTsExtensions": true, "types": []
  },
  "include": ["src"]
}
```

`src/runtime-globals.d.ts` (QuickJS globals omitted by SDK `0.2.0`):
```ts
declare class URL { href: string; origin: string; protocol: string; hostname: string; port: string; pathname: string; search: string; hash: string; readonly searchParams: URLSearchParams; constructor(url: string, base?: string); toString(): string; }
declare class URLSearchParams { constructor(init?: string | Record<string, string> | [string, string][]); append(k: string, v: string): void; delete(k: string): void; get(k: string): string | null; has(k: string): boolean; set(k: string, v: string): void; toString(): string; }
declare class TextEncoder { encode(input?: string): Uint8Array; }
declare class TextDecoder { decode(input?: ArrayBuffer | ArrayBufferView): string; }
declare const console: { log(...d: unknown[]): void; warn(...d: unknown[]): void; error(...d: unknown[]): void };
```

`tsconfig.test.json`: `{"extends":"./tsconfig.json","compilerOptions":{"lib":["esnext"],"types":["bun","bun-types/test-globals"]},"include":["e2e","test-setup.ts"]}`

`.gitignore`: `.open-iga/`, `node_modules/`, `.env`.

For SDK container tests, add `bunfig.toml` (`[test]\npreload = ['./test-setup.ts']`) and `test-setup.ts` (set `coreVersion` to your installed `open-iga --version`, e.g. `0.5.0`):
```ts
import { setupTestContainer } from '@open-iga/connector-sdk/test';
setupTestContainer({ coreVersion: '0.5.0', hosts: ['demo.acme.example'] });
```

Add `src/utils/client.ts` (`safeFetch` + UTF-8 `toBase64` for Basic auth since `btoa`/`Buffer` are missing):

```ts
import * as z from 'zod/mini';
export type SafeFetchResult<Data> = { ok: true; data: Data } | { ok: false; error: string };
type FetchInit = NonNullable<Parameters<typeof fetch>[1]>;
const B64 = 'ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/';

export const toBase64 = (input: string): string => {
  const bytes = new TextEncoder().encode(input);
  let out = '';
  for (let i = 0; i < bytes.length; i += 3) {
    const a = bytes[i]!, b = bytes[i + 1], c = bytes[i + 2];
    const n = (a << 16) | ((b ?? 0) << 8) | (c ?? 0);
    out += B64[(n >> 18) & 63]! + B64[(n >> 12) & 63]! + (b === undefined ? '=' : B64[(n >> 6) & 63]!) + (c === undefined ? '=' : B64[n & 63]!);
  }
  return out;
};

export const safeFetch = async <Schema extends z.ZodMiniType>(
  url: string,
  { schema, ...init }: FetchInit & { schema: Schema },
): Promise<SafeFetchResult<z.infer<Schema>>> => {
  let response: Awaited<ReturnType<typeof fetch>>;
  try { response = await fetch(url, init); }
  catch (e) { return { ok: false, error: `request failed: ${e instanceof Error ? e.message : String(e)}` }; }
  if (!response) return { ok: false, error: 'no response' };
  if (!response.ok) return { ok: false, error: `status ${response.status}` };
  const body = await response.text();
  if (!body) return { ok: false, error: 'empty response' };
  let json: unknown;
  try { json = JSON.parse(body); } catch { return { ok: false, error: 'response is not JSON' }; }
  const parsed = z.safeParse(schema, json);
  return parsed.success ? { ok: true, data: parsed.data } : { ok: false, error: `unexpected response: ${z.prettifyError(parsed.error)}` };
};
```

For `204`, check `response.ok` directly (`text()` is `""`, `json()` throws). For form bodies, pass a string (`new URLSearchParams(...).toString()`), never a `URLSearchParams` object. Do not set `accept-encoding`.

### 5. Implement `list` first

**Manifest, config, and endpoint rules:**
- `name`: `[A-Za-z0-9-]+` (no spaces or `/`; outputs `.open-iga/<name>.wasm`). `resource`: no `/`.
- `config`: **non-empty** (at least one entry even for public APIs). Prefix with system name (`ACME_*`). Use `[A-Za-z0-9_]+` only: **no `__`** (reserved for `<VAR>__<TENANT>`), **no trailing `_`**, **no `-`**, and no reserved core vars (`DATABASE_URL`, `PORT`, `HOST_URL`, `ADMIN_USER_EMAIL`, `GOOGLE_OAUTH_*`, `SMTP_*`, `OTEL_*`). Required config cannot have `default`. Optional with `default` is `string`; without is `string | null`. Setting `VAR=` sends `""`, not `default`.
- `allowedDomains`: non-empty; `*.acme.example` does **not** match apex `acme.example`; does **not** expand `{{VAR}}`.
- `endpoints`: non-empty with non-empty `description`, `https://` only (`http://` passes `inspect` then fails at runtime). Declare every called URL including auth/token calls.
  - `{{VAR}}`: must be `required: true` in top-level or op `config`; **no spaces** in hostnames (`https://{{ACME_SUBDOMAIN}}.acme.example/...`); bare hostname/label only (no `https://`, `/`, port, or `?query` right after host). Validate config values before putting them in URLs.
  - Path params: `{wordOnly}` (`{userId}`, not `{user-id}`), full segment only, trailing slash must match (`/users/` != `/users`). Always `encodeURIComponent` values in paths/queries.

**Source (`identity.<resource>.list`) drift rules:**
- **Include terminated leavers.** `identity-drift` runs on a fresh DB; omitted leavers report as `no_owner` instead of `owner_left`.
- **Rehires / duplicate emails:** Core keeps the first record per email and skips later duplicates in the same tenant. Sort each page **`active`, `pending`, `inactive`** so an active rehire beats an old inactive record on the same page.
- `email` (`z.optional(z.email())`): `""`, `null`, spaces, and non-ASCII local parts fail the **whole page**. Trim, validate with `z.safeParse(z.email(), trimmed)`, and omit if absent/invalid.
- `firstname`, `lastname`: required `string` (`""` if absent, never `null`). `managerId`, `nextCursor`: optional `string` (omit if absent, never `null`).
- `status`: `'active' | 'pending' | 'inactive'` (`as const`). Map unknown values to `'pending'` and report them to the user.
- **Pagination:** One upstream page per call. Fail on empty, unexpected, or `200` error pages. Fail if `nextCursor === input.cursor`.

**Sink (`account-action.<resource>.list`) drift rules:**
- `accountId`: stable ID, never email.
- `email` (`z.string()`): required (`""` allowed, but enabled human accounts with `""` report as `no_owner`). Trim spaces (Core ignores case, not spaces).
- `enabled` (`z.boolean()`): `true` if any access remains active (password, active key, SSO).
- `kind` (`'human' | 'service'`): `as const` per user rules; service accounts are ignored by drift.
- `firstname`, `lastname`: optional `string` (omit if absent/null).

**Minimal source example:**

```ts
// src/acme-connector.ts
import { OpenIgaConnector } from '@open-iga/connector-sdk';
import { registerEmployeeList } from './identities/list.ts';

export const acmeConnector = new OpenIgaConnector({
  type: 'source', name: 'Acme', description: 'Reads employees from Acme',
  config: [
    { name: 'ACME_SUBDOMAIN', description: 'Acme tenant subdomain', required: true },
    { name: 'ACME_TOKEN', description: 'Acme API token', required: true },
  ],
  allowedDomains: ['*.acme.example'],
});
registerEmployeeList(acmeConnector);
export default acmeConnector;
```

```ts
// src/identities/list.ts
import * as z from 'zod/mini';
import type acmeConnector from '../acme-connector.ts';
import { safeFetch } from '../utils/client.ts';

const emailSchema = z.email();
const STATUS_ORDER = { active: 0, pending: 1, inactive: 2 } as const;
// Official API reference: https://docs.acme.example/api/people
const pageSchema = z.object({
  people: z.array(z.object({
    id: z.string().check(z.minLength(1)),
    status: z.nullish(z.string()), email: z.nullish(z.string()),
    first_name: z.nullish(z.string()), last_name: z.nullish(z.string()),
  })),
  next_cursor: z.nullish(z.string()),
});

const parseOptionalEmail = (raw: string | null | undefined) => {
  const trimmed = raw?.trim();
  if (!trimmed) return undefined;
  const parsed = z.safeParse(emailSchema, trimmed);
  return parsed.success ? parsed.data : undefined;
};
const toStatus = (raw: string | null | undefined) =>
  raw === 'active' ? ('active' as const) : raw === 'terminated' ? ('inactive' as const) : ('pending' as const);

export const registerEmployeeList = (plugin: typeof acmeConnector) => {
  plugin.registerIdentities('employee', {
    type: 'list', description: 'List employees including terminated leavers',
    endpoints: [{ method: 'GET', url: 'https://{{ACME_SUBDOMAIN}}.acme.example/v1/people', description: 'List people' }],
    handler: async ({ config, input }) => {
      if (!/^[a-z0-9-]+$/i.test(config.ACME_SUBDOMAIN)) throw new Error('Invalid ACME_SUBDOMAIN');
      const params = new URLSearchParams({ include_terminated: 'true', limit: '50' });
      if (input.cursor) params.set('cursor', input.cursor);
      const res = await safeFetch(`https://${config.ACME_SUBDOMAIN}.acme.example/v1/people?${params}`, {
        headers: { authorization: `Bearer ${config.ACME_TOKEN}` }, schema: pageSchema,
      });
      if (!res.ok) throw new Error(`Acme people list failed: ${res.error}`);
      const nextCursor = res.data.next_cursor || undefined;
      if (nextCursor && nextCursor === input.cursor) throw new Error('Acme returned the same cursor again');
      const identities = res.data.people.map((p) => {
        const email = parseOptionalEmail(p.email);
        return {
          identityId: p.id, status: toStatus(p.status), ...(email && { email }),
          firstname: p.first_name?.trim() ?? '', lastname: p.last_name?.trim() ?? '',
        };
      }).sort((a, b) => STATUS_ORDER[a.status] - STATUS_ORDER[b.status]);
      return { identities, ...(nextCursor && { nextCursor }) };
    },
  });
};
```

### 6. Gate A — Typecheck, compile, and inspect

These are three separate checks: `bun check` typechecks, `bun run compile` (`open-iga-sdk compile`) builds `.open-iga/<Name>.wasm`, and `open-iga connector inspect --wasm` validates the manifest against Core rules. Run all three before testing or adding more operations. Never run `compile` in parallel (~10s, high CPU).

```sh
bun check && bun run compile && open-iga connector inspect --wasm .open-iga/<Name>.wasm
```

Verify `inspect` JSON (`type`, `allowedDomains`, `endpoints`, `config`, `operations`), `.wasm` size (< 32 MiB), and `sha256`.

### 7. Gate B — Test on the real `open-iga` runtime

Always run `bun run compile` before testing. `open-iga connector test` is the runtime test command: it runs the `.wasm` in the real production sandbox and connects **directly to the upstream over HTTPS**. `@open-iga/connector-sdk/test` **wraps `open-iga connector test`** inside a container on `198.18.0.0/15` with a TLS proxy, self-signed cert, and `/etc/hosts` routing so you can test against a **local mock upstream or emulator** without relaxing OpenIGA's egress rules.

**Testing with a mock upstream or local emulator (`@open-iga/connector-sdk/test`, needs Docker or Podman)**
- Runs `open-iga connector test` (`0.5.0`; `OPEN_IGA_BIN` overrides binary) inside `docker.io/oven/bun:1.5.0` and forwards declared hosts to your local mock or emulator.
- **Rootless Podman:** `export DOCKER_HOST="unix://$XDG_RUNTIME_DIR/podman/podman.sock"` before `bun test`.
- Declare every host in `setupTestContainer({ hosts })`; bind mocks on `0.0.0.0` (`Bun.serve` default); pass all required config; never use `bun test --concurrent`.

```ts
// e2e/identities.test.ts
import { afterAll, beforeAll, describe, expect, it } from 'bun:test';
import { createTestHost, type TestHost } from '@open-iga/connector-sdk/test';
import acmeConnector from '../src/acme-connector.ts';

describe('identities.list', () => {
  let server: ReturnType<typeof Bun.serve>, host: TestHost;
  beforeAll(async () => {
    server = Bun.serve({ port: 0, fetch: (r) => new URL(r.url).pathname === '/v1/people'
      ? Response.json({ people: [{ id: '1', status: 'active', email: 'ada@acme.example', first_name: 'Ada', last_name: 'Lovelace' }] })
      : new Response('{}', { status: 404 }) });
    host = await createTestHost({ plugin: acmeConnector, config: { ACME_SUBDOMAIN: 'demo', ACME_TOKEN: 't' }, upstreams: { 'demo.acme.example': server.url.href } });
  }, 300_000);
  afterAll(async () => { await server.stop(); });
  it('lists employees', async () => {
    expect(await host.callIdentities('employee', 'list', { tenant: { id: 't1' } })).toEqual({
      ok: true, output: { identities: [{ identityId: '1', status: 'active', email: 'ada@acme.example', firstname: 'Ada', lastname: 'Lovelace' }] },
    });
  });
});
```

**Testing directly against a real HTTPS upstream (`open-iga connector test` CLI, no container)**

Use the CLI directly when you do not want a mock upstream and want to hit a real HTTPS endpoint (such as a vendor sandbox):

```sh
open-iga connector test --wasm .open-iga/<Name>.wasm --kind identity --resource employee --action list \
  --input '{"tenant":{"id":"tenant-1"}}' --env-file .env
```

- `--email-recipient <email>` for `sendEmail`; `--verbose` for host logs. With `tenant.id`, resolves `<VAR>__<TENANT>`, then `<VAR>`, then `default`.
- Exit `0`: stdout `{"output": ..., "sentEmails": [...]}`. Exit `1`: stderr `Error: ...`.
- Connects straight to the real HTTPS upstream with no proxy. (To hit a local mock without the SDK container, you must set up your own `198.18.0.0/15` alias, `/etc/hosts`, HTTPS `:443` proxy, and `SSL_CERT_FILE`.)

**Required tests:** happy path; multi-page + last page (no `nextCursor`) + stuck cursor; `401`/`403`, `500`, empty/non-JSON, and `200` error page; missing required config + invalid input; sources: leavers included, rehire active-first, `null`/empty/padded/invalid email omitted, unknown status -> `pending`; sinks: `human` vs `service`, enabled vs disabled, missing/padded email; write ops: idempotent repeats, not found, foreign-account conflict, `sentEmails`.

### 8. Remaining schema operations (for complete connectors)

`source` registers identities only; `sink` registers account actions and entitlements only. Every input includes `tenant: { id }`.

| Method | Type | Input besides `tenant` | Output |
|---|---|---|---|
| `registerAccountActions` | `list` | `cursor?` | `accounts[] {accountId, email, enabled, kind, firstname?, lastname?}, nextCursor?` |
| | `create` | `email, firstname, lastname, metadata?` | `accountId, created, metadata?` |
| | `read` | `accountId` | `exists, enabled` |
| | `enable` / `disable` / `delete` | `accountId` | `enabled` / `disabled` / `deleted` |
| `registerEntitlements` | `discover` | `cursor?` | `entitlements[] {entitlementId, name, description?, metadata?}, nextCursor?` |
| | `grant` / `revoke` | `accountId, entitlementId` | `granted` / `revoked` |
| | `read` | `accountId` | `entitlementIds[]` |
| `registerIdentities` | `list` | `cursor?` | `identities[] {identityId, status, email?, firstname, lastname, managerId?, metadata?}, nextCursor?` |

Every write op must be idempotent (`create` on a verified existing account returns `{ accountId, created: false }` and changes nothing). Deliver temporary passwords only via `sendEmail({ template: 'credentials', reason: 'onboarded' | 'reenabled', system, loginUrl, username, password, passwordChangeRequired })` from `@open-iga/connector-sdk` (host injects recipient). On `0.5.0`, write/entitlement ops run only in `connector test` (`inspect`/`add` ignore disabled features). After adding these operations, repeat **Gate A** (`bun check`, `bun run compile`, `open-iga connector inspect --wasm`) and **Gate B** (tests covering the new operations) before handoff.

### 9. Hand off

Report: (1) `.wasm` path, size, `sha256` from `inspect`; (2) env vars (single-quote `.env` values with `$`; empty `VAR=` ignores `default`/shared; `<VAR>__<TENANT>` for multi-tenant); (3) `allowedDomains` and `endpoints`; (4) unknown statuses or API caveats; (5) **what is not verified** (live credentials, permissions, rate limits, undocumented quirks if tested on a stand-in); (6) point to `open-iga skills identity-drift` to run with `--wasm <path>` (or published `--url` + `--sha`).

## Sandbox reference

| Category | Available in `extism-js` `1.5.1` + `@open-iga/connector-sdk` `0.2.0` |
|---|---|
| QuickJS native | ES2023, `URL`, `URLSearchParams`, `URLPattern`, `TextEncoder`, `TextDecoder`, `queueMicrotask`, `performance`, `console` (silent at runtime, even with `--verbose`) |
| SDK polyfills | `fetch` (synchronous host call; string URL/headers/body; response has only `status`, `ok`, `text()`, `json()` — **no headers**; `Request` drops method/headers/body), `Headers`, minimal `Request`, `crypto.subtle.digest` (SHA-256 only), `crypto.subtle.importKey`/`sign` (HMAC-SHA256 only), `crypto.getRandomValues` (best-effort non-CSPRNG; prefer vendor secrets) |
| Missing | `btoa`, `atob`, `Buffer`, `structuredClone`, `Response`, `crypto.randomUUID`, `setTimeout`, `setInterval`, `clearTimeout`, `AbortController`, `FormData`, `Blob`, `ReadableStream`, `process`, `require`, `node:*`, `DOMParser`, `Intl`, `WebAssembly` |

Limits (`0.5.0`): **32 MiB** WASM, **50 MiB** RAM (800 pages), **60s** call / **30s** per request, **16 MiB** response, redirects not followed (`3xx` returned). `console.log` prints nothing; debug temporarily with `throw new Error(...)` (no secrets) and inspect `.open-iga/<Name>.js`. `toLocaleDateString` ignores locale.

## Common errors

| Error / symptom | Cause | Fix |
|---|---|---|
| `attempted to call an unknown imported function` (build) | `fetch`, `console`, or host call at top level | Move inside handler. |
| `X is not defined` (`btoa`, `Buffer`, `setTimeout`) | Missing QuickJS global | Use pure JS (`toBase64`), `TextEncoder`, or `--plugin`. |
| `encode the result: ... unexpected end of JSON input` | Unsettled promise | `await` every promise; no timers/events. |
| `config: cannot be blank` (`inspect`) | `config: []` | Declare at least one config entry. |
| `must be in a valid format` (`inspect`) | Spaces in `{{ VAR }}` host, port, or `?query` after host | Use `https://{{VAR}}.host/path` cleanly. |
| `invalid placeholder` / `cannot contain "__" or end with "_"` | `-`, `__`, or trailing `_` in config name | Use `[A-Za-z0-9_]+`, no `__` or trailing `_`. |
| `egress blocked: host ... is not in ... allowed domains` | Missing domain or `*.a.com` for apex `a.com` | Add exact host or wildcard to `allowedDomains`. |
| `egress blocked: path ... does not match any endpoint` | Trailing slash, `{a-b}`, or disallowed char (`\|`, `+`, space) | Match slash, use `{wordOnly}`, or query param. |
| `blocked non-public address` | Loopback or RFC 1918 private IP | Public HTTPS, SDK container, or `198.18.0.0/15`. |
| `Host input` / `Plugin response validation error` | `null`/invalid email or status, or missing `tenant` | Trim/validate emails, omit absents, `as const`. |
| `Could not find a working container runtime strategy` | Rootless Podman socket not set | `export DOCKER_HOST="unix://$XDG_RUNTIME_DIR/podman/podman.sock"` |
