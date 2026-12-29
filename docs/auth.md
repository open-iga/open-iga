---
id: auth
title: Authentication and authorization
summary: Users sign in with Google OAuth2, get a session cookie for 10 hours, and each API operation allows only the roles admin or member.
---

## Purpose

Auth controls who can use open-iga and what they can do. Users sign in with Google. A role on the identity decides which API operations the user can call.

## Terms

- **Identity**: a user in open-iga. The email is the key.
- **Session**: a sign-in that is valid for 10 hours. The `sid` cookie holds its id.
- **Role**: `admin` or `member`.

## How it works

1. On start, if no admin exists, open-iga creates an admin identity from `ADMIN_USER_EMAIL`.
2. The console calls `authDetails`. open-iga returns the Google consent URL and sets the `authState` cookie.
3. The user signs in at Google. Google sends the user back to `HOST_URL/auth/google/callback`.
4. The console calls `authCallback` with `code` and `state`. open-iga checks `state` against the `authState` cookie.
5. open-iga gets the name and email from Google. It creates the identity with the role `member`, or updates the name if the identity exists.
6. open-iga reuses the active session of the identity, or creates a new one. It sets the `sid` cookie.
7. Each later request sends `sid`. open-iga finds the identity and its roles, then checks the roles of the operation.
8. `logout` deactivates the session.

## Rules and limits

- Google is the only sign-in provider.
- The Google OAuth2 client in GCP decides who can sign in. open-iga does not check the email domain. Set the user type of the OAuth consent screen to "Internal" so that only users of your Google Workspace org can sign in.
- A new user gets the role `member`.
- An identity has at most one active session.
- A session expires 10 hours after it is created. It is not extended on use.
- The `authState` cookie is valid for 20 seconds. The user must finish the Google sign-in in that time.
- All requests need a session, except `/api/health`, `authDetails` and `authCallback`. `logout` needs a session.
- Each API operation has a list of allowed roles. An operation that is not in the list is denied for all users.
- If open-iga cannot read the roles of an identity, it uses `member`.
- A user with a valid session who calls `authDetails` or `authCallback` gets `200` with a JSON body `{"redirect": "/"}`. This is not an HTTP redirect. The client must read `redirect` and go to that page.
## Interfaces

- API: `authDetails`, `authCallback`, `logout`.
- Config:
  - `ADMIN_USER_EMAIL`: email of the first admin. Required on the first run.
  - `HOST_URL`: public URL of open-iga. The Google callback URL is `HOST_URL/auth/google/callback`.
  - `GOOGLE_OAUTH_CLIENT_ID`, `GOOGLE_OAUTH_CLIENT_SECRET`: the Google OAuth2 client.
- Cookies: `authState` (CSRF state), `sid` (session id). Both are `HttpOnly`, `Secure` and `SameSite=Lax`.

## Errors

| Error | Cause | What to do |
| ----- | ----- | ---------- |
| Start fails: `ADMIN_USER is required` | No admin exists and `ADMIN_USER_EMAIL` is not set. | Set `ADMIN_USER_EMAIL`. |
| `422` missing or empty state cookie | The `authState` cookie expired (20 seconds) or was not sent. | Sign in again. |
| `422` state mismatch | `state` does not match the `authState` cookie. | Sign in again. |
| `401` with redirect to `/auth/sign-in` | No session, or the session is expired or inactive. | Sign in again. |
| `403` forbidden | The roles of the user do not allow the operation. | Use a user with the required role. |
| `400` session not found on `logout` | The session does not exist. | No action. |

## Lean mode authentication

Lean mode does not use Google OAuth, identities, or session cookies. No command uses it yet.

- Clients send `Authorization: Bearer <token>` on each API request.
- The server compares the SHA-256 hash of the token in constant time.
- An empty configured token always denies access.
- A valid token gets the role `admin`. The same role checks apply to each API operation.
- A missing, malformed, or wrong token returns `401` with `WWW-Authenticate: Bearer realm="api"` and `{"message": "Invalid or missing bearer token"}`.
- Request validation runs before the token check, the same as in normal mode. A request that fails validation returns `400` before the token check, and no handler runs.
- `/api/health` does not need a token.
- Session cookies give no access.
- The console, `/api/v1/auth/*`, and `/api/v1/users` return `404` with or without a token.
- The token is not stored in `AppConfig`, logged, or returned.
- Lean mode ignores normal-only environment variables (`HOST_URL`, `GOOGLE_OAUTH_CLIENT_ID`, `GOOGLE_OAUTH_CLIENT_SECRET`, `PORT`, `ADMIN_USER_EMAIL`, `SMTP_*`). It reads only `DATABASE_URL` (required) and `OTEL_EXPORTER_OTLP_*`.
