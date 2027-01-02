# open-iga

Open-source identity governance and administration (IGA). A serious, long-lived project, not a prototype.

- `core/`: Go service. Connectors run as WASM modules; workflows run on DBOS Transact Go.
- `console/`: TypeScript web app. The UI must always follow the designer's design. If the design is not clear, tell me and do not decide on your own.
- `openapi-spec/`: the API contract. Go and console types are generated from it.
- `website/`: static marketing site built with Vite, React, and Markdown content.

## Setup

Run `task setup` in the repository root before anything else: before `task dev`, `open-iga serve`, the tests or the build. It sets up the whole project:

- core: installs the Go modules, copies the embedded docs and skills, generates the mocks and the SQL code, and builds the CLI test connector.
- console: installs the Bun dependencies.

Tools: Go, Task, Bun 1.5.0 or later, and `extism-js` 1.5.1 with Binaryen (`wasm-merge`, `wasm-opt`) for the CLI test connector. The repository and engine tests also need Docker.

The CLI test connector (`core/internal/cli/testdata/connector`) is a connector built with the published connector SDK. The CLI tests run it.

- Its WASM module (`.open-iga/Test.wasm`) is not in git. `task setup` builds it; `task test` does not.
- After a change in `testdata/connector` (its code, `package.json` or `bun.lock`), run `task generate:test-connector` in `core/`. Otherwise the tests use the old module.
- Without the module, the CLI tests fail with ``run `task generate:test-connector` first``.
- CI builds it with the compile action of `open-iga/plugins`.


## How to work

- One small step at a time. Keep prose short.
- Write in Simplified Technical English.
- Do not change anything outside the task scope. Report out-of-scope problems only if they are major.
- Do not make design decisions for me. When a choice is mine, list the options with a recommendation and wait.
- Review findings (CodeRabbit, code review): check the finding against the code first, and say whether it is valid and what it costs before changing anything.
- I review all the work, so do not commit or push unless I ask.
- Commits: `feat:`, `fix:`, `refactor:` or `chore:` prefix, one line with a precise summary. Leave PR descriptions empty; CodeRabbit fills them in.
- When a change affects a feature's behavior, rules, interfaces or errors, update its file in `docs/` in the same PR. When you add or remove a doc, update `llms.txt` and `website/content/docs.ts`. When you add or remove a skill in `skills/`, update `skills/skills.txt`.
  - Update `docs/` only for feature changes, not for development setup. Development setup goes in this file.
  - A merge to `main` puts the website live. Keep the doc of a feature that is not released as `hidden: 'unreleased'` in `website/content/docs.ts`, and do not write about the feature on the website as if it is available.
  - Before you merge a release PR, give each `unreleased` doc of that release a `group`. Only `internal` docs stay hidden: features that a user cannot start or see.
- Never create huge PRs. Use stacked PRs when a change has more than 1000 lines (not counting generated code) or more than 25 files.

## Code style

- Treat comments as a maintenance liability; leave comments only when something is not trivial and make sure it is one line, two at most, simple English, say what the code does.
    - Preserve useful rationale and required documentation, and update or remove comments made stale by your changes.
- Prefer clear, domain-specific variable and function names and small, focused functions with one responsibility.
    - Descriptive names. No `ret0`, `tp`, `mp`. Generated code is exempt.
    - Function names start with a verb: `toX` maps, `buildX` builds, `getX` gets.
- Blank line before `return`, and between consecutive `if` blocks.
- Put all types together at the top of the file, and functions below them.
- Favor the standard library over a new dependency.

## core (Go)

Use `task` (see `core/Taskfile.yml`) from `core/`. Do not run the tools by hand.

- Lint: `task lint` (cyclop <= 10, exhaustruct_v5, wrapcheck, depguard)
- Format: `task pretty`
- Build: `task build`
- Test: `task test` (generates the mocks first; repository and engine tests need Docker for Postgres; the CLI tests need the CLI test connector, see "Setup")
- Build the CLI test connector: `task generate:test-connector`
- Copy the embedded docs: `task generate:docs`
- Copy the embedded skills: `task generate:skills`
- Copy the embedded console: `task generate:console`
- Generate the API: `task generate:oapi-codegen`, then `bun run generate:openapi-fetch` in `console/`
- Generate SQL: `task generate:sqlc`
- Generate mocks: `task generate:test-mocks`
- New migration: `task generate:migration NAME=<name>`
- Vulnerability check: `task vulncheck`

Layers (`internal/`): `depguard` in `core/.golangci.yaml` checks which layer can import which. A change to these rules is a design decision; ask first.

| Layer | Can import |
| --- | --- |
| `common` | no other layer |
| `domain` | `common` |
| `contract` | `domain` |
| `application`, `api`, `repository`, `remote` | `common`, `contract`, `domain` |
| `cli` | `common`, `contract`, `domain`, `remote/connector_runtime/wasm` |

- `cmd/core` wires the layers, so it can import all of them.
- Only tests can import `testutil`.
- Any import in a new layer under `internal/` fails `task lint` (`unknown_layer` in `depguard`).

Rules:

- Tests cover a use case of the feature. No tests for technical detail, no test fatigue.
- Every CLI command must support `--json`: data as JSON on stdout, errors as `{"error": "..."}` on stderr. The root command defines the flag; read it with `isJSONRequested`. The only exception is `completion`, which prints a shell script.
- Every connector operation must be idempotent: DBOS steps run at least once.
- No users yet, so edit existing migrations directly.

## console (TypeScript)

- Typecheck: `bun run typecheck`
- Lint: `bun run lint`
- Format: `bun run pretty`
- Test hooks, not views. Put logic in a hook and test the hook; `vitest.setup.ts` mocks the page wrapper, i18n and sonner.
- Forms use `<form action={fn}>`, not `onSubmit`.
- No nested ternaries. Use `ts-pattern` `match`.
