---
title: Mail API Contract
type: subject
status: implemented
tags: [features, api, email]
---

# Mail API Contract

## Implemented local operations

[api/mail.yaml](../../api/mail.yaml), [attachment previews](../../api/attachment-previews.yaml) and [api/mail-search.yaml](../../api/mail-search.yaml), referenced by [root OpenAPI 0.21.0](../../api/openapi.yaml), describe the running local mail API. Go owns live session/MFA and inbox authorization; browser requests use local data and may queue bounded background recovery of missing attachment previews.

| Operation | Behavior |
| --- | --- |
| `GET /api/v1/inboxes/{id}/mail-status` | Authorized folder conversation/message counts, shared favorite-message count, local message counts, local history coverage, shared-read capability and independent connection/history/receiving/sending states. |
| `POST /api/v1/inboxes/{id}/mail-refresh` | [Request a recent Inbox check](../architecture/http-api.md#manual-inbox-check) with CSRF and current read access. Track the returned revision through `mail-status.hostinger.inbox_check`. |
| `GET /api/v1/inboxes/{id}/threads` | Inbox/folder-scoped paged conversation summaries. |
| `GET /api/v1/inboxes/{id}/messages/{message_id}/sender-avatar` | Authorized cached decorative PNG; `202` queues/retries background lookup and `204` retains initials. No external URL input. |
| `POST /api/v1/inboxes/{id}/messages/{message_id}/attachments/{attachment_id}/download-requests` | CSRF-protected authorized preparation of a local original through coalesced background retrieval. |
| `GET /api/v1/inboxes/{id}/messages/{message_id}/attachments/{attachment_id}/download-status` | Authorized local readiness/retry reason without scheduling work. |
| `GET /api/v1/inboxes/{id}/messages/{message_id}/attachments/{attachment_id}/download` | Authorized integrity-checked native download of a stored original; supports byte ranges and never calls the provider synchronously. |
| `GET /api/v1/inboxes/{id}/messages/{message_id}/attachments/{attachment_id}/preview` | Authorized passive PNG; optional `size=thumbnail`, `202` coalesces bounded background Hostinger recovery and `204` denotes unavailable content. |
| `GET /api/v1/inboxes/{id}/threads/{thread_id}/messages` | Chronological bounded message pages, optional matched-message anchor or shared unread/latest start selector, and snapshot/read-version tokens. |
| `GET /api/v1/inboxes/{id}/threads/{thread_id}/message-headers` | Body-free fixed ranges of 50 headers, frozen total/offset, opening focus ID, signed snapshot and shared read version. |
| `GET /api/v1/inboxes/{id}/threads/{thread_id}/messages/{message_id}` | One authorized local body inside the required signed snapshot; GET never marks it read. |
| `PATCH /api/v1/inboxes/{id}/placement` | Atomically archive/trash/restore 1–100 shared conversations; active-inbox administrators/read-and-send members only. |
| `PATCH /api/v1/inboxes/{id}/read-state` | Shared read/unread for selected conversations, or mark every page of a named folder read; atomic committed cutoff. |
| `PATCH /api/v1/inboxes/{id}/threads/{thread_id}/read-state` | Shared inbox reading, with expected version and exactly one target: displayed message IDs or a signed snapshot. |
| `PATCH /api/v1/inboxes/{id}/messages/{message_id}/favorite` | Explicitly set a message’s shared inbox favorite; active-inbox administrators/read-and-send members may write it. |
| `GET /api/v1/inboxes/{id}/drafts` | Owner-only current drafts, 50 bounded summaries and optional scoped UUID cursor. |
| `GET/PUT/DELETE /api/v1/inboxes/{id}/drafts/{draft_id}` | Private detail, versioned autosave with mutation UUID and confirmed discard. |
| `POST /api/v1/inboxes/{id}/drafts/{draft_id}/send` | Atomically link a saved revision to one immutable outgoing intent; reload/retry recovers its outcome. |
| `POST /api/v1/inboxes/{id}/outgoing` | Persist an authorized immutable Hostinger composition/reply intent under a request UUID; returns 202. |
| `GET /api/v1/inboxes/{id}/outgoing/{outgoing_id}` | Read only the current submitter's minimal intent outcome, with current inbox access. |
| `GET /api/v1/inboxes/{id}/mail-search` | Scoped local PostgreSQL search, structured filters, ranked results and matched-message IDs. |

All responses are uncached. Members require a current assignment and active inbox; administrators retain access to stored local data. Unknown/foreign/revoked resources fail closed. Reading an inactive inbox as an administrator does not grant operational provider readiness. Members with read-only access may update the shared inbox marker; it changes the inbox marker for every reader, without changing provider flags.

Message responses optionally expose `sender_avatar_url` for eligible sender domains. It is a same-origin reference bound to that inbox/message, not an external URL or verified identity. The [avatar route](sender-avatars.md) rechecks access before cache hits, queues bounded background work on misses and returns passive PNG bytes; pending/absent images do not change the reader snapshot or read state.

Attachment metadata optionally exposes `preview_url` for eligible PNG/JPEG/GIF parts. [The preview route](attachment-previews.md) checks current inbox/message/attachment access before cache hits or queue writes. It returns only bounded PNG derivatives, never original file bytes/provider URLs. Missing previews may queue a background original retrieval using a stored Hostinger occurrence; GET does not perform that retrieval synchronously. Preview recovery does not modify message bodies/snapshots or shared inbox reading. [Original downloads](../platform/attachment-storage.md) expose a separate optional scoped `download_url` and readiness/preparation contract defined in [attachment-downloads.yaml](../../api/attachment-downloads.yaml). SVG/HTML/PDF viewers and CID body-image resolution remain unavailable.

Favorites use shared inbox state, with idempotent explicit booleans and last-committed-write semantics. Message/search-hit responses expose `is_favorite`; thread summaries expose latest/favorite message IDs. `MailView` adds Favorites for browsing/search without changing physical placement or existing status counts. See [favorite semantics and verification](mail-favorites.md).

## Pagination, content and conflicts

The compact reader opens `message-headers` without a snapshot. Its optional `anchor_message_id` selects an authorized search/favorite match; otherwise the service selects the first shared unread inbound message or latest message. The returned range starts at a multiple of 50 containing that message. Further requests send the same `snapshot_token` plus an arbitrary nonnegative `offset` multiple of 50. Snapshot and anchor are mutually exclusive; nonzero offsets require a snapshot. The response includes exactly the available range (up to 50), the frozen message total and current shared read version. Only the opening response supplies `focus_id`. Headers exclude HTML/full text, recipient lists and attachment records; preview selects at most 240 text characters. Sender addresses use the existing presentation decoder. No schema migration or provider call is required.

Individual-body requests require the same actor/inbox/thread snapshot and a message within its ingestion watermark. Every metadata/body request rechecks current authorization in an authorized repeatable-read transaction. Invalid/expired snapshots return `mail_invalid_snapshot` (400); missing/foreign/out-of-snapshot messages return 404. The existing 12 MiB JSON bound and content-unavailable fallback also apply to single bodies. The frontend owns automatic range mounting, lazy requests, cancellation and local retry. [Compact chronology verification](../engineering/testing.md#compact-conversation-chronology) records checks and limits.

The retained legacy body-page API behaves as follows. The initial message request accepts `start=unread_or_latest`, selecting the inbox's earliest unread inbound message or the newest message within the authorized ingestion snapshot. It is mutually exclusive with `anchor_message_id` and `cursor`; unknown values are rejected. Without a selector, the original oldest-first contract remains. Earlier/later cursors retain the same snapshot, and selection GETs never mark skipped messages read.

Thread and search pages return `total_threads`: an exact count of matching conversation rows before the cursor/page limit, inside the same authorized repeatable-read transaction. Folder browsing uses the same view predicate as retrieval, including Favorites and Sent exclusions. Search counts distinct conversations only after all message-level matching and filters, so multiple matching messages count once. Empty views return zero. The additive property is optional in OpenAPI for older clients/fixtures; the current Go service always returns it. It counts local/indexed data, not unavailable remote history. Search retains its existing request/statement time limits; exact counting adds query work even when optimized first-page retrieval applies.

Signed cursors bind caller/resource, page limit and revisions. Message snapshots freeze the committed ingest-sequence boundary, so late historical inserts cannot enter an already opened snapshot. Read versions are decimal strings, and stale mutations return a safe conflict rather than overwriting current state. Listing/status GETs never mark a message read. Bodies are bounded and remain private; attachment metadata uses local IDs. The [reader](mail-reader.md) owns safe display and display-driven read behavior; [search](email-search.md) owns matching/indexing semantics.

`history_state` describes stored coverage (`none/partial/complete`). The four stage objects each carry their own `state`, `error_code` and `updated_at`. Completed history must coexist correctly with failed/unimplemented receiving or sending. Unbound local inboxes have `unbound` stages. Credential/inbox unavailability pauses implemented work without hiding retained local content. There is no overall ready flag. Hostinger adds receiving mode/interval/freshness, observed history work, sent-copy count and current `can_send`; automatic background reconciliation does not require a manual resync action.

The additive `total_messages`, `received_messages` and `sent_messages` fields count canonical locally stored messages once across all folders, including spam/trash. `unread_messages` counts only inbound messages without a shared read row in conversations currently placed in Inbox; Archive, Spam, Trash and outbound messages never contribute. Favorites do not change placement or this count. Received/sent split on message direction. Sent copies are not delivery confirmation. These aggregates run inside the existing authorized repeatable-read status transaction. They are optional in the contract for compatibility with older fixtures/servers; the current Go service always returns them. Folder `total_threads`/`unread_threads` and Inbox `unread_threads` retain their conversation semantics; Sent overlaps other views, so consumers must not sum folder totals. Partial history can increase local counts as ingestion continues. [Inbox-only count verification](../engineering/testing.md#inbox-only-unread-account-badges) covers the narrowed badge scope.

Folder entries additionally return optional `total_messages`: canonical messages in that conversation placement, except Sent counts only outbound messages in conversations outside Spam/Trash. The optional status-level `favorite_messages` counts individually starred canonical messages across every placement, including Spam/Trash. Both fields are always returned by the current Go service, with zero for empty views, and use the existing authorized repeatable-read transaction. They do not change `total_threads`, `unread_threads` or shared unread-message semantics. Favorites does not become a physical folder. No migration or provider operation is required. [Sidebar totals](mail-navigation.md#folder-message-totals) use these fields rather than loaded page lengths.

## Removed and future routes

The old history-import/review/original-download, administrator mail-sync, Resend mail-webhook and public Resend callback routes were removed. The unimplemented shared-folder PATCH contract was removed as well. They return ordinary not-found responses and have no compatibility facade or background worker. Hostinger now implements the first integration. `GET /api/v1/admin/connections/{cid}/hostinger` exposes safe discovery conflicts/mailbox stages; its bearer-authenticated callback only durably wakes reconciliation. See [Hostinger](../platform/hostinger-integration.md) and [connection foundation](../architecture/provider-connections.md).

## Formatted draft bodies

[OpenAPI 0.16.0](../../api/openapi.yaml) adds an optional version-1 `body_document` to [private drafts](mail-drafts.md). Null/omitted documents retain legacy plain text; formatted saves must supply the matching plain projection. The backend rejects unsupported structure, attributes, links, versions, bounds and mismatched text. A saved rich draft cannot be downgraded by an update omitting its document. [Formatting](composer-formatting.md) owns the complete schema/limit/rendering contract; every draft operation retains owner/inbox/send authorization, CAS and immutable submission. Raw client HTML is never accepted.

## Implementation and verification

[OpenAPI 0.18.0 capture](../../api/mail-capture.yaml) adds read-only `GET /api/v1/inboxes/{id}/mail-capture`, with current inbox authority, physical-folder filtering, an independent count/revision and signed 15-minute pagination. It returns observed emails without verified content, including explicit pending/unavailable reasons. [The capture note](../platform/mail-capture.md) records implementation and test evidence; observations do not accept canonical reading/organization mutations.

[Local authorization/status](../../backend/internal/mail/service.go), [queries and shared state](../../backend/internal/mail/queries.go), [handlers](../../backend/internal/mail/handler.go), [neutral ingestion](../../backend/internal/mail/incoming.go) and [generated client](../../frontend/src/lib/api/schema.d.ts) implement this boundary. [Foundation verification](../engineering/testing.md#connection-foundation-verification) records PostgreSQL/Redis, browser, contract/static and reset checks. [Hostinger verification](../engineering/testing.md#hostinger-integration-verification) covers new intents, dispatch authority and uncertainty. Live provider mail and recipient delivery remain unverified; acceptance is not delivery confirmation.

## Live change hints

The [authorized SSE endpoint](mail-live-updates.md) at `/api/v1/inboxes/{id}/mail-events` sends content-free dirty/unavailable hints with live session, TOTP and read-authority checks. It does not deliver message bodies, mutate reading or replace local query/snapshot contracts. Periodic local refresh recovers missed hints.

During chronology implementation, the note still named OpenAPI 0.8.0 although the root contract was 0.9.0. Source inspection confirmed that documentation discrepancy; the new metadata/body contract advances the root version to 0.10.0.

The [shared-reading contract](shared-mail-reading.md#api-and-code) documents versioned automatic writes, explicit bulk targets, `can_change_read_state` and its deprecated `can_change_own_read_state` alias. Migration 19 replaces personal reads; all unread queries now consult inbox-wide state.

[Shared archive](mail-archive.md) documents the idempotent explicit placement contract, conversation audit, inbound reopening and preserved read/favorite state.

[Shared Trash](mail-trash.md) extends placement with reversible deletion from Inbox/Archive/Spam and restoration from Trash to Inbox, preserving stored content, read state and favorites.


## Draft contract

The draft contract introduced in OpenAPI 0.14.0 adds [private drafts](mail-drafts.md), generated client types and `can_manage_drafts`. Draft access requires an active inbox, send authority and authenticated ownership even for administrators. Saving accepts incomplete raw addresses independently of provider state; send applies existing strict validation and source readiness. Draft UUID cursors are owner/inbox scoped and reflect mutable update ordering, separate from signed mail-reader snapshots. See [the contract](../../api/mail-drafts.yaml) for revision/mutation inputs and body bounds.

## Private compose attachments

[OpenAPI 0.17.0](../../api/openapi.yaml) adds owner/send-authorized multipart upload and native download beneath each saved draft, plus ordered `attachment_ids` and output filename/size metadata. The [attachment feature](composer-attachments.md) owns caps, immutable upload replay, membership CAS, sender copies and cleanup/dispatch. Legacy clients may omit empty membership; omission cannot erase an existing nonempty list. Every operation rechecks Go authority; object keys, hashes and server-only outgoing references are not client input.
