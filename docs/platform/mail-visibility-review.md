---
title: Mail Visibility and Loss Review
type: subject
status: active
tags: [platform, email, hostinger, reliability]
---

# Mail Visibility and Loss Review

## Purpose and conclusion

The 2026-12-07 investigation checks whether received mail can be absent from RoostMail. **Yes:** some provider occurrences never become local messages, and stored messages can be absent from search or the current view. This is a focused source/runtime investigation, not an assertion that every remote message was compared with local storage or that end-to-end delivery was validated.

No application behavior, provider configuration or real message was changed. The unrelated staged connection/notification work in the shared checkout was preserved.

## Confirmed visibility limits

| Situation | Current behavior and consequence | Evidence |
| --- | --- | --- |
| Raw source exceeds 25 MiB (26,214,400 bytes) | The HTTP client rejects it. The adapter records `message_too_large` and retry metadata but creates no `mail_messages` row or visible mail placeholder. Retrying cannot overcome the unchanged cap. | [HTTP response bounds](../../backend/internal/integrations/hostinger/client.go), [scan failures](../../backend/internal/providers/hostinger_scan.go), [content exceptions](../../backend/internal/providers/hostinger_content.go); three active local occurrences without canonical messages. |
| MIME/content cannot be converted | The entire message is excluded from canonical ingestion, with a safe exception and independent retries. Examples include invalid addresses/encoding, over 8 MiB of combined text/HTML, excessive parts/attachments or metadata bounds. There is no retained raw source or visible message placeholder in this failure path. | [MIME conversion](../../backend/internal/mail/mime.go), [metadata bounds](../../backend/internal/mail/ingest.go), [partial/recovery regression](../../backend/internal/providers/hostinger_progress_test.go). |
| More than ten messages become relevant in one folder between recent scans | Receiving reads only page one, sorted by descending UID. Older entries need full history/reconciliation; the 60-second polling interval does not bound their delay. Full reconciliation repeats 15 minutes after convergence and adds its own scan/backlog time. | [Scan page selection](../../backend/internal/providers/hostinger_scan.go), [client sort](../../backend/internal/integrations/hostinger/client.go), [worker intervals](../../backend/internal/providers/hostinger_worker.go); synthetic eleven-message reproduction. |
| Remote source disappears before download | An authoritative source 404 advances the cursor and clears prior content exceptions without creating a local message or durable disappearance record. Mail deleted before enumeration is also inaccessible. Later reconciliation cannot recover unavailable remote bytes. | [Source-404 branch](../../backend/internal/providers/hostinger_scan.go); synthetic deletion between listing and source download. |
| Search projection fails | Canonical mail remains readable through its conversation, but has no search results until indexing succeeds. Search exposes pending/failed coverage and retries; this is distinct from provider ingestion loss. | [Search worker](../../backend/internal/mail/search_index.go), [coverage response](../../backend/internal/mail/search.go); one failed local queue item without a search document. |
| Folder, authorization or frozen reader/search scope excludes mail | Spam/Trash/Archive are separate views; custom provider folders seed Archive. New arrivals stay outside an already opened reader snapshot. Current inbox access also controls visibility. These cases do not imply deletion of stored mail. | [Folder mapping](../../backend/internal/providers/hostinger_scan.go), [authorized queries](../../backend/internal/mail/queries.go), [reader snapshots](../features/mail-reader.md), [live-update scope](../features/mail-live-updates.md). |

## Local read-only observations

Aggregate queries on 2026-12-07 at approximately **20:06–20:07 UTC** observed:

- Eight Hostinger sources and **4,646 stored messages**, all with available canonical bodies.
- **Three active, current-generation `message_too_large` occurrences**, each without a matching canonical message. Provider-reported sizes ranged from **27,980,864 to 29,153,337 bytes**; recorded attempts ranged from five to six. No body, address, subject, credential or remote identifier was copied into this report. The provider was not queried to establish whether those sources still exist remotely.
- **One failed search queue item**, with no search document, belonging to a stored Inbox conversation.
- All eight mailboxes used polling with `hostinger_https_required` recorded for callback setup. The corrected second snapshot showed recent completed receiving scans for all eight, one partial/completed history and one retained-complete history with a current failed check. Earlier transient receiving errors had already cleared. These are point-in-time facts, not a latency guarantee.
- Stored folder placement included four Archive, five Spam and one Trash message; the remaining 4,636 belonged to Inbox conversations.

The status model deliberately permits receiving `ready` alongside content exceptions. Completed recent scans prove request freshness; they do not mean every enumerated message has a readable local copy. Existing [history documentation](hostinger-history.md) already distinguishes coverage and activity; this review makes the absent-message consequence explicit.

## Protections verified

Canonical ingestion uses transactions, generation checks, source/inbox locks and stable identities. Durable jobs retain page/item checkpoints; expired read claims resume. UID reuse with changed raw bytes retains both local messages, and concurrent history/receiving deduplicates. Reconciliation does not delete existing canonical content; local Trash remains reversible. These protections reduce interruption/overlap risks but cannot recover a never-downloaded source or bypass deterministic content limits.

## Verification

- PostgreSQL reads used explicit read-only transactions and aggregate projections. One initial status query referenced the nonexistent `webhook_mode` column; the corrected query used `receiving_mode` and completed successfully. No writes were made to the installation's application data.
- All selected `TestHostinger*` provider tests passed (**55.607 s**), including history restart, UID identity, independent receiving, callback hints, committed-item recovery and content exceptions. Their provider transport and credentials are synthetic. The client package had no matching tests under that name filter and was therefore run separately: all six HTTP-client tests passed (**0.005 s**).
- Two temporary characterization tests in an ignored backend snapshot passed (**3.876 s**): receiving stored ten of eleven messages until history recovered the eleventh; deletion after enumeration but before source retrieval converged with zero local messages and zero active content exceptions. These tests establish behavior under controlled conditions, not live delivery guarantees.
- Focused mail checks passed (**9.094 s**), covering MIME bounds, transactional ingestion/deduplication/generation checks, committed snapshots, notification recovery and search lifecycle/large-body coverage. The first run lacked `MAIL_TEST_REDIS_URL` and failed its stream fixture; it is not counted as passing.
- Documentation reconciliation checked the synchronization, integration, history, mail model, reader/live-update and search notes. The history note now states the missing-placeholder consequence explicitly; central/platform indexes link this review. All **106 relative file links** across the four changed notes resolve, and scoped Git whitespace checks pass.

Tests use disposable database schemas and isolated Redis fixtures. Temporary source/tests remain ignored under `.cache/mail-visibility-review/`. No real email was sent, deleted or moved, and no authenticated provider request or browser acceptance test was performed. A full remote/local reconciliation, production storage/backup verification and live callback/send/receive validation remain unverified.

## Recommended follow-up (not implemented)

1. Represent failed occurrences as authorized visible message entries with a clear unavailable-content reason, independent of successful MIME conversion. Preserve bounded raw content where retrieval succeeds, so recovery does not depend solely on the provider retaining it.
2. Decide and document supported raw/body sizes; use an appropriate bounded storage/parsing strategy for larger mail. Merely retrying the same hard cap does not recover the three observed failures.
3. Extend recent receiving to continue to a verified boundary rather than stopping unconditionally after ten entries. Preserve independent history/receiving scheduling and per-item checkpoints.
4. Retain safe disappearance evidence for an enumerated source that returns 404, and investigate the failed search projection separately.

These are recommendations, not accepted implementation decisions. A guarantee that no received email can be missed is not supported by the current implementation or this verification.

The owner subsequently requested a solution proposal. [The reliability plan](mail-reliability-plan.md) expands these recommendations into durable discovery, private raw retention, paginated receiving and partial search recovery, with delivery slices and acceptance gates. At that stage it remained proposed, without changing the findings above.

The owner later authorized implementation. [Durable capture](mail-capture.md) addresses the first visibility gap by retaining observations and safe failure reasons before downloads. The measurements above remain historical evidence; later deliveries record their own recovery results.

## Related notes

- [Mail synchronization](mail-synchronization.md)
- [Hostinger integration](hostinger-integration.md)
- [History progress and recovery](hostinger-history.md)
- [Search architecture](../architecture/email-search.md)
- [Platform index](index.md)
