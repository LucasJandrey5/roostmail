---
title: Administrator-Issued Invitations
type: decision
status: accepted
tags:
  - decisions
  - authentication
  - users
---

# Administrator-Issued Invitations

## Decision

For the first version, administrators invite team members, and each recipient chooses their own password. The project owner selected this admission model on 2026-12-02 while refining the [authentication proposal](../platform/authentication.md).

## Context and consequences

One installation serves one team. Administrator-issued invitations control who joins that team and let each member define their own credentials. Public signup and administrator-selected temporary member passwords are outside this admission flow.

The initial administrator uses the separately accepted [first-access setup](first-administrator-setup.md), because no administrator exists to issue that first invitation. Member admission does not independently grant inbox-content authority; [inbox access](../features/inbox-access.md) defines current administrator and member policy.

The implemented administration interface generates a link displayed once for private sharing. It expires after 72 hours; reissue revokes the prior pending link, and administrators can revoke unused links. Recipients provide a name and their own password, and Go assigns the member role. Link hashes and atomic consumption are stored in PostgreSQL. Email delivery and verified email ownership remain unimplemented.

## Implementation status and verification

Implemented in [handlers](../../backend/internal/auth/handler.go), [invitation transactions](../../backend/internal/auth/store.go), and [team UI](../../frontend/src/features/auth/workspace.tsx). Real PostgreSQL/Redis integration checks cover member-only role assignment, expiry, replay, concurrent consumption, revocation, reissue, and administrator authorization. See [testing](../engineering/testing.md) for browser checks. No email delivery is claimed.

## Related notes

- [Email and password authentication](email-password-authentication.md)
- [Single-team installations](single-team-installations.md)
- [Inbox access](../features/inbox-access.md)
- [Open questions](open-questions.md)
