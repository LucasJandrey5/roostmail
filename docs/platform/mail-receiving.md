---
title: Resumable Mail Receiving
type: subject
status: implemented
tags: [platform, email, hostinger, reliability]
---

# Resumable Mail Receiving

## Behavior

Receiving checks the ten newest entries in every discovered folder, prioritizing Inbox, then drains previously unseen UID intervals with ascending 100-entry pages. Each finite interval ends at the head observed by that recent probe. The first pass, a missing/current-generation boundary or a regressed head scans from UID 1. Migration 31 does not infer coverage from older ten-entry receiving cursors or canonical UID maxima.

The recent probe and older catch-up have distinct status. A successful recent all-folder probe updates freshness; it does not mean older work or conversion has finished. Settings show **Checking mail** while a receiving cursor remains, plus separate pending/unavailable observations, saved originals, conversion/storage exceptions and oldest pending observation. Administrator diagnostics also expose the shared private-file quota, used/reserved bytes, space available above the disk reserve and configured raw limit. Capacity failure is explicit; the displayed available capacity is a point-in-time measurement, not reserved future space.

## Continuity and fairness

[The scan](../../backend/internal/providers/hostinger_scan.go) saves exact observed pages before source reads. [The receiving helper](../../backend/internal/providers/hostinger_receiving.go) commits completed folder boundaries under current generation/lease fences. The next request uses the last processed UID plus one, always page 1 of the remaining bounded interval. Deleting earlier remote entries therefore cannot shift an offset past unobserved entries. A crash can replay committed work safely through digest identity.

A 60-second elapsed recent-probe interval can interrupt catch-up for a fresh all-folder probe. Callback hints use the separate Inbox check described below by default. The original page/cursor resumes afterwards. Interruptions are bounded to once per retained page, so continuous hints still permit older folders/pages to progress. A job-step limit only yields; it never discards the cursor. The existing foreground/history request-start budget and Retry-After cooldown remain active, with remote calls outside database transactions.

Full two-manifest history reconciliation remains necessary: the official API does not expose UIDVALIDITY or a transactional listing snapshot. Same-head UID reuse, old-UID edits, inconsistent provider listings and deletion before observation cannot be proven complete by a high-water mark. Captured originals and visible observations preserve evidence after local enumeration; no unconditional no-loss or delivery-latency guarantee is made. Public HTTPS callback/send/receive validation remains pending in loopback development.

## Priority Inbox checks

[Migration 33](../../backend/db/migrations/00033_hostinger_inbox_checks.sql) gives each receiving job a separate saved page, requested/started/completed revisions, an opaque check scope, a cached Inbox path and the next regular poll deadline. Changing either generation clears the saved check and replaces its scope. An authenticated callback records the hint in the existing transaction. Repeated hints before the next claim share a listing. Hints during processing leave a newer revision pending.

[The worker](../../backend/internal/providers/hostinger_worker.go) gives pending checks a five-second scheduling advantage over equally due polls. [The check](../../backend/internal/providers/hostinger_check.go) uses the last confirmed Inbox path or discovers it, including after a folder 404. It lists up to ten recent entries and [commits observations and pending work](../../backend/internal/providers/hostinger_capture.go) before retrieving originals. An unchanged, already linked entry can wait for digest verification by a regular scan. Missing links and changed listings still require retrieval. Each step processes at most one source. Due regular work gets a turn between checks. The normal cursor, per-folder boundaries and all-folder freshness remain independent. Even an empty completed check notifies local listeners.

The [HTTP client](../../backend/internal/integrations/hostinger/client.go) honors a valid retry deadline or falls back to one minute. After a 429 the worker saves a connection-generation deadline and extends the Redis gate. Repeated windows within five minutes increase the wait up to five minutes, always respecting longer upstream delays. A random delay of up to half a second spreads retries. [Resumable requests](../../backend/internal/providers/hostinger_rate.go) yield on Redis waits longer than the ordinary 250 ms spacing. The scheduler skips blocked remote jobs and permits local conversion. History slows temporarily after throttling and more when another current connection also reports throttling. Foreground checks on healthy connections remain eligible. The dispatch path still makes no automatic retry of a send.

Worker logs for slow, failed and priority steps include queue and hint ages, budget wait, summed HTTP response-header time, call, listing, source and 429 counts, retry or scheduling delay and safe outcome. Slow conversions record elapsed time since raw storage. No address, message data, remote IDs or credentials are logged by this instrumentation. The existing observation, raw creation, message and search timestamps remain available for authorized investigation. Neither a provider timestamp nor a callback proves when a particular message became listable.

## Contract and code

[Migration 31](../../backend/db/migrations/00031_receiving_ranges.sql) adds generation-scoped `hostinger_receiving_boundaries`. [The Hostinger client](../../backend/internal/integrations/hostinger/client.go) uses the official fixed-origin POST folder message search with a UID range and ascending UID sort; it validates local bounds and the adapter rejects nonascending/out-of-range responses. No user search query is sent to the provider.

[Capture health](../../backend/internal/mail/capture_health.go) is shared by the authorized inbox status and administrator connection summary. It exposes counts and timestamps, never raw file paths, digests, provider UIDs or hidden recipients. Go checks current access before responding. [Private capacity](../../backend/internal/mailfiles/capacity.go) counts temporary reservations and attachments as well as raw sources; saved-original bytes are logical reference totals. [OpenAPI](../../api/providers.yaml) and [mail schemas](../../api/mail.yaml) define optional additive diagnostics for compatibility with existing clients. [Settings](../../frontend/src/features/providers/hostinger-connection.tsx) retain their existing cards/disclosure layout and English/pt-BR catalogs.

## Verification

On 2026-12-07, focused disposable PostgreSQL/Redis tests passed in 172.139 seconds: receiving alone drained 11, 101 and 1,001 message bursts without advancing history. Deletion after the first UID page, service restart, new arrivals above a fixed head, regressed heads, obsolete generations and continuous callback fairness retained all expected identities. Source transport tests check the exact read-only UID request and invalid bounds. Final suite limits and passing browser/focused checks are recorded in [testing](../engineering/testing.md).

These use synthetic provider responses with private local storage and isolated services. They do not establish live Hostinger UID-search behavior under load, production throughput or a maximum catch-up delay. Polling may perform a full first interval after upgrade; raw storage and provider budget remain bounded, but large mailboxes take time.

## Related notes and sources

- [Durable capture](mail-capture.md), [private originals](mail-original-capture.md), [history](hostinger-history.md), [synchronization](mail-synchronization.md), [accepted reliability plan](mail-reliability-plan.md).
- [Official Hostinger OpenAPI](https://api.mail.hostinger.com/openapi/openapi.json), inspected version 1.4.0 on 2026-12-07: folder message search supports UID sets/ranges, ascending UID sort and pages of 1–100. Live behavior remains separately unverified.
