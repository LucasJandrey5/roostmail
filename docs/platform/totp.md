---
title: TOTP and Team Requirement
type: subject
status: implemented
tags: [platform, authentication, mfa]
---

# TOTP and Team Requirement

## Purpose

Add an authenticator second step to email/password authentication. Administrators choose whether enrollment is optional or required for the whole installation. The default is optional; no existing installation is silently switched to required mode.

## Policy and access

Every enrolled account requires its authenticator or an unused recovery code at each new sign-in, even in optional mode. Required mode applies to all users, including administrators, with no workspace-access grace period. The administrator must enroll their own factor before enabling required mode. Policy changes require the current password and fresh factor proof, and are recorded in the authentication audit.

Go checks the live policy and session proof on every protected account, inbox, and provider operation through shared authentication protection. A password-only session can access context, factor setup/verification, and logout; it cannot access the ordinary account, administration, or inbox APIs while a required step is incomplete. Existing unenrolled sessions are gated on their next request when required mode is enabled. Data already returned to a browser is not remotely erased.

Restricted password sessions expire after ten minutes. Existing unenrolled sessions receive a ten-minute enrollment window when required mode is enabled; after expiry they must sign in again. Successful verification rotates the opaque HttpOnly session credential. A genuine pending password sign-in then queues its [new-access notice](sign-in-notifications.md); optional enrollment and factor-management rotations do not create another login notice. A pending password match is audited as `pending`, not a completed successful login. Full sessions retain the documented seven-day absolute and 24-hour idle limits. Password recovery preserves the enrolled factor and issues a restricted session until MFA is completed. Password changes from a fully verified session preserve its MFA assurance and revoke prior sessions.

## Account settings

Your account groups password, personal two-step verification, and the administrator-only team requirement into distinct neutral panels. The personal panel shows the authenticator state and separates recovery-code replacement from disabling. Password and factor proof appear inline only after choosing an action, alongside its specific consequences. Cancel clears that confirmation's inputs and returns focus to its trigger. Successful recovery-code replacement still shows the new codes once. Copy stays concise: labels carry code format, summaries show state/counts, and explanations are reserved for consequences, required-policy restrictions, setup instructions/expiry, and recovery-code storage. Routine code inputs have no repeated usage hint.

Team policy uses compact native optional/required radio choices, a short scope statement, and a badge for the currently saved policy. A changed choice remains unsaved until the administrator reviews its consequences and submits current-password and fresh-factor proof. Canceling the confirmation returns to the choice; canceling the unsaved choice restores the saved policy. Opening a confirmation never changes server policy.

## Enrollment and factor lifecycle

Your account contains two-step verification settings. Enrollment requires the current password, creates a random 160-bit secret, and returns an `otpauth` URI and manual Base32 key only to that session. A browser-local QR canvas uses `qrcode` 1.5.4, loaded only when needed; no QR service receives the secret. The pending secret is encrypted and expires after ten minutes. Restarting setup replaces the prior pending secret; another session cannot confirm it. A valid first code is required before the factor is enabled.

Enrollment, verification, factor management, and policy forms use catalog-based focused feedback in English and Brazilian Portuguese, including missing passwords/codes. Empty submissions are handled locally before a request consumes the shared MFA attempt allowance. Backend validation remains authoritative.

The implementation uses HMAC-SHA-1, six digits, 30-second periods, and a one-step clock tolerance in each direction. Servers and devices must have synchronized clocks. Accepted counters must strictly increase, enforced transactionally; a code cannot be reused across concurrent sessions. TOTP is implemented with Go's standard crypto library and checked against RFC 6238 vectors. The URI names RoostMail as issuer.

Enabling a factor revokes prior sessions, establishes a new verified session, and shows ten random 128-bit recovery codes once. The user can download them and acknowledge storage. Codes remain only in component memory until leaving the view; the database stores SHA-256 hashes. Each code can be used once in place of an authenticator code. Recovery use and counter advancement commit atomically with the new session and required audit event.

Replacing recovery codes requires the current password and fresh TOTP/recovery proof, invalidates all prior codes, and revokes other sessions. Disabling a factor also requires both proofs, removes its recovery codes, and revokes prior sessions. It is forbidden while policy is required. In optional mode users can disable and enroll a replacement authenticator. Required-mode factor replacement currently uses the installation-operator reset described below; there is no administrator HTTP endpoint for removing another person's factor.

All authenticated MFA proof and management requests share a limit of ten per account and 60 per immediate/trusted-chain client address per 15 minutes. The counters survive session rotation and fail closed on Redis failure. Invalid codes, malformed proof bodies, rejected CSRF requests, limiter errors, policy changes, enrollment, recovery, regeneration, disabling, and operator resets use safe audit classifications. No seed, recovery code, password, cookie, or request body is included in audit rows or logs. Infrastructure-rejected traffic remains outside application audit coverage.

## Encryption key and operator recovery

Seeds use AES-256-GCM with a fresh nonce, a versioned envelope, and account-bound authenticated data. Supply a persistent raw 32-byte file through `AUTH_TOTP_KEY_FILE`, or a base64 32-byte key through `AUTH_TOTP_ENCRYPTION_KEY` (environment takes precedence). Missing or invalid material stops startup. Never generate a new key on each API restart or put it in source, a client bundle, documentation examples, or logs.

Development Compose creates the key once in the `auth_keys` named volume through the one-shot `auth-key` service. It uses a private file and mounts the volume read-only in application containers. Normal restarts and `make stop` retain it; deleting that volume loses the ability to decrypt enrolled secrets. Back up the key securely alongside the database recovery procedure, with appropriate separation and access controls. Production key storage, rotation, and backup/restore remain deployment work, not verified release capabilities.

If all authenticators/recovery codes are lost, a trusted installation operator verifies the account owner and runs:

```sh
docker compose -f deploy/compose.dev.yaml run --rm api go run ./cmd/reset-totp
```

The command asks for the email and explicit `RESET`, removes the factor and recovery codes, revokes all sessions, and appends an operator audit event. It never turns required policy off: the next password sign-in must enroll again. Ordinary password recovery never performs this reset. Operator identity verification is an operational responsibility; outbound recovery notifications are not implemented.

## Implementation locations

- [Migration](../../backend/db/migrations/00004_totp.sql), [cryptography](../../backend/internal/auth/totp.go), [transactions](../../backend/internal/auth/totp_store.go), and [HTTP lifecycle](../../backend/internal/auth/totp_handler.go).
- [Shared account/session protection](../../backend/internal/auth/handler.go), [session creation and audit](../../backend/internal/auth/store.go), [configuration](../../backend/internal/platform/config/config.go), [operator command](../../backend/cmd/reset-totp/main.go), and [Compose keys](../../deploy/compose.dev.yaml).
- [Account and gate UI](../../frontend/src/features/auth/totp.tsx), [auth gate](../../frontend/src/features/auth/auth-gate.tsx), [styles](../../frontend/src/features/auth/auth.css), [English catalog](../../frontend/messages/en.json), and [Brazilian Portuguese catalog](../../frontend/messages/pt-BR.json).
- [OpenAPI contract](../../api/openapi.yaml), [unit checks](../../backend/internal/auth/totp_test.go), [integration checks](../../backend/internal/auth/totp_integration_test.go), and [browser journeys](../../frontend/e2e/totp.spec.ts).

## Verification

On 2026-12-03, `make check`, all eleven real PostgreSQL/Redis authentication cases, 14 existing account/status browser cases, 24 internationalization cases, both isolated TOTP browser journeys, and the inbox PostgreSQL/HTTP checks plus twelve inbox/status browser cases passed. Verified evidence is maintained in [testing](../engineering/testing.md). Unit checks cover RFC vectors, leading-zero-compatible code generation, clock tolerance/replay, authenticated encryption, account binding, tampering, malformed envelopes, recovery-code structure, and key configuration. Real PostgreSQL/Redis tests cover restricted access, required policy transitions, session expiry/revocation, single-use and concurrent recovery, password-reset bypass prevention, enrollment binding/expiry, audit rollback, code regeneration, disabling, and operator reset with required re-enrollment.

The dedicated browser suite runs each desktop/mobile project in its own disposable Compose installation, with separate policy, encryption keys, and rate counters. It covers English/light desktop and Portuguese/dark mobile, enrollment and browser-local QR rendering, language changes without losing the pending key, one-time recovery display/download, policy changes, existing-session gating, member enrollment, rejected codes, recovery sign-in, and restoring optional policy. Empty submissions in every TOTP form receive focused localized errors even with the browser locale set to English. These installations never initialize or reset development accounts. Physical authenticator scanning, other browser engines, full assistive-technology behavior, production TLS/ingress, and production key recovery have not been independently verified.

## Related notes and sources

- [Authentication](authentication.md), [administrator-controlled TOTP decision](../decisions/administrator-controlled-totp.md), [data model](../architecture/data-model.md), and [local development](../engineering/local-development.md).
- [RFC 6238](https://www.rfc-editor.org/rfc/rfc6238): moving counter, validation window, replay prevention, and test vectors.
- [OWASP MFA guidance](https://cheatsheetseries.owasp.org/cheatsheets/Multifactor_Authentication_Cheat_Sheet.html): factor lifecycle and recovery.
- [node-qrcode](https://github.com/soldair/node-qrcode): browser canvas rendering. Sources checked on 2026-12-03.
