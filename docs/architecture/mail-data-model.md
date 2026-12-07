---
title: Local Mail Data Model
type: subject
status: implemented
tags: [architecture, database, email]
---

# Local Mail Data Model

## Implemented storage

[Migration 00008](../../backend/db/migrations/00008_mail.sql) retains local conversations, messages, attachment metadata, shared reads, committed sequence/revision state and folder audit. [Migration 00013](../../backend/db/migrations/00013_mail_search.sql) retains search projection/indexing. Imported development data was discarded; no legacy compatibility tables or bootstrap imports remain.

| Table | Invariant |
| --- | --- |
| `mail_sources` | Exactly one connection/provider pair and one unique local inbox. Composite FK to `provider_connections(id,provider)`; unique `(connection_id,remote_inbox_id)`; unique `(id,inbox_id)`. No domain foreign key or Resend prerequisite. |
| `mail_sources` status columns | Separate history progress, receiving and sending state/error/timestamp. `history_state` retains local coverage (`none/partial/complete`). Defaults are `not_implemented`; no scheduler runs just because a row exists. Generation changes pause implemented lanes and fence stale work. |
| `mail_inbox_state` | One row per inbox, initialized transactionally; locked message sequence and list revision protect committed snapshots. Migration 20 adds a shared read revision for unread-search cursors without invalidating normal list pagination. |
| `mail_threads` | Source/inbox-scoped remote identity; composite source/inbox FK; folder/version/cutoff, safe summary and counts. Unique source/thread identity. |
| `mail_messages` | Unique source/message identity; immutable inbox/thread/source placement and ingest sequence; composite FK prevents cross-inbox references; text/HTML bound to 8 MiB. Metadata and available content survive failed replacement fetches. |
| `mail_attachments` | Private, locally identified metadata with a composite message/inbox/thread FK. Migration 17 adds bounded passive PNG derivatives and checked state; [migration 18](../../backend/db/migrations/00018_attachment_originals.sql) adds private original-object references, actual size/hash and file error state; bytes reside in the private filesystem. |
| `mail_attachment_preview_jobs` (migrations 17–18) | One coalesced preview/original backfill per message, bounded attempts/lease and interactive/error/cooldown state; cascades on message deletion. |
| `mail_file_deletions` (migration 18) | Durable opaque keys queued by attachment deletion/reference replacement, with a 24-hour grace and reference checks before filesystem cleanup. |
| `mail_shared_reads`, `mail_shared_read_versions` (migration 19) | Inbox-wide message flags and conversation versions; no user key. Optimistic versions are decimal strings in API responses. Legacy personal tables remain rollback-only. |
| `mail_messages.is_favorite` (migration 15) | Shared inbox state, independent of user and provider flags. Indexed favorite lookups; explicit writes require current shared-organization authority and increment the inbox list revision. |
| `mail_drafts` (migration 21) | Individual owner/inbox, versioned raw recipient/subject/plain body, mutation UUID, active/submitted/discarded state and unique outgoing link. Discard erases private fields but retains identity against late saves. [Drafts](../features/mail-drafts.md) documents limits and retention. |
| `mail_folder_events` | Local audit of user Archive/Inbox/Trash changes and automatic reopening by new inbound messages; [archive](../features/mail-archive.md) uses the existing folder/version/cutoff storage. |

The old `provider_inbox_bindings`, `email_domains`, `provider_operations`, `mail_sync_runs`, `mail_jobs`, callback tables and all one-time import/batch/original tables were removed. `resend_sender_domains` belongs only to the preserved authentication notice sender in [migration 00011](../../backend/db/migrations/00011_notification_sender.sql).

[Private drafts](../features/mail-drafts.md) use authorized row locking and expected revisions. Sending one saved revision links the existing immutable `mail_outgoing` intent inside the same transaction. Drafts need no provider connection until submission. [Migration 23](../../backend/db/migrations/00023_draft_rich_body.sql) adds nullable versioned `body_document` JSONB with a database size bound; [formatting](../features/composer-formatting.md) defines stricter validation, plain-text consistency and server HTML generation. Existing plain drafts remain readable; discard erases both forms.

## Transactions and identity

MIME address metadata stores readable UTF-8 display names with RFC quoted pairs, rather than re-encoded RFC 2047 names or Go string-literal escapes. [Address presentation](../../backend/internal/mail/addresses.go) also decodes older encoded names in authorized thread/message/search responses without rewriting metadata or altering identities, shared reads or message snapshots. [Migration 16](../../backend/db/migrations/00016_mail_address_search.sql) increments search revisions only for encoded address metadata, allowing existing triggers to replay those derived projections and invalidate obsolete search cursors. See [reader behavior](../features/mail-reader.md).

[LinkMailbox](../../backend/internal/providers/mailboxes.go) takes authoritative discovery results and reuses a normalized local address without changing user grants. Bound addresses cannot change through the ordinary inbox API. Conflicting connection ownership fails instead of merging accounts implicitly.

[Ingest](../../backend/internal/mail/incoming.go) rechecks both generations and source availability, then stores neutral adapter input with a short source/inbox transaction. Concurrent history and event ingestion deduplicate. Local folder placement is seeded once, shared inbox read state is never populated from provider flags, and new inbound replies can reopen Archive after its cutoff. Old replay does not reopen it.

Queries use a repeatable-read authorized snapshot. Signed cursors bind resource/user/limit/revision and expire; committed ingest-sequence boundaries prevent late historical inserts entering existing message snapshots. Shared-read mutations lock current authority, inbox state and shared conversation versions; every authorized reader changes the same inbox marker, while stale expected versions conflict. See [mail API](../features/mail-api.md), [search architecture](email-search.md) and [reader](../features/mail-reader.md).

[Shared inbox favorites](../features/mail-favorites.md) add local per-message stars through [migration 15](../../backend/db/migrations/00015_mail_favorites.sql). Ingestion preserves them, and changed values invalidate list/search continuations and publish transactional mail change hints without reindexing content.

## Verification and future work

[Durable capture](../platform/mail-capture.md) adds migration 29: `mail_capture_items` stores a generation-fenced provider observation separately from canonical identity; an atomic message link removes it from the unresolved view. `capture_revision` signs its own pagination without changing canonical reader snapshots or counts. Source 404 and conversion failures retain visible safe reasons.

[Original capture](../platform/mail-original-capture.md) adds migration 30: `mail_raw_sources` retains source/folder/UID/digest identity, a private verified object reference, independent conversion/retry/parser state and optional canonical message linkage. A capture item's raw link fences late conversion against newer observed content. Raw references participate in cleanup and coordinated database/file backup; they are not public file identifiers.

[Foundation verification](../engineering/testing.md#connection-foundation-verification) covers migrations down/up/up in disposable schemas, identity constraints, concurrent ingestion/read state, snapshots, search and HTTP inbox/session/MFA/CSRF controls. No retained fixture depends on a Resend domain or native Inbox. Separate durable provider history/event/outgoing queues and provider-specific checkpoints are future work, described in [the connection foundation](provider-connections.md).

Hostinger adds occurrence/checkpoint/intent storage through [migration 14](../../backend/db/migrations/00014_hostinger.sql), without changing these local message/read invariants. [Its identity rules](../platform/hostinger-integration.md#durable-work-identity-and-progress) explain folder/UID/raw digests, unambiguous moves, inaccessible-source generation fences and retained local content.

[Shared Trash](../features/mail-trash.md) reuses existing folder/cutoff/audit storage for reversible local deletion and restoration. New arrivals preserve Trash; no message, attachment or file reference is removed by placement.

## Private outgoing file references

[Migration 24](../../backend/db/migrations/00024_compose_attachments.sql) adds owner-scoped `mail_compose_files` metadata and bounded, ordered `attachment_ids` UUID arrays on drafts/outgoing intents. [Composer attachments](../features/composer-attachments.md) defines explicit membership saves, canonical retry/CAS, server-only immutable intent references, byte/count quotas and cleanup serialization. Binary data stays in the private file adapter; outgoing JSON does not embed file bytes. Copies retain the same immutable owner-scoped references.
