---
id: egress
title: Connector egress
summary: A connector can send HTTPS requests only to hosts in its allowedDomains and only to the method and path of an endpoint that the manifest declares for the running operation; open-iga blocks all other requests.
---

## Purpose

A connector runs in a WASM sandbox and has no direct network access. It sends each request through open-iga. open-iga checks the request against the manifest, so a connector can only call what it declared and what the admin saw at onboarding.

## Terms

- **Egress**: an outgoing HTTP request from a connector.
- **`allowedDomains`**: the list of host patterns in the manifest. A pattern can use `*`, for example `*.amazonaws.com`.
- **Endpoint**: a `method` and `url` that the manifest declares for one operation, for example `entitlements.group.grant`.
- **Path parameter**: a `{name}` segment in an endpoint URL. It matches one path segment.

## How it works

1. The connector calls `fetch` from the SDK. open-iga gets the request.
2. open-iga checks that the URL uses HTTPS.
3. open-iga checks that the host matches a pattern in `allowedDomains`.
4. open-iga checks that the host, method and path match an endpoint of the operation that runs now.
5. open-iga sends the request and returns the status and body to the connector.

## Rules and limits

- Only HTTPS is allowed.
- A connector can only use the endpoints of the operation that runs now. For example, `grant` cannot call an endpoint that only `revoke` declares.
- The host must match exactly, and the method must match. If the request has no method, open-iga uses `GET`.
- open-iga does not check the port. An endpoint `https://example.com/path` also allows `https://example.com:8443/path`.
- The path must have the same number of segments as the declared path. Each segment must match exactly, or match a `{name}` path parameter.
- A path parameter value can contain only letters, digits and `. _ ~ @ : -`. It cannot be `.` or `..`.
- open-iga checks the decoded path, but sends the URL as the connector wrote it. So `/v1%2Fusers` matches a declared `/v1/users`, and the upstream server can read it as a different path.
- open-iga does not check the query string, the headers or the body.
- An endpoint URL can contain `{{VAR}}`, where `VAR` uses only letters, digits, and underscores (`A-Z`, `a-z`, `0-9`, `_`). Every `{{VAR}}` placeholder must be declared in the top-level `config` or that operation's `config` and requires a non-empty environment value, resolved as `VAR__TENANT`, then `VAR` (manifest `default` values do not resolve endpoint placeholders). See `connector-onboarding`.
- open-iga does not follow redirects. The connector gets the `3xx` response and must call the new URL through `fetch`, where open-iga checks it again.
- open-iga blocks requests to private, loopback, link-local, multicast and unspecified IP addresses. It does not block shared address space (`100.64.0.0/10`).
- open-iga reads at most 16 MiB of a response body and drops the rest.
- An operation with no declared endpoints cannot send any request.

## Interfaces

- SDK: `fetch` in `@open-iga/connector-sdk`.
- Manifest: `allowedDomains`, and `endpoints` (`method`, `url`, `description`) on each operation.

## Errors

open-iga returns the error to the connector as a failed `fetch` with a status and a message.

| Error | Cause | What to do |
| ----- | ----- | ---------- |
| `403` `must be a valid https url` | The URL is not valid or does not use HTTPS. | Use an HTTPS URL. |
| `403` `host ... is not in the connector's allowed domains` | The host does not match `allowedDomains`. | Add the host to `allowedDomains`. |
| `403` `host ... does not match any endpoint declared for this operation` | The operation declares no endpoint on this host. | Declare the endpoint on the operation. |
| `403` `method ... does not match any endpoint` | The operation declares the host but not this method. | Declare the endpoint with this method. |
| `403` `path ... does not match any endpoint` | The path does not match a declared path. | Fix the path, or declare it with path parameters. |
| `502` `request to ... failed` | The network failed, or the host resolves to a private IP address. | Check the host and the network. |
