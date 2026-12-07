---
title: Email Data Model
type: subject
status: implemented
tags: [architecture, database]
---

# Email Data Model

## Durable foundation

| Entity | Implemented responsibility |
| --- | --- |
| `users`, `sessions`, `installation_state` | Individual identity, account-owned regional format, revocable sessions, closed first-administrator setup and team TOTP policy. |
| `user_invitations`, `password_reset_tokens`, TOTP/recovery tables | Expiring single-use account/factor lifecycle; encrypted TOTP seeds remain independently keyed. |
| `login_attempts`, `login_notifications` | Login audit and audit-linked notice outbox with sender version/generation, non-idempotent dispatch marker and bounded retry/expiry. |
| `inboxes`, `inbox_addresses` | Local mailbox and one normalized unique address; a provider-bound address is guarded against ordinary edits. |
| `inbox_memberships`, `inbox_access_events` | Unique member grants, read/send distinction and transactional access audit; administrators have implicit access. |
| `provider_connections`, `provider_audit_events` | Provider identity, encrypted credential/fingerprint, generation/lifecycle and safe actor/action metadata. |
| `mail_sources` | One local inbox mapped to a remote identity within its own connection; independent history/receiving/sending state. No provider-domain dependency. |
| Local conversations/content/reads/search | Source/inbox-scoped messages, personal state, committed snapshots, attachment metadata and durable local search indexing. See [mail data model](mail-data-model.md). |
| `resend_sender_domains`, `notification_sender_settings` | Resend notice-domain catalog and versioned installation sender selection, including an existing Hostinger source. |

The obsolete domain/provisioning operations, native synchronization/webhook tables and one-time import/batch/original tables have been removed. Hostinger now adds workspace intents and durable provider queues through migration 14 below. [Migration 18](../../backend/db/migrations/00018_attachment_originals.sql) adds private original-object references, actual size/hash, file errors and durable deletion keys; [original bytes/downloads](../platform/attachment-storage.md) use a separate persistent private volume.

## Relationships and authority

An address has one local inbox. Automatic adapter discovery must reuse that address without duplicating its box or altering grants. A bound address already owned by another connection produces a conflict instead of an implicit transfer. Source/provider identity is protected by a composite connection foreign key, while remote IDs are connection scoped. Message-ID or recipient addresses cannot grant access or merge independent sources.

Threads/messages/attachments have composite inbox/source foreign keys. Queries, counts, search and shared reads recheck the same Go authority. Provider flags never set shared inbox reading. Disconnect/key changes preserve content and increment generations to reject stale work; no automatic history purge exists. [Individual draft ownership](../decisions/draft-ownership.md) is now implemented through [migration 21](../../backend/db/migrations/00021_mail_drafts.sql); configurable retention, shared drafting, remote organization and production backup policy remain separate work.

## Actual migrations and locations

[00002](../../backend/db/migrations/00002_authentication.sql) and [00004](../../backend/db/migrations/00004_totp.sql) implement accounts/factors; [00003](../../backend/db/migrations/00003_inboxes.sql) implements inbox access; [00005](../../backend/db/migrations/00005_connections.sql) implements common connections; [00008](../../backend/db/migrations/00008_mail.sql) implements neutral local mail; [00010](../../backend/db/migrations/00010_login_notifications.sql)/[00011](../../backend/db/migrations/00011_notification_sender.sql) implement notices/catalog; [00013](../../backend/db/migrations/00013_mail_search.sql) implements search. [00001](../../backend/db/migrations/00001_runtime_heartbeats.sql) owns runtime heartbeat only.

Versions 5/8/11 were rewritten for the explicitly disposable development baseline; removed numbers are intentionally absent. An old database must be rebuilt with `make dev-reset`. [Connection foundation](provider-connections.md), [local development](../engineering/local-development.md) and [testing](../engineering/testing.md#connection-foundation-verification) record the reset, constraints and verification. No production upgrade compatibility is offered by this reset.

## Hostinger incremental schema

[Migration 00014](../../backend/db/migrations/00014_hostinger.sql) adds `hostinger_connections` (administrator enablement/discovery/conflicts), `hostinger_mailboxes` (owned subscription/encrypted secret/mode/progress), `hostinger_jobs` (independent durable claims and JSON checkpoints), `hostinger_occurrences` (folder/UID/raw-digest identity), `hostinger_message_errors` (content failures without blocking other items), and `mail_outgoing` (immutable actor/request identity, generations, outcome/dispatch lease). No existing migration or data is reset. [The integration note](../platform/hostinger-integration.md) records identity limits, transaction boundaries and verification.

## Account regional format

[Migration 22](../../backend/db/migrations/00022_regional_format.sql) adds `users.regional_format` with a non-null `en-US` default and a check allowing only `en-US` or `pt-BR`. It does not change message timestamps or the browser-owned interface language. The authenticated preferences resource scopes reads/writes to the session owner. See [message-list dates](../features/mail-list-dates.md).

## Personal inbox navigation

[Migration 25](../../backend/db/migrations/00025_inbox_navigation_preferences.sql) adds `inbox_navigation_preferences(user_id, inbox_id, position, color)`. The user/inbox pair is the primary key; both foreign keys cascade on deletion. Positions are nonnegative and color IDs are constrained. An owner/position/inbox index supports ordering. Missing rows mean neutral color and UUID order after saved boxes. [Personal inbox bar](../features/inbox-navigation-preferences.md) owns transactions, authority, pagination and regrant semantics.

## Inbox connection ownership

[Migration 26](../../backend/db/migrations/00026_inbox_connections.sql) adds `inboxes.connection_id`, a foreign key to `provider_connections`, and backfills every existing mail-source owner. New inbox creation requires an available Hostinger or Resend connection; nullable values preserve only legacy unbound inboxes. A unique `(id,connection_id)` pair supports the composite source foreign key. Before inserting/updating a source, a trigger adopts a legacy null owner; the foreign key rejects a mismatched owner. This reservation creates no remote mailbox/source and changes no stored mail or assignments. See [inbox creation](../features/inbox-access.md#connection-owned-creation).

## Hostinger history recovery

[Migration 27](../../backend/db/migrations/00027_hostinger_history_progress.sql) adds occurrence parser versions, mailbox progress/previous-error diagnostics and generation/parser-scoped active exception/retry metadata. It adds durable content jobs and the shared `hostinger_source_progress` projection used only behind existing administrator/inbox authorization. [History recovery](../platform/hostinger-history.md) owns state semantics, stable partial manifests, failure retirement, retry bounds and verified-content cache rules.


## Provider-independent notice sender

[Migration 28](../../backend/db/migrations/00028_notification_mailbox_sender.sql) preserves existing Resend settings and adds `source_id`, `mailbox_generation` and `mailbox_address` to `notification_sender_settings`. The composite source/connection foreign key guards ownership; enabled settings require exactly a domain/local-part identity or a mailbox identity. `login_notifications.dispatch_started` durably prevents replay through providers without established idempotency. Downgrade disables source-based settings and cancels their unsent notices before removing these fields. [Sign-in notices](../platform/sign-in-notifications.md) own runtime checks and delivery semantics.
