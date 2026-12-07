---
title: Authentication
type: subject
status: implemented
tags: [platform, authentication]
---

# Authentication

## Purpose

Identify individual users with email and password, preserve browser access in an HttpOnly cookie, and record login attempts. Go owns identity, sessions, and authorization. Inbox content follows the separate [inbox policy](../features/inbox-access.md).

## First access and admission

An uninitialized installation shows name, email, and password fields at `/`. Completing the form creates the first administrator and starts a session. Go locks the singleton `installation_state` record and creates the user, initialization state, session, and success audit in one PostgreSQL transaction. Exactly one concurrent initial submission succeeds. Deactivating accounts does not reopen setup. There is no installation code or local bootstrap command.

After initialization, `/` and `/login` show login or the authenticated workspace. Administrators create member invitations, copy the one-time displayed link, and share it privately. Invitations expire after 72 hours; reissue revokes the previous pending invitation for that address. Revocation, expiry, and single use are enforced in Go and PostgreSQL. Each recipient supplies a name and their own password. The server assigns the member role. Manually shared invitations do not prove email ownership; no verified-email claim or public signup is implemented.

Administrators can list users and deactivate/reactivate members. Deactivation revokes sessions. An administrator cannot deactivate their own account or another administrator through the member endpoint. Role promotion and account deletion are not exposed. The team screen shows up to 500 users and the 100 most recent invitations.

## Passwords

Use 15–128 Unicode code points, normalize passwords to NFC, preserve spaces, and reject NUL, repeated-character passwords, and a small local starter list of common long choices. There are no composition rules, periodic password changes, or remote password checks. This starter list is not a comprehensive compromised-password corpus.

Passwords use `golang.org/x/crypto/argon2` Argon2id, version 19, 64 MiB memory, three passes, one lane, a random 16-byte salt, and a 32-byte key. Encoded hashes include the fixed parameters. Verification rejects unsupported or unbounded parameters and compares keys in constant time. Four concurrent derivations bound memory use; other derivations wait within request deadlines. Unknown users take a dummy hash verification path. Wrong passwords, unknown users, and inactive accounts receive the same public error.

## Sessions and CSRF

Only a random 32-byte opaque credential is sent in the session cookie; PostgreSQL stores its SHA-256 hash. Session lifetime is seven days absolute and 24 hours idle. Protected requests check the current user role, active state, session expiry, and revocation in Go, and update last activity. Logout revokes the current session. Password change and recovery revoke all previous sessions and issue a fresh session.

HTTPS uses `__Host-ti_session`, `HttpOnly`, `Secure`, `Path=/`, no Domain attribute, explicit `SameSite=Lax`, and a seven-day Max-Age. Explicit local HTTP development uses `ti_session` without Secure. `APP_ORIGIN` is required; HTTP requires `AUTH_ALLOW_INSECURE_HTTP=true`. No session credential is placed in local/session storage. Private API responses use `Cache-Control: no-store`.

`GET /api/v1/auth/context` returns initialization state, the current user or null, a CSRF token, and nullable MFA state (`ready`, `verify`, or `enroll`). The synchronizer token is held in a separate HttpOnly cookie and its hash/state is stored in Redis for one hour, bound to the current session or pre-login browser state. Mutations require the matching custom header, cookie, exact configured Origin, and JSON content type. The opt-in `ProtectUpload` wrapper permits multipart only for the private draft file PUT route, preserving the same session/MFA/Origin/session-bound token checks with a bounded 90-second request context. Other mutations remain JSON-only. Tokens are renewed after session changes; an unavailable CSRF store rejects mutations. Frontend code deduplicates concurrent context requests and clears private state through navigation on logout/session expiry.

## Throttling and login audit

Redis applies shared 15-minute counters per action and hashed account/client address: ten attempts per account and 60 per connection/client address. Successful requests also consume the limit. Limits expire; there is no permanent account lockout. Redis failure prevents authentication and is recorded when PostgreSQL is available.

The [login audit](../decisions/login-attempt-auditing.md) table records successes, failures, throttled requests, invalid login bodies, rejected login CSRF/origin requests, and MFA lifecycle outcomes. Password acceptance awaiting MFA is `pending`; successful factor proof and its session commit atomically. Success auditing and session creation commit together; required audit failure prevents a session. A database outage cannot be persisted into the unavailable database. Logs report a safe operational error without underlying query details or request bodies. Setup, invitation acceptance, password change, and recovery also record the resulting authenticated session with distinct reason codes.

Administrators can browse 50 audit records at a time with an id cursor. Member/anonymous access is rejected in Go. Records have no automatic deletion: retention duration remains undecided. Normal application endpoints cannot edit or delete them; a separate tamper-proof store or database audit role is not implemented.

`TRUSTED_PROXY_CIDRS` defaults empty. Audit and IP limits then use the immediate connection address; with Next.js rewrites this is the frontend proxy address. Configure forwarding trust only behind an ingress that replaces caller-supplied forwarding headers. Go walks a trusted chain from right to left. Next.js rewrites alone preserve caller-supplied `X-Forwarded-For`, so Compose deliberately does not trust those headers. Production ingress/client-IP behavior requires deployment-specific verification.

## Recovery and TOTP

Members can change their password by supplying the current password. Automated password-reset email delivery remains unimplemented. The installation operator can run `docker compose -f deploy/compose.dev.yaml run --rm api go run ./cmd/recover-account`. Enter the account email interactively; the command displays a single-use recovery link valid for 30 minutes. Share it privately after verifying the owner. No password is chosen or revealed by the operator, and recovery works for the last administrator without a session. Generating another recovery link revokes prior unused links. No public emailed forgot-password flow exists.

Invitation and recovery tokens travel in URL fragments, are captured into browser memory and removed from the visible URL, then sent only in API request bodies. Refreshing a link page after the fragment is removed requires reopening the original link. Recovery tokens and invitation tokens are hashed in PostgreSQL.

[TOTP](totp.md) is implemented with optional and required installation policies controlled by administrators. Enrolled users always complete a second step. Password-only sessions are restricted until verification or required enrollment is complete; Go enforces this on every protected operation. Password recovery preserves the factor. Account settings provide enrollment, single-use recovery codes, regeneration, and optional-mode disabling; required-mode replacement is an operator action. See the focused note for encryption-key configuration, session transitions, recovery, and verification.

## New sign-in notices

Completed sign-ins enqueue one [security notice](sign-in-notifications.md) in the same transaction as the session and success audit. MFA must be complete first. The administrator configures the installation sender from a saved Resend connection/domain in Your account. The worker sends localized notices using that connection's encrypted credential; provider failures do not block login. Routine session activity and credential/factor-management rotations do not create notices. No verified-email claim or device-recognition behavior is added.

## Implementation locations

- [Authentication handlers](../../backend/internal/auth/handler.go), [session/CSRF/throttling controls](../../backend/internal/auth/security.go), [password logic](../../backend/internal/auth/password.go), and [transactions](../../backend/internal/auth/store.go).
- [Authentication migration](../../backend/db/migrations/00002_authentication.sql) and [operator recovery command](../../backend/cmd/recover-account/main.go).
- [API wiring](../../backend/internal/app/api.go), [configuration](../../backend/internal/platform/config/config.go), and [OpenAPI](../../api/openapi.yaml).
- [Entry gate](../../frontend/src/features/auth/auth-gate.tsx), [forms](../../frontend/src/features/auth/auth-forms.tsx), [team/account/audit UI](../../frontend/src/features/auth/workspace.tsx), and [API client](../../frontend/src/lib/api/auth.ts).

## Verification

Go unit checks and six real PostgreSQL/Redis integration cases verify concurrent setup and invitation consumption, session expiry/replay, uniform login errors, audit success/failure/throttling, CSRF/origin rejection, audit/session rollback, administrator authorization, deactivation/reactivation, password change/recovery, expired/replayed links, and audit pagination. Integration checks own temporary schemas and Redis key prefixes; they do not reset development data. See [testing](../engineering/testing.md) for commands and browser verification.

The disposable browser suite passed all 14 Chromium cases, including four desktop/mobile account journeys and ten status/theme cases. It covers setup/login, invitations, role enforcement, HttpOnly cookies, password-change revocation, deactivation/reactivation, login audit, logout, and initial Team failure followed by retry. The independent finish reviewer scored the named retry recovery fix resolved and returned `ship` for that fix. `make check` passed Go tests/vet, frontend lint/typecheck, and production build. The development installation returned readiness 200 and uninitialized account context; no test administrator was created there.

A one-iteration local container benchmark measured Argon2id hashing at approximately 331 ms and 64 MiB allocation on an AMD Ryzen 5 3600. This is local tuning evidence, not a production throughput claim. Production TLS/proxy configuration, other browser engines, and full assistive-technology behavior remain unverified.

## Related notes and sources

- [Email/password decision](../decisions/email-password-authentication.md), [first administrator](../decisions/first-administrator-setup.md), [cookies](../decisions/session-cookies.md), and [invitations](../decisions/administrator-issued-invitations.md).
- [HTTP API](../architecture/http-api.md), [data model](../architecture/data-model.md), and [open questions](../decisions/open-questions.md).
- [OWASP Authentication](https://cheatsheetseries.owasp.org/cheatsheets/Authentication_Cheat_Sheet.html), [Password Storage](https://cheatsheetseries.owasp.org/cheatsheets/Password_Storage_Cheat_Sheet.html), [Session Management](https://cheatsheetseries.owasp.org/cheatsheets/Session_Management_Cheat_Sheet.html), and [CSRF Prevention](https://cheatsheetseries.owasp.org/cheatsheets/Cross-Site_Request_Forgery_Prevention_Cheat_Sheet.html).

Implementation and sources checked on 2026-12-02. Durations and local limits are application defaults, not claims of certification.

## Interface language

The [internationalization layer](../architecture/internationalization.md) supplies English-default and Brazilian Portuguese account forms, invitation/recovery screens, team management, and audit labels. A browser preference is available before login and retained after logout. Structured field errors supplement the existing English API diagnostics; credential failures remain generic. Language changes preserve unsaved inputs and invitation/recovery tokens already scrubbed from the visible URL.


## Authenticated landing and configuration routes

Successful setup, sign-in, invitation acceptance, and completed second-factor verification continue to return to `/`, which now opens the Mail inbox. Configuration has its own `/settings` route and team, audit, account, and Resend subroutes. These routes use the same AuthGate and restricted-session checks as home; administrator-only controls remain role gated and Go remains authoritative for every API operation. The workspace logo returns to Mail and the gear opens configuration. See [navigation](../features/mail-navigation.md) and [route verification](../engineering/testing.md#mail-home-and-configuration-routes).
