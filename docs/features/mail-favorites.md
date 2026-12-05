---
title: Shared Inbox Favorites
type: subject
status: implemented
tags: [features, email, inboxes]
---

# Shared Inbox Favorites

## Behavior

Favorites belong to the inbox, as requested by the owner. Every authorized reader sees the same message stars. Following the accepted shared-organization policy, administrators and members with read-and-send access may change favorites only in active inboxes; read-only members may consult them. Administrators retain read access to inactive inbox history; members require an active inbox and a current assignment. Shared inbox reading remains independent.

In desktop list/search rows, the star sits immediately after the selection checkbox and before the sender/message content in both layouts. Below 760px, the selected [Classic mobile list](mail-navigation.md#classic-mobile-list) places it on the right beneath the timestamp in an independent 44px target and hides it during selection. The star beside a conversation adds its latest message when no messages are starred. When the conversation already has favorites, it removes the most recent favorite; other starred messages remain. Each message also has its own star in the reader, including collapsed messages, outbound messages and unavailable bodies. Search-result stars target the matching message rather than an unrelated latest reply. Marked stars and read-only/inactive favorite indicators use a vivid scoped gold fill in both themes, with the same gold for fill and outline; unmarked stars in list/search rows use a gray outline that strengthens when any part of their row is hovered or visibly keyboard-focused. Row stars keep a transparent hover surface so the row-wide relief stays continuous. Reader stars retain their existing muted outline and local hover feedback. Read-only/inactive views show a noninteractive favorite indicator. Mutation controls have localized action names, pressed state, keyboard support, pending feedback and a retryable failure message. A failed save retains the previous state; an access failure clears the private inbox region.

The **Favorites** navigation view shows conversations containing at least one starred message in the selected inbox, across Inbox, Archive, Spam and Trash. It does not move conversations or change shared placement. Opening a result anchors the reader at the most recent favorite; later star changes retain that opening anchor and body snapshot. Removing the final favorite removes the conversation from this view, while an already-open reader stays available. The empty state explains that favorites are shared with everyone who has inbox access. A dedicated `can_change_shared_state` capability controls editing independently of the provider’s `can_send` readiness.

Favorites search applies the text and other message filters to the same starred message. Searches submitted from the Favorites view default to this scope; an explicit folder filter can select another view. Normal search keeps its existing Inbox/Archive default. Folder status counts retain their existing five physical/Sent views; Favorites has no separate count badge.

## Storage, API and synchronization

[Migration 15](../../backend/db/migrations/00015_mail_favorites.sql) adds `mail_messages.is_favorite`, defaulting to false, and a partial index for inbox/conversation favorite lookup. Canonical local message identity already fixes inbox placement. There is no user ID in favorite storage or write requests. Provider ingestion preserves this column and new messages start unstarred; provider flags and personal read rows are unchanged.

`PATCH /api/v1/inboxes/{id}/messages/{message_id}/favorite` accepts exactly `{ "is_favorite": true }` or false, with a live authenticated session, MFA, fresh CSRF and active shared-organization authority. [The service](../../backend/internal/mail/favorites.go) locks current inbox authority and the inbox state, requires an active inbox plus administrator/read-and-send access, scopes the message lookup to that inbox, and commits the explicit desired value. Repeating a request is idempotent; concurrent conflicting requests follow the last committed write. The response contains the scoped message/inbox IDs, confirmed boolean, current conversation summary and list revision. A network interruption may follow a committed write; retrying the desired value is safe.

Changes increment the inbox list revision and emit the existing transactional, content-free mail change hint. List/search continuations from older revisions require reload. Visible unpaged lists refresh through existing SSE/polling; search pages, continuation pages and open reader bodies retain snapshots. Reloading or reopening retrieves other readers' latest favorite state. No provider call, email send, body fetch or reading mutation is caused by starring a list row.

[Thread summaries](../../backend/internal/mail/service.go) return `latest_message_id` and nullable `favorite_message_id`. Message and search-hit responses include `is_favorite`. These response fields are additive; older responses without favorite metadata remain readable. `MailView` includes Favorites independently of the physical `MailFolder`/`MailPlacement` schemas. [The client](../../frontend/src/features/mail/api.ts) validates mutation scope and revisions. [FavoriteButton](../../frontend/src/features/mail/favorite-button.tsx) shares confirmed changes between list and reader without browser persistence, and aborts obsolete requests with a final selection check after CSRF retrieval.

## Verification

[Backend fixtures](../../backend/internal/mail/favorites_test.go) cover shared visibility, member/admin authority, read-only and inactive-inbox mutation denial, independent reading, idempotency, multiple favorites, provider refresh/new arrivals, folder-independent lookup including Trash, cursor invalidation, matching-message search and revocation/inactive inboxes. [HTTP fixtures](../../backend/internal/mail/handler_test.go) cover session, MFA, CSRF, unknown fields and invalid/null booleans. [Browser fixtures](../../frontend/e2e/mail-favorites.spec.ts) cover independent sessions, inbox isolation, list/reader controls, failure/retry, revoked access, cancellation and Portuguese/dark narrow layouts. Executed checks and remaining limits are recorded in [testing](../engineering/testing.md#shared-inbox-favorites-verification).

## Related notes

- [Navigation](mail-navigation.md), [reader](mail-reader.md), [search](email-search.md) and [live updates](mail-live-updates.md)
- [Mail API](mail-api.md), [data model](../architecture/mail-data-model.md) and [inbox access](inbox-access.md) and the [accepted shared-organization policy](../decisions/inbox-mail-storage-and-state.md)
