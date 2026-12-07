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

New callback hints or a 60-second elapsed recent-probe interval temporarily interrupt catch-up for a new recent all-folder probe. The original page/cursor resumes afterwards. Interruptions are bounded to once per retained page, so continuous hints still permit older folders/pages to progress. A job-step limit only yields; it never discards the cursor. The existing foreground/history request-start budget and Retry-After cooldown remain active, with remote calls outside database transactions.

Full two-manifest history reconciliation remains necessary: the official API does not expose UIDVALIDITY or a transactional listing snapshot. Same-head UID reuse, old-UID edits, inconsistent provider listings and deletion before observation cannot be proven complete by a high-water mark. Captured originals and visible observations preserve evidence after local enumeration; no unconditional no-loss or delivery-latency guarantee is made. Public HTTPS callback/send/receive validation remains pending in loopback development.

## Contract and code

[Migration 31](../../backend/db/migrations/00031_receiving_ranges.sql) adds generation-scoped `hostinger_receiving_boundaries`. [The Hostinger client](../../backend/internal/integrations/hostinger/client.go) uses the official fixed-origin POST folder message search with a UID range and ascending UID sort; it validates local bounds and the adapter rejects nonascending/out-of-range responses. No user search query is sent to the provider.

[Capture health](../../backend/internal/mail/capture_health.go) is shared by the authorized inbox status and administrator connection summary. It exposes counts and timestamps, never raw file paths, digests, provider UIDs or hidden recipients. Go checks current access before responding. [Private capacity](../../backend/internal/mailfiles/capacity.go) counts temporary reservations and attachments as well as raw sources; saved-original bytes are logical reference totals. [OpenAPI](../../api/providers.yaml) and [mail schemas](../../api/mail.yaml) define optional additive diagnostics for compatibility with existing clients. [Settings](../../frontend/src/features/providers/hostinger-connection.tsx) retain their existing cards/disclosure layout and English/pt-BR catalogs.

## Verification

On 2026-12-07, focused disposable PostgreSQL/Redis tests passed in 172.139 seconds: receiving alone drained 11, 101 and 1,001 message bursts without advancing history. Deletion after the first UID page, service restart, new arrivals above a fixed head, regressed heads, obsolete generations and continuous callback fairness retained all expected identities. Source transport tests check the exact read-only UID request and invalid bounds. Final suite limits and passing browser/focused checks are recorded in [testing](../engineering/testing.md).

These use synthetic provider responses with private local storage and isolated services. They do not establish live Hostinger UID-search behavior under load, production throughput or a maximum catch-up delay. Polling may perform a full first interval after upgrade; raw storage and provider budget remain bounded, but large mailboxes take time.

## Related notes and sources

- [Durable capture](mail-capture.md), [private originals](mail-original-capture.md), [history](hostinger-history.md), [synchronization](mail-synchronization.md), [accepted reliability plan](mail-reliability-plan.md).
- [Official Hostinger OpenAPI](https://api.mail.hostinger.com/openapi/openapi.json), inspected version 1.4.0 on 2026-12-07: folder message search supports UID sets/ranges, ascending UID sort and pages of 1–100. Live behavior remains separately unverified.
