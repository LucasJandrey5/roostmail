---
title: Administrator-Controlled TOTP
type: decision
status: accepted
tags:
  - decisions
  - authentication
  - mfa
---

# Administrator-Controlled TOTP

## Decision

Administrators choose whether TOTP is mandatory. The owner accepted this direction on 2026-12-02 and requested implementation on 2026-12-03. It is now implemented alongside email/password authentication.

## Implemented behavior

This increment uses an installation-wide optional/required policy, applying equally to members and administrators. Optional mode allows self-enrollment; enrolled users always verify a second factor at sign-in. Enabling required mode needs the administrator's own enrolled factor, current password, and fresh proof. Existing unenrolled sessions are restricted immediately on their next request, without a workspace-access grace period.

Password acceptance creates a ten-minute restricted session when verification or enrollment is incomplete. Every protected Go feature checks the current policy and factor assurance. Verified enrollment, encrypted seeds, transactional replay protection, rate limits, one-time recovery codes, session rotation/revocation, and an audited operator reset complete the initial lifecycle. Password recovery preserves the factor. Required-mode device replacement currently needs the installation operator; production key rotation and backup/restore remain follow-up work.

## Implementation status and verification

See [TOTP and team requirement](../platform/totp.md) for exact defaults, code locations, deployment configuration, verification evidence, and limitations. [Unit checks](../../backend/internal/auth/totp_test.go), [real-service integration checks](../../backend/internal/auth/totp_integration_test.go), and [browser journeys](../../frontend/e2e/totp.spec.ts) cover the implementation. This note records product intent; it does not certify a production deployment.

## Related notes and sources

- [Authentication](../platform/authentication.md) and [open questions](open-questions.md).
- [OWASP MFA guidance](https://cheatsheetseries.owasp.org/cheatsheets/Multifactor_Authentication_Cheat_Sheet.html).
- [RFC 6238](https://www.rfc-editor.org/rfc/rfc6238).

Sources checked on 2026-12-03. Concrete scope and lifecycle defaults were chosen while implementing the authorized increment.
