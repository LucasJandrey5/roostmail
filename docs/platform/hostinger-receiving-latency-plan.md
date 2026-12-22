---
title: Hostinger Receiving Latency Plan
type: subject
status: implemented
tags: [platform, email, hostinger, performance]
---

# Hostinger Receiving Latency Plan

## Goal and evidence

Make a new Inbox message readable promptly, even while other mailboxes import history. Give a reader waiting for time-sensitive mail a way to request a check and see whether it ran. The [worker](mail-receiving.md#priority-inbox-checks) and [explicit Refresh](../architecture/http-api.md#manual-inbox-check) implement this behavior starting with migration 33. Version 0.2.0 is [deployed](../engineering/releases.md#020-scope). The initial live measurements verify checks, with longer traffic comparisons and end-to-end delivery timing still pending.

The 2026-12-22 read-only production investigation found one reported message in Inbox with available content and a current search document. The deployment ran v0.1.1 through migration 30. Elapsed times below use the message timestamp as a reference. It cannot establish when Hostinger first made the message available through its API.

| Milestone | Elapsed | Evidence |
| --- | ---: | --- |
| First local observation | 299.34 s | `mail_capture_items.observed_at` |
| Readable message committed locally | 300.22 s | `mail_messages.first_seen_at` |
| Search document indexed | 300.91 s | `mail_search_documents.indexed_at` |

Two of four recent Inbox observations for that mailbox took over two minutes. Worker logs showed repeated receiving errors during the delay. The mailbox used webhooks and its last recorded history error was HTTP 429. A later snapshot showed two active receiving jobs, eight waiting and one throttled across eleven mailboxes. The logs identify the type of work but cannot tie a specific failure or callback to this message. Check callback timing, queue contention, provider visibility and throttling separately. Start before capture, where nearly all the observed delay occurred.

## Implementation requirements

### 1. Measure the wait and reproduce it

- Trace authenticated [callback](../../backend/internal/providers/hostinger_webhook.go), manual request or scheduled poll through durable enqueue, claim, request budget wait, Inbox listing, observation, original save, conversion, commit and visible list update. Track time spent waiting for the next eligible request separately from provider response time. Use internal operation IDs and bounded aggregate metrics. Exclude credentials, addresses, message contents, provider identifiers and callback payloads.
- Record queue age, time since the last successful Inbox check, calls by operation, repeated downloads, HTTP 429 counts and retry duration. Separate a successful empty check from a failed one. A callback is an opaque hint. Only correlate individual deliveries in controlled fixtures with known arrivals.
- Replay eleven mailboxes on two connections with active history, one busy mailbox, duplicate callbacks and a slow or throttled connection. Compare v0.1.1 and the current [UID range implementation](mail-receiving.md) on separate disposable databases. Include first synchronization after migration 31, which can scan from UID 1. Measure both under the same load before attributing improvements to an upgrade.

### 2. Keep a throttled connection from occupying both receiving workers

The [worker](../../backend/internal/app/worker.go) runs two receiving loops. [Claims](../../backend/internal/providers/hostinger_worker.go) use due time across connections. The [Redis budget](../../backend/internal/providers/hostinger_rate.go) already spaces starts by 250 ms per token and favors foreground work three to one under contention. A worker can still wait inside a claim for up to its 60-second work deadline.

- On a long wait, persist the next eligible time for the affected connection generation, release the claim and let another eligible connection run. Recheck the shared budget immediately before each request. Keep the normal short spacing and prevent both loops from waiting on the same blocked budget.
- Preserve the [client's](../../backend/internal/integrations/hostinger/client.go) `Retry-After` handling. Keep a one-minute minimum fallback when absent, increase the delay on consecutive 429s and stagger retries after the deadline. A new hint can move work forward only as far as that deadline. Keep pending requests across restarts. Reduce background traffic during repeated throttling and recover gradually.
- Track correlated failures across connections. If limits affect the whole installation, reduce aggregate traffic as well. The [Hostinger Mail API guidance](https://docs.hostinger.com/emails/mail-api#rate-limits) warns that repeated 429s may cause temporary IP blocking. The current spacing is a local choice. Do not assume an upstream quota or raise concurrency to work around it.

### 3. Check the Inbox first with fewer requests

- Combine callbacks and manual requests for the same source and generation into one pending check. If a hint arrives after listing starts, retain one follow-up. Give eligible checks priority over routine polling, with rotation across mailboxes and reserved progress for older work.
- The [scan](../../backend/internal/providers/hostinger_scan.go) already orders Inbox first, but discovers folders and fetches original sources for listed entries on each pass. Use the last confirmed Inbox path for a bounded recent listing. Rediscover on missing or invalid mapping. Commit observations before downloads, process unseen or changed candidates first and yield to other mailboxes. Keep the original page and UID cursor resumable.
- Defer repeat verification of known entries to the scheduled scan. Never treat matching UID, size or date as proof of content identity. Preserve digest checks, unresolved items, private originals, full reconciliation and discovery of mail delivered to other folders. An Inbox-only check must never advance all-folder freshness or mark history complete. Retain automatic polling when callbacks are lost.

### 4. Make explicit Refresh request a check

- For active, connected Hostinger inboxes, use `POST /api/v1/inboxes/{id}/mail-refresh` alongside the [mail handlers](../../backend/internal/mail/handler.go). Require the existing session, CSRF checks and current Go [inbox read access](../features/inbox-access.md), including read-only members. Validate source and connection generations on enqueue and execution. Rate-limit per user and mailbox. Coalesce across tabs and users. Record work transactionally and wake the worker after commit.
- Return 202 with a check revision and safe status. Expose completion, delay, retry time when known and failure through authorized mail status. Correlate with the requested revision so an earlier check cannot finish a newer one. Update [OpenAPI](../../api/mail.yaml) and generated clients together.
- Keep the desktop and mobile [Refresh controls](../../frontend/src/features/mail/mail-workspace.tsx). Reload local results immediately and request a recent Inbox check on explicit folder refresh only. Keep search, automatic refresh, navigation and mutation reloads local. Preserve the open reader and existing [live update rules](../features/mail-live-updates.md). Handle completion even when no mail changed via a status hint and bounded polling fallback.
- Give immediate accessible feedback for queued, checking, waiting for provider, checked and failed states in English and Brazilian Portuguese. Keep existing mail usable and suppress duplicate clicks. Report the last successful check and show pending conversion separately. Never report success on enqueue. Discard stale responses on mailbox change or access loss.

## Acceptance targets

Use at least 100 controlled arrivals per timing scenario with a fixed 500 ms provider response time, small valid messages visible at trigger time and concurrent history. Report median, p95, worst case, failures and request counts alongside the baseline. These are engineering targets for the fixture. Live delivery includes provider and network delays.

| Scenario | Pass condition |
| --- | --- |
| Callback or explicit Refresh, healthy connection | p95 at most 10 s from durable request to readable local commit and 2 s more to a visible first page with SSE. Measure the two stages separately. |
| No callback | p95 within 75 s from simulated Inbox availability to readable commit with the existing 60 s poll interval. |
| One connection returns 429 | Zero new starts on its blocked budget before expiry. Healthy connection meets the same target. With one pending check and recovered service, start the retry within 10 s after eligibility. Test missing and dated retry headers, repeated limits and restart. |
| Burst of clicks and callbacks | One pending check per source, at most one follow-up for hints during a check, no duplicate mail. Fewer calls than baseline for repeated checks of an unchanged Inbox. |
| Continuous traffic and recovery | Older pages, other folders and history progress. Retain every expected identity across restart, UID reuse, deletion, token rotation and 11/101/1,001-message bursts. |
| Access and browser | Denied or revoked access creates no new work. Test empty Inbox, delayed and failed checks, mobile and desktop, both locales, disconnected SSE, keyboard feedback and mailbox switching. |

## Rollout and verification

1. Run [provider, receiving and browser checks](../engineering/testing.md) with synthetic transport and disposable PostgreSQL/Redis. Compare calls and latency with identical workloads. Block rollout on missing identities, starvation, permission regressions or premature retries.
2. After separate deployment approval, follow the [production upgrade procedure](../engineering/production-deployment.md) with a coordinated backup. Apply additive migrations in order. Collect a baseline first, then enable scheduling changes for one connection before enabling manual checks. Measure natural traffic over comparable 24-hour windows and report sample sizes. Use an authorized controlled mailbox for end-to-end timings if available.
3. Expand only if delays improve without increased throttling, growing backlog or stalled history. If results regress, disable manual checks and the priority path independently, retain durable work and cooldowns, and resume the compatible scheduler. Never reset production data.

The [verification record](../engineering/testing.md#hostinger-receiving-latency) distinguishes synthetic measurements from production evidence. An unchanged v0.1.1 replay and a pre-change development replay both stopped on database deadlocks. The new worker serializes source writes before locking jobs. There is no completed baseline for a speedup claim.

Step timings and persisted timestamps support aggregate investigation. The opaque check scope and revisions correlate a browser request with work. There is no per-message trace across Hostinger callbacks, browser rendering and provider availability. The exact upstream delay remains unknown. The [production verification](../engineering/testing.md#020-production-rollout) covers a manual check, an incoming callback and recovery from provider throttling. No test message was sent. A longer traffic comparison and the scope of upstream limits remain unverified.

Related notes include [Hostinger performance](hostinger-performance.md), [synchronization](mail-synchronization.md), [mail reliability](mail-reliability-plan.md) and the [platform index](index.md).
