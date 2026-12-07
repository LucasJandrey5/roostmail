---
title: Hostinger History Progress and Recovery
type: subject
status: implemented
tags: [platform, hostinger, history, performance]
---

# Hostinger History Progress and Recovery

## Purpose

Keep usable local mail independent from current provider work. This implements the owner's accepted follow-up to the [2026-12-07 review](hostinger-performance.md#history-efficiency-and-status-review--2026-12-07), preserving the selected Connections cards and independent receiving/sending. It does not change the provider request budget or invent a fixed percentage or delivery guarantee.

## Independent status facts

[Migration 27](../../backend/db/migrations/00027_hostinger_history_progress.sql) adds the common `hostinger_source_progress` view. Administrator connection summaries and authorized inbox status read the same projection, retaining their existing administrator/per-inbox Go checks. The nested `progress` object exposes current phase, retained coverage, locally stored messages, active exception count, last committed progress, last completed history check, retry times and safe previous provider error/HTTP status. Historical errors do not replace successful current work.

| Situation | User feedback | Coverage |
| --- | --- | --- |
| Initial enumeration/download in progress | In progress | None or partial |
| Checking previously completed history | Checking history | Retained from the last completed scan |
| Failed request waiting for a retry | Retry scheduled, with the scheduled time | Retained |
| No recent checkpoint and no active claim during an unfinished pass | Waiting for progress | Retained |
| Two stable manifests with unresolved content failures | Completed with exceptions | Partial |
| Two stable manifests without content exceptions | Complete | Complete |
| Inactive inbox, disconnected/restricted connection or unavailable mailbox | Paused | Retained |

Successful per-item checkpoints also clear a stale source `failed` status and persist `running`. A lease is evidence of active work; brief gaps between claims do not stop a pass. An unfinished pass with neither an active claim nor committed progress for three minutes is described as waiting, rather than promising that a worker is still processing. The last completed history check includes partial checks and is independent of the last completed receiving scan.

A receiving scan that completes with unreadable content is **ready**, with exceptions reported independently. A scan older than three minutes or a current receiving request failure can still be **delayed**. No new mail is needed to prove freshness. Callbacks and public HTTPS prerequisites are unchanged.

## Stable partial history and item recovery

Two full ordered manifests and unchanged folder metadata establish a completed verification pass even when content exceptions exist. Failed occurrences remain represented in that manifest; oversized responses use a failure marker, never a verified canonical content identity. Such a result stays partial and is never promoted to full content coverage. Regular 15-minute full reconciliation remains, but invalid content no longer drives non-converging full passes.

Content exceptions do not create canonical message rows. [Durable capture](mail-capture.md) now retains a separate visible observation before source retrieval, including oversize, MIME and disappearance failures. Its independent pagination/counts preserve canonical identity and reader snapshots. The [2026-12-07 visibility review](mail-visibility-review.md) records the original omissions; capture addresses their silent visibility consequence, while unchanged size/parser limits still require later reliability work.

Each error records source/connection generations, folder/UID, raw digest or explicit oversized marker, parser version, a safe reason, attempts and next retry. New/different content deactivates the older exception. Successful retrieval/ingestion clears that occurrence's errors; an authoritative 404 retires them. A completed stable enumeration retires failures not observed since that pass started, using a database timestamp. Active counts exclude other generations and historical inactive rows; they are not the size of the historical error table.

The independent durable `content` lane claims one mailbox job installation-wide and processes at most one due error per step. It shares the history-priority request budget, leaving receiving/sending priority unchanged. Discovery creates/resets its jobs with the same generation fences as the existing lanes. Restarts repeat safe read work; there are no additional outgoing submissions.

Actual failed parse attempts back off from one minute exponentially to at most 24 hours. Re-observing the same raw failure during receiving or full history refreshes its observation time without parsing again, incrementing attempts or moving its retry time. A changed raw digest or parser version bypasses that cache. The subsequent [original-capture delivery](mail-original-capture.md) streams and retains raw sources with a default 64 MiB cap, independent of the 8 MiB rendered-body and 25 MiB original-attachment bounds. Over-cap sources remain visible observations.

Recovery verifies current generations, inbox activity, mailbox availability and the durable lease before writing failure state. Successful item recovery schedules a normal full verification; it does not declare complete coverage from one recovered message. Provider transport failures retain the ordinary bounded job retry/cooldown behavior separately from deterministic content backoff.

MIME errors retain a fixed stage category (bounds, headers, addresses, parts or metadata). Provider errors retain a safe code and numeric HTTP status. Bodies, arbitrary upstream error messages, headers and credentials do not enter these diagnostics.

## Reusing verified local content

The adapter still downloads and hashes authoritative RFC822 content. An exact occurrence/raw-digest match can skip MIME conversion, preview generation and canonical ingestion only when its parser version is current and the canonical body is available. Attachments must retain checked previews where applicable, original-file metadata with no retryable storage errors; deterministic unavailable-original states remain explicit until the parser changes; configured storage also checks whether the original objects exist. Missing bodies/files/derivatives use the existing recovery path. No match based only on UID, size, date or Message-ID is accepted.

Unambiguous moves, simultaneous copies, reused UIDs and shared inbox reading retain the existing identity behavior. Parser/derivative changes must bump `hostingerParserVersion` so older successes and failures are re-evaluated. Cursor and progress are written together after every applied item; the duplicate end-of-batch cursor write is removed. The durable page-before-fetch checkpoint and all item/generation boundaries remain.

## Settings feedback and refresh

[The card](../../frontend/src/features/providers/hostinger-connection.tsx) retains the three stages and Details disclosure. It visibly reports available messages, current-pass examined count during work, active exceptions, scheduled request retry and relative last receiving check. Detailed coverage, previous failure, HTTP status and content retry time remain behind Details. Exception counts never masquerade as a fixed import percentage, and the view does not estimate completion time. Inbox Overview uses the same phase labels. Technical status stays out of Mail navigation.

One polite contextual region announces stage changes; every counter increment is not announced. Text and distinct icons accompany scoped semantic colors. English and Brazilian Portuguese use the existing catalogs, neutral supporting copy and wrapping desktop/narrow layouts. Provider-request guidance is contextual to Hostinger, avoiding the legacy shared error copy naming another provider.

[The refresh hook](../../frontend/src/features/providers/use-hostinger-summary.ts) serializes requests, aborts on hide/unmount, revalidates on visibility return and rejects old-connection results. Visible active/retry work refreshes after five seconds; idle completed/partial history after 30 seconds. Failed requests back off from ten to 60 seconds. A failed status fetch retains data with an explicit stale notice and its last UI refresh time, distinct from provider scan time. HTTP 401/403/404 clears retained private data. No provider request or stream per mailbox is added.

## Setup

Apply the additive migration with `make migrate`, then rebuild/restart API and worker with `make restart-backend`. The development frontend reloads its code. No reset, new credential, service, storage volume, public callback or email send is required. Existing pre-upgrade errors are not counted as active until re-observed under current generation/parser evidence; existing occurrences get their parser version when verified normally.

## Verification

[Focused PostgreSQL regressions](../../backend/internal/providers/hostinger_progress_test.go) verify stable partial convergence, no repeated deterministic parse attempts, independent retry/backoff, content/parser recovery, removal of obsolete failures, exclusion/fencing of other source generations, transient request failure/resume, consistent administrator/inbox projection, unchanged canonical timestamps, missing-body repair and original-file recovery. The existing access-restoration assertion now includes the fourth mailbox lane.

[Browser regressions](../../frontend/e2e/history-progress.spec.ts) use synthetic authenticated API responses and controlled time. Six desktop/mobile cases pass, covering progress/retry, preserved Details, live-region context, stale response/recovery, hidden-tab suspension, idle cadence, denied-data clearing, Portuguese/dark diagnostics and 320px horizontal fit. The existing Connections/Hostinger browser suites also pass all 24 cases. Desktop/light and narrow Portuguese/dark captures were inspected in one round with one confirmation after correcting contextual error copy; no replacement design was introduced. The mechanical detector returned no findings. Physical devices, other engines and actual assistive-technology speech remain unverified.

The existing five synthetic performance scenarios pass in **51.676 s**. The 12-message two-pass history sample took **7.418 s**, 30 HTTP calls, 24 raw fetches, 16 steps and zero idle polls; its artificial-pause counterfactual took **21.127 s**. A mid-pass receiving hint reached commit in **0.732 s** with three calls. The preceding sample was 7.397 s: these rate-budget-dominated runs show no established wall-clock speedup from the new local cache. The demonstrated improvements are avoiding repeated canonical writes/parses, converging with exceptions and fewer idle/hidden status requests. No live delivery, provider quota or production percentile was measured.

Final package/static/build results and local runtime evidence are recorded in [testing](../engineering/testing.md#hostinger-history-progress-and-recovery).

## Related notes

- [Hostinger integration](hostinger-integration.md)
- [Background jobs](background-jobs.md)
- [Performance investigation](hostinger-performance.md)
- [Local mail data model](../architecture/mail-data-model.md)
- [Attachment storage](attachment-storage.md)

## Resumable receiving follow-up

[UID-range receiving](mail-receiving.md) now follows the recent ten-entry probe with a durable scan of unseen arrivals. Freshness, catch-up, observation/conversion exceptions and private-file capacity are separate facts; a successful recent probe does not imply an empty backlog. Existing history reconciliation, callback fallback, authority and request-budget limits remain required.
