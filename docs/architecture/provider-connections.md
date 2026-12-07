---
title: Connection and Mail Foundation
type: subject
status: implemented
tags: [architecture, providers, email]
---

# Connection and Mail Foundation

## Purpose and current boundary

Implement the common base for [the accepted independent-provider lifecycle](../decisions/provider-independent-connections.md). Resend and Hostinger have provider identities, independent connections and source ownership in the schema. [Hostinger](../platform/hostinger-integration.md) now implements token validation, automatic discovery, callbacks/polling, history and authorized composition/replies, verified with synthetic fixtures; live validation remains pending. Resend still serves only sign-in notices and their credential/domain validation.

## Reused and removed components

| Preserved | Removed or replaced |
| --- | --- |
| Authentication, first administrator, sessions, invitations, login audit, TOTP and restricted-session protection | Hostinger-to-Resend destination preparation and batch coordinator |
| Inbox configuration, read-only/read-and-send assignments and Go authorization | One-time IMAP and Hostinger history import, temporary import secrets and original-download/review routes |
| Connection-bound credential encryption, safe errors/fingerprints, master-key rotation and sign-in notices | Remote domain/Inbox CRUD, manual configuration import, forwarding/cutover/DNS UI and legacy operation retry routes |
| Local mail tables, transactional ingestion, shared inbox reading, safe reader and PostgreSQL search/indexing | Native Resend backfill, synchronization queue/scheduler, public webhook receiver and obsolete sync/webhook controls |
| Neutral bilingual interface, existing brand/tokens and health/heartbeat | Dead provider adapters, operation payloads, fixtures, styles, translation keys and obsolete contract fragments |

## Ownership and extension points

[providers/service.go](../../backend/internal/providers/service.go) owns saved credentials, provider identity, generation fencing and lifecycle. A small credential-validator interface is implemented by the retained Resend notification adapter; registering a validator must not imply mail readiness. [mailboxes.go](../../backend/internal/providers/mailboxes.go) is the internal `LinkMailbox` primitive for authoritative adapter discovery results. There is deliberately no public manual-link or fake-discovery endpoint.

`LinkMailbox` rechecks live administrator authority and the exact connection generation/status. Durable Hostinger discovery uses a private system-job path which verifies the administrator-enabled connection and records its enabling actor as provenance, without forging a live user session. It normalizes addresses through the inbox policy, serializes the same address, reuses an existing local box and preserves memberships/name/activity. Repeated discovery of the same `(connection_id, remote_inbox_id)` returns the same source/inbox. Another connection cannot take a bound address; it receives a conflict. Identical remote IDs in different connections are valid when their addresses differ. Aliases or overlapping accounts are not merged by assumption.

[mail/incoming.go](../../backend/internal/mail/incoming.go) defines canonical provider-neutral thread/message/attachment inputs and `Ingest`. It checks source and connection generations, connection availability and local inbox activity. Network requests belong outside its short transaction. Per-source/inbox locks protect idempotency and committed message sequences; overlapping history/events use the same source/message identity. Provider thread/folder/read flags do not overwrite local shared inbox reading. A committed list revision emits a content-free local notification for [authorized browser refresh](../features/mail-live-updates.md); durable tables and periodic refresh remain authoritative. [MIME parsing](../../backend/internal/mail/mime.go) remains bounded and independent of provider DTOs.

[The local mail model](mail-data-model.md) owns content/query invariants. `mail_sources` has no domain dependency: `(connection_id, provider)` references the exact connection; one source owns one local inbox; `(connection_id, remote_inbox_id)` is unique. Credential generation changes fence old work and pause implemented lanes while retaining content and history coverage.

## Independent state and API

[Connection routes](../../api/providers.yaml) live under `/api/v1/admin/connections`; `/api/v1/admin/providers` reports implemented credential/mail capabilities. Current Resend credentials are validated through read-only domain access and remain usable only for sign-in notices. Credential replacement/disconnect keeps current-password confirmation, active-dispatch exclusion and generation checks. No alternative key is selected on failure.

`GET /api/v1/inboxes/{id}/mail-status` returns separate `connection`, `history`, `receiving`, and `sending` objects with state, safe error code and timestamp. `history_state` (`none/partial/complete`) describes locally observed coverage separately. A disconnected or inactive box retains stored content; implemented lanes report paused and unimplemented lanes remain `not_implemented`. No overall ready flag is inferred. Hostinger adds observed scan progress, receiving mode, configured polling interval, completed-scan timestamp and observed sent-copy count; none is a provider latency or delivery guarantee.

`/settings/connections` offers Hostinger token-only setup with an automatic name, discovery conflicts and separate mailbox stages, alongside preserved Resend notice credentials. Mail adds authorized composition/replies; independent stage labels and diagnostics remain in settings rather than the Mail sidebar. Resync, DNS and migration controls remain absent. Protected routes reuse Go session/MFA/admin or inbox checks; mutations retain Origin/CSRF protection. The Hostinger callback has a separate purpose-bound bearer boundary. English and Brazilian Portuguese catalogs remain paired.

## Preserved notice sender

[Sign-in notices](../platform/sign-in-notifications.md) remain an installation feature. Their connection/domain catalog is `resend_sender_domains`, refreshed explicitly through `GET /api/v1/admin/connections/{cid}/sender-domains`. It never binds or provisions mailboxes. Migration 28 also permits an existing Hostinger sending mailbox, with source/connection ownership, mailbox generation and address snapshots. Enabling verifies that mailbox or the Resend domain through the exact saved key and requires current-password confirmation. The notice worker retains frozen sender version/generation, expiry and a short dispatch lease. Resend retries with idempotency; Hostinger commits a single-attempt marker and never replays an uncertain send. Mail integration work must not reuse that lease to serialize an entire history run.

## Reproducible development baseline

[The reset command](../../scripts/dev-reset.sh), exposed as `make dev-reset`, stops development writers, recreates only the fixed `roostmail` PostgreSQL database, clears the application's Redis namespace, applies migrations twice, then waits for the full stack. Encryption-key volumes remain intact. All development accounts, sessions, settings, provider connections and imported messages are erased. Create a new first administrator afterward.

The foundation retained migration numbers 1, 2, 3, 4, 5, 8, 10, 11 and 13. Hostinger adds incremental migration 14; it does not require another reset. Gaps identify removed workflows. Existing databases are incompatible with rewritten versions 5/8/11 and must be reset; do not run ordinary `make migrate` over the old schema. This is an explicitly authorized development baseline, not a production upgrade.

## Verification and remaining work

See [connection-foundation verification](../engineering/testing.md#connection-foundation-verification). Disposable PostgreSQL/Redis fixtures cover independent identity, concurrent discovery/message deduplication, preserved grants, source/provider foreign keys, address guarding, credential fencing/rotation, local reading/search and the preserved notice outbox. Browser checks cover honest pending states, secrets, routes, notice configuration, reader/search and locales/layout.

The [Hostinger implementation](../platform/hostinger-integration.md) reuses this foundation and has [local integration/browser verification](../engineering/testing.md#hostinger-integration-verification). Real token scopes, callbacks, actual message sending/receiving and production latency remain unverified. Resend full mail integration remains pending. [Official event support and latency limits](../platform/mail-synchronization.md) remain relevant.

## Local configuration ownership

[Connection-owned inbox creation](../features/inbox-access.md#connection-owned-creation) requires a connected Hostinger or Resend connection for every new administrator-created inbox. `inboxes.connection_id` reserves ownership before remote discovery; it is separate from the authoritative `mail_sources` identity. [Migration 26](../../backend/db/migrations/00026_inbox_connections.sql) backfills source owners and preserves legacy unbound inboxes. A composite foreign key prevents a source from claiming an inbox owned by another connection; a trigger adopts legacy unbound inboxes during source insertion. `LinkMailbox` reports a safe conflict before attempting a conflicting source insert. No public manual-source, remote-provisioning or unlink/rebind endpoint is introduced. Resend mail capability remains unimplemented.
