---
title: Shared Inbox Reading
type: subject
status: implemented
tags: [features, email, collaboration]
---

# Shared Inbox Reading

## Accepted behavior

On 2026-12-04 the owner selected one read/unread state per message in each inbox, shared by everyone with access. This replaces the earlier personal-reading choice in [mail storage/state](../decisions/inbox-mail-storage-and-state.md). The [comparative analysis](../product/shared-inbox-reading-analysis.md) is retained as rejected alternatives; responsibility and work-status features were not selected.

Every authorized reader, including a read-only member, can mark mail read or unread. This is an explicit exception to shared-organization permissions: it does not grant sending, favorites or folder-changing authority. Administrators retain reading/read-marker access to inactive inboxes; members still require an active inbox and current assignment. Go rechecks authority for every query and write.

Displaying an available inbound body still triggers the separate authenticated read mutation, now for the inbox. GET requests alone, collapsed/unfetched/off-screen bodies and outgoing mail do not trigger it. Outgoing messages always appear read. A conversation is unread when any inbound message in it is unread. Reading indicators, first-unread anchors, search filters and account/status unread counts use that same shared state. The account badge and status `unread_messages` count only unread inbound messages in conversations currently placed in Inbox. Other placements retain shared unread state and their folder-level unread conversation counts, but do not contribute to the account badge.

## Controls and scope

- At desktop widths, [message-list row actions](mail-row-actions.md) expose a right-side read/unread toggle on hover or keyboard focus, following the owner's later Gmail-like selection. It changes only that conversation without selecting it or opening a body. The selected-row toolbar remains available.
- The reader toolbar offers both Mark as read and Mark as unread. These target all current inbound messages in that conversation, not only loaded/expanded bodies.
- Selected desktop rows expose separate read and unread toolbar actions. The Classic mobile contextual header shows Mark as read if any selected row is unread, otherwise Mark as unread; the existing bulk operation and permissions are reused. Successful mobile reading keeps selection and focuses the visible action. Page selection remains page-scoped and does not itself mutate reading. In search, explicit actions target the selected conversations, including their nonmatching messages.
- Beside Refresh on desktop, or in the overflow menu on mobile, Mark all in the named folder as read affects every conversation in that folder/view, including other pages. It is hidden during search to avoid implying all matching search results are targeted, and whenever any visible conversation is selected. Clicking opens a centered native confirmation dialog naming the folder and explaining that every page and everyone with inbox access are affected. Only confirmation submits the write; Cancel or Escape closes without changing reading. Focus starts on Cancel, stays inside the dialog and returns to the initiating desktop button or mobile overflow trigger when closed. Favorites and Sent use their existing conversation-view semantics, not physical folder names.
- Every label identifies the shared scope. Saving and failure/retry feedback appears in the visible list or Rows reader. Successful changes update the read/unread indicators without a success message. Controls block duplicate pending submissions, preserve flags until server confirmation and clear private mail on denied access.

Marking unread pauses automatic reading of the affected currently open conversation until it is explicitly opened again or left and reopened. A successful manual action refreshes its metadata snapshot without remounting the main reader/focusing its heading. New arrivals after the operation's committed ingestion cutoff remain unread; old imports/replays never overwrite flags. Mark-all does not archive, star, delete or change provider flags.

## Storage and concurrency

[Migration 19](../../backend/db/migrations/00019_shared_mail_reading.sql) creates `mail_shared_reads`, keyed by message, and `mail_shared_read_versions`, keyed by inbox/conversation. It preserves the union of existing personal reads: if anyone had read a message, it starts shared-read. Content, message identity, memberships and provider history are retained. Old personal tables remain rollback-only, with no current read/write query depending on them. Rolling back restores that old personal baseline; later shared changes cannot be attributed to individual users and are not copied to every user.

[Shared reading service](../../backend/internal/mail/shared_read.go) locks current authority and the inbox state in ingestion's lock order. Automatic/display writes require the shared expected conversation version, so an obsolete window cannot overwrite a later manual unread action. Explicit bulk writes represent the latest manual intent and advance affected shared versions even when a flag already matches. Selected targets must all exist in the current inbox; invalid selections roll back as a unit. Selection is bounded to 50 conversations. Folder operations use set-based writes across all current targets and return no unbounded summary payload.

Every successful nonempty target operation increments the inbox read revision and publishes a transactional content-free change hint. Authorized live clients requery current rows/counts through [SSE and polling recovery](mail-live-updates.md). Thread summaries include `read_version`; old reader updates cannot mask a newer shared version in refreshed lists. Unread-filter search continuations become stale after shared read changes and offer explicit reload; ordinary conversation pagination and searches without the unread filter remain valid; open bodies retain their existing safe content snapshot. A stale automatic read reloads the conversation and pauses further automatic reading for that opening.

[Migration 20](../../backend/db/migrations/00020_shared_read_revision.sql) adds `mail_inbox_state.read_revision`, separating shared reading from list order and ingestion revisions. This preserves next/previous browsing while another person reads mail. Search binds this shared revision only when its unread filter is active.

## API and code

- [The protected handler](../../backend/internal/mail/handler.go) retains `PATCH /api/v1/inboxes/{id}/threads/{thread_id}/read-state` for snapshot/message-ID targets and a shared expected version.
- New `PATCH /api/v1/inboxes/{id}/read-state` accepts exactly `is_read` plus either 1–50 distinct `thread_ids`, or a `folder` target with `is_read: true`. Null/mixed/unknown fields are rejected. Responses contain inbox ID, changed-message count and selected-thread summaries; folder targets return an empty array.
- `can_change_read_state` is the current capability. `can_change_own_read_state` remains a deprecated compatibility alias with the same value; its old name does not indicate personal state.
- [Mail API/OpenAPI](mail-api.md), [queries](../../backend/internal/mail/queries.go), [status/summary service](../../backend/internal/mail/service.go), [compact metadata](../../backend/internal/mail/compact.go) and [search](../../backend/internal/mail/search.go) use shared reads. Provider flags are not consulted.
- [MailWorkspace](../../frontend/src/features/mail/mail-workspace.tsx), [MessageReader](../../frontend/src/features/mail/message-reader.tsx), [display queue](../../frontend/src/features/mail/use-displayed-read.ts) and [typed client](../../frontend/src/features/mail/api.ts) implement guarded writes, shared labels and unread-intent precedence. English and Brazilian Portuguese catalogs cover every action and feedback state.

## Development upgrade

Apply migrations 19–20 and rebuild API/worker. Avoid serving the old API during conversion: stop API/worker, run `make migrate`, then `make restart-backend`. No reset or provider call is needed. The old API writes personal state, which would not be mirrored after the conversion; ordinary application usage must resume on the new binary. [Local development](../engineering/local-development.md) owns the commands.

## Verification

See [shared-reading verification](../engineering/testing.md#shared-inbox-reading) for executed checks and limits. Relevant source tests are [selection/folder/migration](../../backend/internal/mail/shared_read_test.go), [concurrency](../../backend/internal/mail/concurrency_test.go), [HTTP protection](../../backend/internal/mail/handler_test.go) and [desktop/mobile shared controls](../../frontend/e2e/mail-shared-reading.spec.ts).

On 2026-12-04, the owner requested removing the read-state success message. The list and Rows reader now retain only pending and failure/retry feedback; both catalogs remove the unused success key. Scoped ESLint, route generation/TypeScript, translation parity (680 messages per locale), whitespace checks and the mechanical UI detector passed. Six desktop/mobile shared-reading cases passed initially; the two remaining cases still expected the removed message and passed after checking the updated read indicator instead. Desktop/light and 320px Portuguese/dark captures were inspected. Relative file links in this note and the updated design note resolve. No production build, backend checks, live provider validation or other browser engines were run for this copy removal.

On 2026-12-05, the folder-wide action gained confirmation and selection-based hiding. All eight desktop/mobile shared-reading browser cases passed with synthetic API responses, including no writes before confirmation or after Cancel/Escape, focus containment/restoration, other-page scope and hiding/restoring on selection. English/light desktop and 320px Portuguese/dark modal captures were inspected. Focused ESLint, Next.js route generation/TypeScript, translation parity/ICU (684 messages per locale), changed-file Prettier and the mechanical detector passed. See [confirmation verification](../engineering/testing.md#mark-all-read-confirmation) for evidence and limits.

## Related notes

- [Mail reader](mail-reader.md)
- [Mail navigation](mail-navigation.md)
- [Inbox access](inbox-access.md)
- [Local mail data model](../architecture/mail-data-model.md)

## Sources

The owner's explicit shared-reading and unread-control selection is the product authority. The earlier [reference analysis](../product/shared-inbox-reading-analysis.md) records alternative collaboration models; none of their additional workflow features are implied by this implementation.
