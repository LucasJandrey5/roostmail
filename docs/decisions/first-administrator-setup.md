---
title: First Administrator Setup
type: decision
status: accepted
tags:
  - decisions
  - authentication
  - setup
---

# First Administrator Setup

## Decision

On the first access to an uninitialized installation, show a form asking for name, email, and password. The account created by completing this setup is the initial administrator. The project owner selected this browser flow on 2026-12-02.

## Context and consequences

Setup must work before invitations or outbound email are configured. The initial administrator can then invite the remaining members. An uninitialized installation can be claimed through this form; this is the requested admission behavior, rather than a proof of the visitor's operator identity.

Go must assign the administrator role and close initial setup after success. Later visitors use login or an invitation. A completed installation must not become claimable again if an account is removed or deactivated.

## Implemented design

The singleton `installation_state` row serializes setup completion in PostgreSQL. User creation, administrator role assignment, initialization, session creation, and the success audit commit in one transaction. Concurrent submissions yield exactly one successful initial setup. The browser cannot choose its role or decide whether initialization is still allowed.

Interface states include loading, name/email/password entry, validation failure, service failure, and setup completed by another request. Non-secret input is preserved after errors. Successful setup starts a session automatically. A losing concurrent submission receives a link to sign in.

## Implementation status and verification

Implemented in the [entry form](../../frontend/src/features/auth/auth-forms.tsx), [Go handler](../../backend/internal/auth/handler.go), [transaction](../../backend/internal/auth/store.go), and [migration](../../backend/db/migrations/00002_authentication.sql). Real PostgreSQL/Redis integration tests verify concurrent setup, role assignment, session/audit atomicity, and refusal to reopen setup after deactivation. See [testing](../engineering/testing.md) for browser checks and limitations.

## Related notes

- [Authentication](../platform/authentication.md)
- [Workspace setup](../features/workspace-setup.md)
- [Administrator-issued invitations](administrator-issued-invitations.md)
