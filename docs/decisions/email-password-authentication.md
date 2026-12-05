---
title: Email and Password Authentication
type: decision
status: accepted
tags:
  - decisions
  - authentication
---

# Email and Password Authentication

## Decision

Use individual email addresses and passwords for the initial login system. The project owner selected this method on 2026-12-02 and requested an initial proposal to refine before implementation.

## Context

The next product increment needs to identify individual members of the installation's team. Email and password are the requested initial credentials; external identity providers are outside this increment. [Administrator-controlled TOTP](administrator-controlled-totp.md) was accepted for a subsequent increment and is now implemented.

## Consequences

The implementation will need password storage, credential validation, and account recovery. Authentication must preserve the accepted Go backend boundary and explicit inbox assignments.

This decision accepts the initial credential method. [Invitations](administrator-issued-invitations.md), [first-access administrator setup](first-administrator-setup.md), [HttpOnly cookies](session-cookies.md), and [login auditing](login-attempt-auditing.md) are accepted separately. [Authentication](../platform/authentication.md) records implemented password/session defaults and operator-assisted recovery; automated email recovery remains future work.

## New sign-in notifications

On 2026-12-03 the owner approved email notices for new accesses. Each completed password sign-in, including its required factor step, queues one informational notice. The implementation uses a transactional outbox. The owner subsequently clarified that administrators select a domain and address name using an existing saved Resend connection; this supersedes the initial separate environment-sender/key configuration. It does not add device recognition, self-service password-reset delivery, or workspace sending. See [new sign-in notifications](../platform/sign-in-notifications.md).

## Implementation status and verification

Implemented in the [Go authentication package](../../backend/internal/auth/handler.go), [password logic](../../backend/internal/auth/password.go), [authentication migration](../../backend/db/migrations/00002_authentication.sql), and [frontend forms](../../frontend/src/features/auth/auth-forms.tsx). Unit and real PostgreSQL/Redis checks passed for credential verification, uniform failures, sessions, and recovery. Browser evidence and remaining limits are recorded in [testing](../engineering/testing.md).

## Related notes

- [Authentication](../platform/authentication.md)
- [Single-team installations](single-team-installations.md)
- [Open questions](open-questions.md)
