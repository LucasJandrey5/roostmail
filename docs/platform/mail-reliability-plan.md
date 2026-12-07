---
title: Mail Reliability Proposal
type: subject
status: accepted
tags: [platform, email, hostinger, reliability]
---

# Mail Reliability Proposal

## Purpose and status

The owner accepted implementation on 2026-12-07 in response to the [visibility investigation](mail-visibility-review.md). The original proposal below defines the selected direction. [Durable capture](mail-capture.md) and [private original retention](mail-original-capture.md) record the first two implemented slices and their verified boundaries. [Resumable receiving](mail-receiving.md) implements the receiving and diagnostic follow-up; [partial search](../architecture/email-search.md#partial-projection-recovery--2026-12-07) completes the remaining implementation.

The target is that every **enumerated** provider occurrence has a durable, authorized local outcome, and a downloaded original survives later processing failures. Mail removed before the provider exposes it to this installation remains outside that guarantee. Successful polling, matching counts or webhook delivery alone cannot prove complete capture.

## Recommended design

### 1. Record discovery before downloading or parsing

Commit a durable observation and its retrieval work when a listing page is saved. Store source/connection generations, folder/UID, observation time, provider-reported date/size and bounded envelope metadata. The official listing already contains subject, sender, recipients, message IDs and attachment metadata; the current client only decodes UID/path/date/size. Exclude inbound BCC from reader-facing metadata, retain existing local read semantics and tolerate absent/malformed display fields without rejecting the entire observation.

Expose unlinked observations in the authorized mail list with their available envelope and explicit pending/unavailable content state. A source 404 retains the observed entry and its disappearance reason; it must not silently clear the only evidence. Do not imply a read receipt, message body or verified sender when none exists.

A proposed observation table is separate from verified canonical identity. **Folder/UID, envelope similarity and Message-ID must not become proof of message equality.** After retrieving and hashing the raw source, reuse the existing occurrence/digest resolver. Link the observation to its verified message atomically and remove its provisional list representation in the same commit. Changed raw bytes under a reused UID retain a separate message. Re-observing an already verified occurrence must not produce a second visible entry. Identical-content UID reuse remains subject to the documented provider identity limitation.

This needs an additive migration, a list/status contract for pending entries and stable pagination/count/snapshot behavior. Provisional entries must be distinguishable from readable conversations; their handling must preserve existing favorites, shared reading and organization state when canonical content arrives. Those contract details and regression fixtures belong in the first implementation slice, before rollout.

### 2. Retain raw mail before MIME conversion

Stream each RFC822 response into a private temporary file while hashing and enforcing size, deadline, disk quota and free-space bounds. Publish a durable object using fsync/atomic rename, then commit its reference; interrupted downloads must never be marked saved. Only then schedule conversion. Reuse the private local storage architecture, with explicit raw-object references and cleanup protection added before any raw object is retained. Current attachment cleanup knows only existing attachment/compose references and must not collect retained raw mail as an orphan.

Recommend an initial **64 MiB raw-message cap**, configurable within a tested bounded range. This is a proposed installation limit, not a Hostinger limit or SLA. It covers the observed approximately 28–29 MB sources if they remain available remotely. Validate memory/disk consumption before selecting the final range. A message above the cap or blocked by disk capacity still retains its visible observation and reason.

Keep the **8 MiB combined rendered-body cap** initially. Oversized or invalid bodies leave an available envelope and explicit unavailable/partial rendering, with the original retained for later processing. Parse parts incrementally, isolate attachment/preview failures and retain existing part/depth/pixel limits. Streaming network input alone does not solve the current parser's repeated in-memory copies: conversion and original-part extraction must be adapted too. An attachment exceeding its own tested limit gets an independent file state; it must not erase an otherwise readable email.

Use separate capture, conversion and search work states. Transient failures retry with backoff; deterministic failures wait for a relevant parser/configuration change or explicit reprocessing. Reprocessing uses the saved original and generation/lease fences, preserves verified identity/local state and emits the existing commit-bound refresh hint. Do not add a public raw-file path or raw-download endpoint in this slice; retained originals are backend recovery data under current inbox boundaries. Database/file backups and restore verification must include the new references and objects.

### 3. Drain new arrivals across pages

Replace the unconditional ten-entry receiving stop with a resumable, per-folder scan that continues until its verified previous boundary, or to the folder end when that boundary is absent. Commit observations and next-page work before downloading bodies. Yield after bounded work while retaining the exact cursor/backlog; a job-step limit must never discard the remaining pages or label the mailbox caught up. Keep folder fairness and the existing reserved receiving/history request budget.

Recheck an overlapping recent range when pages mutate, give fresh Inbox work priority without starving older pending work, and retain full manifest reconciliation. The API's offset pagination and lack of documented UIDVALIDITY prevent a UID high-water mark from being a universal completeness proof. Generation changes, missing boundaries or conflicting observations require renewed reconciliation rather than trusting an old cursor. Regular full checks remain necessary for old-UID changes, folder moves and downtime.

Configure reachable public HTTPS callbacks when the installation is ready; polling and reconciliation remain recovery paths. Callbacks improve wake-up time and do not replace durable enumeration or establish a no-loss guarantee. Visible receiving feedback must distinguish a fresh completed request from pending capture/conversion exceptions.

### 4. Make search failures recoverable without hiding the whole message

First diagnose the known failed queue item with a safe stage/reason code; its actual cause has not yet been established. Index independently supported fields so an unsupported body does not prevent subject/sender metadata from being searchable. Report partial coverage explicitly and keep failed fields eligible for recovery. Never mark an envelope-only projection as complete body coverage or claim that body-only queries can find unavailable text. Preserve authorized counts, ranking and cursor invalidation when coverage changes.

Expose bounded backlog/oldest-pending age, capture failures, raw-storage capacity, conversion exceptions and search coverage through the existing status/diagnostic surfaces. This is functional scope, not a selected visual redesign. Keep technical detail in settings and contextual content availability in Mail, following current product conventions. Alerts must distinguish attention required from ordinary in-progress work; an independent worker heartbeat does not prove healthy mail capture.

## Delivery sequence and acceptance gates

| Slice | Concrete outcome | Required acceptance evidence |
| --- | --- | --- |
| 1 — Account for observed mail | Durable observation, visible unavailable/pending entries, retained 404 evidence and atomic canonical linking. | A malformed MIME message and a source deleted after listing remain visible; restart between listing/fetch/link loses no committed observation; normal mail appears once; reused UID with changed bytes keeps both verified messages; inbox authorization, shared state and snapshot/list continuations remain valid. |
| 2 — Capture and recover larger originals | Private streaming raw storage, bounded conversion and targeted retry of the three known oversized occurrences. | Sources just below/above 25 MiB and the proposed 64 MiB cap have correct outcomes; peak memory is measured; disk-full/timeout/crash never publishes incomplete objects; originals survive parser failure, cleanup and backup/restore; successful retry preserves identity. The observed three require an authorized live read to establish current remote availability before claiming recovery. |
| 3 — Drain arrivals and restore search coverage | Receiving continues beyond ten and search retains supported metadata during body failure. | Bursts of 11, 101 and 1,001 entries reach an accounted outcome without waiting for the regular history interval in a controlled fixture; moving offset pages, callbacks during work, multiple folders, rate limits and restart preserve pending work. Search failure/recovery changes coverage honestly and retains access/filter/ranking behavior. Diagnose/replay the known failed local item and verify its supported queries. |

Each slice must include its migration/API/catalog/documentation changes and focused tests in a separate commit. Proposed reader/status changes need the mandatory frontend skills when designed or implemented. No provider send, DNS/MX change, development reset or new service is required by this proposal. Expected runtime cost is extra raw storage and more receiving enumeration under bursts; capacity and request-budget measurements are release gates, not assumed results.

## Current integration points

- [Hostinger DTOs/response reader](../../backend/internal/integrations/hostinger/client.go): decode bounded listing envelopes and add a bounded streaming source reader.
- [Hostinger scan](../../backend/internal/providers/hostinger_scan.go), [durable jobs](../../backend/internal/providers/hostinger_worker.go) and [content recovery](../../backend/internal/providers/hostinger_content.go): receipt scheduling, paginated capture and independent conversion/retry.
- [Canonical ingestion](../../backend/internal/mail/incoming.go), [ingest invariants](../../backend/internal/mail/ingest.go) and [queries](../../backend/internal/mail/queries.go): atomic receipt linking, state preservation and authorized visibility.
- [MIME parser](../../backend/internal/mail/mime.go), [original-part extraction](../../backend/internal/mail/attachment_originals.go) and [private file adapter](../../backend/internal/mailfiles/store.go): separate current 25 MiB bounds and bounded streaming/conversion work.
- [Search indexing](../../backend/internal/mail/search_index.go) and [attachment storage/cleanup/backup conventions](attachment-storage.md): partial projection recovery and safe raw retention.

These were the original integration points. The linked capture/original/receiving notes now document implemented schemas and API fields; the recommendation text remains the accepted design history.

## Verification and remaining decisions

On 2026-12-07, source review reconfirmed the integration points above and the current HTTP, MIME, original-part and file-store limits. The official public OpenAPI **1.4.0** was fetched read-only and inspected: `V1.FolderMessages.Message` includes envelope fields; the list accepts 1–100 entries per page and descending UID sort; the source endpoint returns binary RFC822. The schema exposes no atomic listing snapshot or UIDVALIDITY contract on these inspected operations. Live behavior remains unverified.

Documentation was checked against the visibility review, history lifecycle, storage/backup conventions and current schema/query invariants. This proposal changes documentation only; prior investigation tests remain historical evidence, and no application tests were rerun. All 114 relative file links across the four changed notes resolve, and scoped whitespace checks pass. Unrelated frontend work is excluded from the proposal commit.

Provisional entries use separate signed pagination and counts, with reading/organization reserved for verified messages; [capture](mail-capture.md) records that implemented choice. [Private originals](mail-original-capture.md) record retention and the tested configuration range; [receiving](mail-receiving.md) records catch-up and capacity diagnostics. [Partial search recovery](../architecture/email-search.md#partial-projection-recovery--2026-12-07) implements the final slice.

## Related notes and sources

- [Mail visibility and loss review](mail-visibility-review.md)
- [History progress and recovery](hostinger-history.md)
- [Mail synchronization](mail-synchronization.md)
- [Local mail data model](../architecture/mail-data-model.md)
- [Search architecture](../architecture/email-search.md)
- [Official Hostinger message listing](https://docs.hostinger.com/emails/mail-api/messages/list-messages)
- [Official Hostinger OpenAPI](https://api.mail.hostinger.com/openapi/openapi.json)

## Implementation outcome

The implementation is recorded in [capture](mail-capture.md), [original retention and live recovery](mail-original-capture.md), [receiving and diagnostics](mail-receiving.md) and [partial search](../architecture/email-search.md#partial-projection-recovery--2026-12-07). The three previously oversized sources were retained and converted in development. Public HTTPS callback and actual send/receive validation remain pending; polling and reconciliation are the current recovery path. No application can recover provider mail deleted before observation. Production throughput/restore validation remains separate from the synthetic and development evidence.
