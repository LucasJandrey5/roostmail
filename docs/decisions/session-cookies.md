---
title: Session Cookies
type: decision
status: accepted
tags:
  - decisions
  - authentication
  - sessions
---

# Session Cookies

## Decision

Keep browser authentication in an `HttpOnly` cookie. The project owner selected this mechanism on 2026-12-02.

## Context and consequences

The cookie carries a session credential; it must not contain the password. Go remains responsible for authentication and authorization. `HttpOnly` prevents direct JavaScript access to the cookie, but authenticated operations still require appropriate CSRF protection.

## Implemented design

Use a random 32-byte opaque token, store only its SHA-256 hash and session state in PostgreSQL, and set a host-scoped cookie with `Secure` and explicit `SameSite=Lax`. HTTPS uses the `__Host-ti_session` name. Explicit local HTTP development uses `ti_session`; insecure HTTP must be opted into in server configuration. Sessions expire after seven days absolute or 24 hours idle. Logout, deactivation, password change, and recovery enforce server-side revocation. [Authentication](../platform/authentication.md) records CSRF binding and current configuration. These are implemented application defaults chosen while delivering the authorized feature.

[TOTP](../platform/totp.md) distinguishes restricted password sessions from fully verified sessions in PostgreSQL. Incomplete factor/enrollment sessions expire after ten minutes and cannot use ordinary protected APIs. Completing verification rotates the cookie; enabling/disabling a factor or replacing recovery codes revokes prior sessions. Cookie possession alone never bypasses current factor policy.

## Implementation status and verification

Implemented in [session and CSRF controls](../../backend/internal/auth/security.go) and [session queries](../../backend/internal/auth/store.go). Unit and real PostgreSQL/Redis integration checks cover cookie attributes, CSRF rejection, idle/absolute expiry, logout replay, deactivation, and password-driven revocation. Production TLS/proxy behavior remains deployment-specific and unverified. See [testing](../engineering/testing.md).

## Sources

- [OWASP Session Management Cheat Sheet](https://cheatsheetseries.owasp.org/cheatsheets/Session_Management_Cheat_Sheet.html): cookie attributes, session expiry, and server-side invalidation. Consulted on 2026-12-02.
