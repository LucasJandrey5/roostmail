---
title: Login Attempt Auditing
type: decision
status: accepted
tags:
  - decisions
  - authentication
  - audit
---

# Login Attempt Auditing

## Decision

Persist login attempts in a database table for auditing. The project owner requested this on 2026-12-02. Record both successful and unsuccessful attempts, including application-level throttling; runtime logs and Redis rate-limit counters do not replace the audit table.

## Implemented record

The `login_attempts` table is defined by the [authentication migration](../../backend/db/migrations/00002_authentication.sql).

| Field | Purpose |
| --- | --- |
| `id` | Stable audit record identifier. |
| `occurred_at` | Server-side timestamp of the attempt. |
| `attempted_email` | Bounded submitted login identifier; nullable when no valid identifier can be extracted. |
| `user_id` | Nullable account association, allowing unknown-account attempts to be recorded. |
| `ip_address` | Trusted-chain client address when configured, otherwise the immediate peer address. |
| `user_agent` | Bounded, untrusted browser/client descriptor. |
| `outcome` | Success, failure, throttled, processing error, or pending second step. |
| `reason_code` | Safe internal classification, separate from generic public errors. |
| `request_id` | Correlation identifier without a session credential. |

Never persist passwords, password hashes, raw cookies, session or invitation/reset tokens, TOTP codes, or TOTP seeds in audit records. Bound and sanitize submitted metadata; do not store request bodies. Email, address, and client metadata require restricted access and a defined retention policy.

## Integrity and failure behavior

Go writes records for attempts reaching the application login handler, including invalid input, rejected CSRF/origin checks, inactive/unknown accounts, and throttling where storage is available. Infrastructure-rejected traffic is outside this handler's coverage. Normal application endpoints can only append or read records. Audit browsing is administrator-only, enforced in Go, with 50 records per id-cursor page. Setup, invitation acceptance, password change, and recovery record their resulting sessions with distinct reason codes.

Successful auditing and session creation commit atomically. Required audit failure returns a safe service error and issues no new session. A database outage cannot itself be persisted into that unavailable table; operational reporting omits underlying query errors and submitted secrets. Redis limiter failures are audited if PostgreSQL is available. Records are retained without automatic deletion while retention duration remains undecided. The schema nulls the user association on future SQL account deletion while preserving the submitted identifier. No account-deletion API or retention job exists. The primary id index supports paging; a user/time index supports account investigation. A separate tamper-proof audit sink or restricted database role has not been added.

Compose leaves `TRUSTED_PROXY_CIDRS` empty: the IP then identifies the Next.js connection, and IP limits are shared across that proxy. Real client attribution requires a controlled ingress that replaces caller-supplied forwarding headers before Go trusts the configured chain. Next.js rewrites alone do not provide that guarantee. See [authentication](../platform/authentication.md).

[TOTP](../platform/totp.md) now records password acceptance as `pending` when another step is required. Factor verification/recovery and lifecycle operations append safe classified events. A completed login is successful only when the required proof, session, and audit commit together.

## Implementation status and verification

Implemented in the [authentication migration](../../backend/db/migrations/00002_authentication.sql), [audit insertion/query code](../../backend/internal/auth/store.go), [login outcomes](../../backend/internal/auth/handler.go), and [administrator viewer](../../frontend/src/features/auth/workspace.tsx). Real PostgreSQL/Redis checks passed for known/unknown users, success/failure/throttling, rejected requests, failed audit rollback, secret exclusion, authorization, and pagination. Metadata-bound and untrusted-forwarding unit checks also passed. See [testing](../engineering/testing.md) for browser evidence; production client-IP attribution remains unverified.

## Related notes and sources

- [Authentication](../platform/authentication.md)
- [Data model](../architecture/data-model.md)
- [OWASP Logging Cheat Sheet](https://cheatsheetseries.owasp.org/cheatsheets/Logging_Cheat_Sheet.html): authentication events, event attributes, sensitive-data exclusion, access, and retention. Consulted on 2026-12-02.
