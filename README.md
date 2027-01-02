<p align="center">
  <img src=".github/assets/banner.svg" alt="OpenIGA" width="100%">
</p>

**OpenIGA is an open-source, LLM-native, self-hosted platform for Identity Governance and Administration (IGA), in a single binary.** You can run it yourself, or let an LLM agent run it for you.

Website: [openiga.dev](https://openiga.dev/)

> [!NOTE]
> OpenIGA is getting ready for its beta release in January 2027.

## Why OpenIGA

IGA is notorious for hard onboarding. Even to try a product, you often need a sales call, a consultant and a long setup. OpenIGA starts from the other side:

- **Easy to try.** One binary, one empty PostgreSQL database and your credentials. No server, sign-in or web app is needed to get the first findings.
- **LLM-native.** The binary contains step-by-step skills and the full documentation. All commands have JSON output, so an agent can do the setup and explain the result.
- **Read-only first.** Look at real findings before you trust it with more.
- **Developer-first.** Connectors are plain TypeScript, compiled to WebAssembly. Write one for any tool with a public HTTPS API, and test it from the command line.
- **Open source and self-hosted.** Your identity data stays in your own database.

## Quick start with an LLM

1. Install Docker or Podman, and download `open-iga` (Linux and macOS, x86-64 and ARM):

   ```sh
   os=$(uname -s | tr '[:upper:]' '[:lower:]')
   arch=$(uname -m | sed 's/x86_64/amd64/; s/aarch64/arm64/')
   curl -fL -o open-iga "https://github.com/open-iga/open-iga/releases/latest/download/open-iga-$os-$arch"
   chmod +x open-iga && sudo mv open-iga /usr/local/bin/
   ```

   For Windows, and for the checksums, see the [releases](https://github.com/open-iga/open-iga/releases/latest).

2. Give this prompt to an agent that can run shell commands, for example Claude Code, Codex or Gemini CLI:

   ```text
   Find identity drift between our HR system and our apps with OpenIGA.
   Never read .env or ask for secrets in chat.
   Run `open-iga skills` first and follow the identity-drift skill.
   If a system has no connector, tell me and offer to write one with the build-connector skill.
   ```

The agent inspects each connector, shows its allowed domains and endpoints for your approval, and tells you which credentials to put in `.env`. Only after you approve and confirm `.env` is ready does it start a temporary database, add the connectors, run the check and report the findings. The skills tell the agent never to read `.env` and never to ask for a secret in chat.

The findings contain names of accounts and email addresses, and the agent reads them. Use an LLM that your company allows for this data.

## Quick start by hand

```sh
# 1. A new, empty database
docker run -d --rm --name open-iga-try -e POSTGRES_PASSWORD=try -p 127.0.0.1:5433:5432 postgres:19.0-alpine3.23
export DATABASE_URL="postgres://postgres:try@127.0.0.1:5433/postgres?sslmode=disable"

# 2. The published connectors, with the url and sha256 of each one
curl -fsSL https://github.com/open-iga/plugins/releases/latest/download/connectors.json

# 3. The config and the network access of a connector. Put the config in .env
open-iga connector inspect --url <url> --sha <sha256>

# 4. Add your HR source and at least one app
open-iga connector add --url <personio-url> --sha <sha256> --tenant <company-name> --env-file .env
open-iga connector add --url <aws-url> --sha <sha256> --tenant <aws-account-id> --env-file .env

# 5. Find the drift
open-iga drift run --env-file .env --json

# 6. Remove the database
docker stop open-iga-try
```

Example output:

```json
{
  "detectedAt": "2026-12-22T08:05:00Z",
  "findings": [
    {
      "type": "owner_left",
      "system": "AWS",
      "tenant": "123456789012",
      "resource": "iam-user",
      "externalId": "arn:aws:iam::123456789012:user/bob",
      "email": "bob@acme.com"
    }
  ]
}
```

| Finding | Meaning |
| ------- | ------- |
| `owner_left` | The account is enabled, but its owner is inactive in HR or no longer listed there. |
| `no_owner` | The account is enabled, but nobody in HR has its email, or it has no email. |

Disabled accounts and service accounts are not reported. If a system cannot be read, the run fails. It does not report "no findings".

## What read-only means

- Identity drift calls only the `list` operations of a connector. No OpenIGA workflow calls an operation that changes an account.
- A connector can also declare write operations, for example `disable`. Only `open-iga connector test` can run them, and only when you name the operation.
- Give OpenIGA credentials that can only read. Then the system itself blocks every change.
- Operations of disabled features are ignored, not saved, and need no config.

## Security

- **Sandbox.** Each connector runs in a WebAssembly sandbox with no direct network access.
- **Declared network access.** A connector can call only the HTTPS endpoints that it declares for the running operation. `open-iga connector inspect` shows them before you add it.
- **Limited secrets.** A connector gets only the environment variables that it declares.
- **Verified downloads.** A remote connector runs only if its sha256 matches the one that you give.

Details: [egress](docs/egress.md), [connector runtime](docs/connector_runtime.md).

## Connectors

The connectors and the SDK are in [open-iga/plugins](https://github.com/open-iga/plugins). OpenIGA accepts any connector that is built with the SDK, also your own. To write a connector with an LLM, run `open-iga skills build-connector`:

```sh
open-iga skills build-connector
open-iga connector inspect --wasm my-connector.wasm
open-iga connector test --help
```

## FAQ

**What is IGA?**
Identity Governance and Administration: the tools that control who has access to which system, why, and when that access must end.

**What is identity drift?**
The difference between the people who work in a company and the accounts that exist in its systems. An enabled account of a person who left is the most common example.

**Can I use OpenIGA in production?**
You can run the read-only drift check on production systems with read-only credentials. It is beta software, so check each finding before you act on it.

**Does OpenIGA need an LLM?**
No. All commands work without one. OpenIGA itself sends no data to an LLM.

**Which HR systems and apps does it support?**
Personio and AWS IAM today. You can write a connector for other systems with the [connector SDK](https://www.npmjs.com/package/@open-iga/connector-sdk) (or let an LLM build one with `open-iga skills build-connector`).

## Documentation

- `open-iga docs` prints the documentation index, and `open-iga skills` the guides for LLM agents. Both work offline.
- [llms.txt](llms.txt): the index of all docs.
- [Setup](docs/setup.md): run the server with the API and the console.
- [Identity drift](docs/workflow_identity_drift.md): how the detection works, and its limits.
- [Hypothesis](HYPOTHESIS.md): why OpenIGA starts read-only.

## License

Apache License 2.0. See [LICENSE](LICENSE).
