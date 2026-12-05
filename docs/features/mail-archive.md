---
title: Shared Conversation Archive
type: subject
status: implemented
tags: [features, email, inboxes]
---

# Shared Conversation Archive

## Behavior

Archive moves the entire conversation, including every message, from Inbox to Archive for everyone with access to that inbox. It preserves shared reading and favorites. The action is local; it never moves provider folders, sends mail or deletes content. Administrators and members with read-and-send access may organize active inboxes through the independent shared-state capability. Read-only members may browse Archive.

The reader toolbar exposes Archive conversation for Inbox conversations and Move to Inbox for archived conversations, including deep links once metadata is loaded. The selected-row toolbar exposes the same actions for the current page: all-Archive selections restore to Inbox; Inbox or mixed Inbox/Archive selections archive. An all-Trash selection now offers Move to Inbox through [shared Trash restoration](mail-trash.md). Archive still rejects Spam/Trash, and mixed selections containing them have no archive action. Sent and Favorites remain views: organizing from them changes the underlying conversation placement.

Controls use localized English/Brazilian Portuguese names, keyboard support, pending feedback and explicit retry after failure. Successful actions reload the first page, clear selection, refresh folder totals and return an affected reader to the list; split layout then selects the first remaining result. Search submissions remain in memory, but their results are reloaded after an explicit placement change. Other open readers/search pages retain the existing snapshot rules. Cancellation and a final scope check after CSRF retrieval prevent stale navigation from submitting a pending action; an already committed change cannot be undone by aborting its response.

A genuinely new inbound message later than the archive cutoff reopens the conversation in Inbox through existing ingestion. Duplicate ingestion, older historical arrivals and outgoing messages preserve Archive. The cutoff is the later of database transaction time and the conversation's latest activity, so imported future timestamps do not reopen a newly archived conversation immediately.

## API and storage

`PATCH /api/v1/inboxes/{id}/placement` accepts `{ "folder": "archive", "thread_ids": ["<conversation UUID>"] }` or `"inbox"`. The [Trash extension](mail-trash.md) adds the `"trash"` target and Inbox restoration from Trash. It requires 1–100 distinct UUIDs, a live authenticated/MFA-ready session, fresh CSRF and active shared-organization authority. Unknown fields and malformed input are rejected. Go scopes every target to the inbox, holds authority and the inbox state lock through commit, and rolls back the entire batch if any target is missing, inaccessible or has an unsupported transition. Unknown/inaccessible resources return 404, insufficient organization authority returns 403, and unsupported existing placement returns 409.

Explicit desired placement is idempotent. Repeating it does not change the cutoff, audit, folder version or list revision. Conflicting actions follow commit order. A change increments each affected conversation's folder version, records a `user_move` event with the session actor in `mail_folder_events`, increments the inbox list revision once and emits a transactional content-free change hint. Old list/search cursors become stale. Message identities, bodies, read versions and favorite flags are unchanged.

The response contains `inbox_id`, `list_revision` and the confirmed conversation summaries. No migration is required: migration 8 already supplies folder/version/cutoff/audit storage.

## Implementation and verification

- [Placement service](../../backend/internal/mail/placement.go), [HTTP handler](../../backend/internal/mail/handler.go) and [ingestion](../../backend/internal/mail/ingest.go).
- [Contract](../../api/mail.yaml), [typed client](../../frontend/src/features/mail/api.ts), [placement control](../../frontend/src/features/mail/placement-button.tsx) and [workspace integration](../../frontend/src/features/mail/mail-workspace.tsx).
- [PostgreSQL fixtures](../../backend/internal/mail/placement_test.go), [HTTP authority fixtures](../../backend/internal/mail/handler_test.go) and [browser fixtures](../../frontend/e2e/mail-archive.spec.ts).
- Executed checks and remaining limits: [archive verification](../engineering/testing.md#shared-conversation-archive).

## Related notes

[Accepted shared organization](../decisions/inbox-mail-storage-and-state.md), [mail API](mail-api.md), [data model](../architecture/mail-data-model.md), [navigation](mail-navigation.md), [shared reading](shared-mail-reading.md), [favorites](mail-favorites.md) and [live updates](mail-live-updates.md).

[Row actions](mail-row-actions.md) additionally expose the same authorized placement from the trailing hover/keyboard group without opening a conversation.
