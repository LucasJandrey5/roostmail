---
title: Shared Conversation Trash
type: subject
status: implemented
tags: [features, email, inboxes]
---

# Shared Conversation Trash

## Behavior

Delete moves the entire conversation to the shared local Trash. Every message and attachment remains stored and readable by authorized readers. Shared reading and favorites are preserved. The action changes the local placement for everyone with inbox access; it does not call the provider, send mail, purge files or permanently delete anything.

Active-inbox administrators and members with read-and-send access may delete or restore through the existing `can_change_shared_state` capability, independently of provider sending readiness. Read-only members may browse Trash and read its messages.

The reader toolbar offers Delete conversation in Inbox, Archive and Spam. It offers Move to Inbox in Trash. The selected-row toolbar offers Delete selected conversations if at least one selected conversation is outside Trash; mixed selections use one atomic request, with already-trashed targets remaining unchanged. An all-Trash selection offers Move selected conversations to Inbox and has no delete action. Sent, Favorites and search results act on their underlying conversations. There is no permanent-delete or empty-Trash control.

Deletion has the same localized English/Brazilian Portuguese labels, keyboard support, pending feedback, failure/retry and cancellation safeguards as [archive](mail-archive.md). Success clears selection, reloads the first result page, refreshes folder totals and returns an affected reader to the list. Split layout selects the first remaining result. No confirmation dialog is needed for this reversible move.

Move to Inbox explicitly restores Trash to Inbox, including conversations originally deleted from Archive or Spam. New arrivals, duplicate ingestion and provider folder refreshes preserve Trash until an authorized user restores it. Trash has no automatic local expiry.

## API and storage

The existing `PATCH /api/v1/inboxes/{id}/placement` now also accepts `{ "folder": "trash", "thread_ids": ["<conversation UUID>"] }`. The `"inbox"` target restores Trash as well as Archive. Trash accepts Inbox, Archive, Spam and existing Trash. Archive still rejects Spam/Trash; Inbox still rejects direct Spam restoration. Unsupported transitions return 409.

The same live session/MFA/CSRF, active shared-organization authority, inbox scoping and 1–100 distinct-ID limits apply. A batch rolls back if any target is missing, foreign or inaccessible. Repeated desired placement is a no-op, and conflicting actions follow commit order.

Changed conversations increment their folder version and record the session actor in a `user_move` folder event. The inbox list revision increments once per changed batch, with a transactional content-free mail hint. Moving to Trash or restoring it clears the archive cutoff. Old list/search continuations become stale; message/body snapshots retain their existing bounds.

No migration is required. The existing folder column, archive cutoff, audit events and counters support the feature. No DELETE statement, provider job or file-deletion job is created. Sent excludes trashed conversations; Favorites can still contain starred Trash messages. Placement changes do not decrement the canonical total stored-message count or change shared read state.

## Implementation and verification

- [Placement service](../../backend/internal/mail/placement.go), [handler](../../backend/internal/mail/handler.go) and [ingestion](../../backend/internal/mail/ingest.go).
- [Contract](../../api/mail.yaml), [generated client types](../../frontend/src/lib/api/schema.d.ts), [placement controls](../../frontend/src/features/mail/placement-button.tsx) and [workspace](../../frontend/src/features/mail/mail-workspace.tsx).
- [PostgreSQL fixtures](../../backend/internal/mail/trash_test.go), [HTTP fixtures](../../backend/internal/mail/handler_test.go) and [browser fixtures](../../frontend/e2e/mail-trash.spec.ts).
- Executed checks and limits: [Trash verification](../engineering/testing.md#shared-conversation-trash).

## Related notes

[Accepted shared organization](../decisions/inbox-mail-storage-and-state.md), [archive](mail-archive.md), [mail API](mail-api.md), [navigation](mail-navigation.md), [reader](mail-reader.md), [mail data model](../architecture/mail-data-model.md) and [favorites](mail-favorites.md).

[Row actions](mail-row-actions.md) additionally expose the same authorized placement from the trailing hover/keyboard group without opening a conversation.
