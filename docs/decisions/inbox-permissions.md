---
title: Inbox Permissions
type: decision
status: accepted
tags:
  - decisions
  - inboxes
  - permissions
---

# Inbox Permissions

## Decision

Active administrators have automatic access to every inbox without explicit membership. Members require an individual assignment per inbox. An assignment grants either read-only access or read-and-send access. The project owner accepted these choices and authorized implementation on 2026-12-02.

## Consequences

Administrator access includes configuration, membership management, reading, and sending. Inactive inboxes remain visible to administrators, but sending is blocked while inactive. Members cannot access inactive inboxes. Inactive accounts have no access, regardless of role or assignments.

Only administrators change assignments. Read-and-send includes reading; there is no send-only level. Removing an assignment revokes access on subsequent protected requests. Account or inbox deactivation preserves assignments, and reactivation restores them. Administrator access cannot be restricted by adding a read-only membership; administrators are excluded from the membership editor.

The implementation records grants, permission changes, and revocations in a durable audit table in the same transaction. Identical repeated changes are no-ops. The first increment retains this history without automated deletion; an audit viewer and retention policy are future work.

## Implementation and verification

[Inbox access](../features/inbox-access.md) owns runtime behavior, API locations, and verification evidence. Message content and email delivery are later milestones; their endpoints must reuse the same authorization policy when added.

The accepted [mail storage/state extension](inbox-mail-storage-and-state.md), selected on 2026-12-03, originally allowed personal reads; the owner's later [shared-reading selection](../features/shared-mail-reading.md) lets every authorized reader change the common inbox read marker. Shared archive/move/restore requires an active inbox and an administrator or read-and-send assignment. [Shared inbox favorites](../features/mail-favorites.md) now implement this organization authority with a distinct `can_change_shared_state` capability; shared folder moves remain future work. Shared reading and shared organization require distinct capabilities; local organization does not depend on provider sending readiness. The extension preserves administrators' read access to inactive inboxes and members' active-inbox restriction.

## Related notes

- [Single-team installations](single-team-installations.md)
- [Data model](../architecture/data-model.md)
