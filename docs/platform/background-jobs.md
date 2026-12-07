---
title: Background Jobs
type: subject
status: implemented
tags: [platform, jobs]
---

# Background Jobs

## Running work

[The worker](../../backend/internal/app/worker.go) runs independent local search indexing, [sign-in notice delivery](sign-in-notifications.md), [Hostinger mail](hostinger-integration.md) and a five-second PostgreSQL heartbeat. Search and notices retain their durable queues and authority. Notices use the explicitly selected connection: Resend keeps idempotent retries, while Hostinger commits a dispatch marker before its single remote attempt and never replays an uncertain result.

Hostinger uses persistent PostgreSQL discovery/webhook/history/receiving/content jobs and the immutable `mail_outgoing` intent table. Claims expire safely; read work resumes from saved pages/items. Expired outgoing dispatches become uncertain and are never automatically retried. Discovery, receiving, history and sending have separate capacity and bounded remote requests; full history never holds a connection dispatch lease. Redis coordinates the per-token budget and `Retry-After` cooldown, with three foreground starts per history start when both classes wait and idle capacity shared. History uses 100-entry pages, at most two raw fetches per claim and per-item durable checkpoints, without artificial per-step waits. Committed callback notifications wake idle lanes through a single PostgreSQL listener; one-second job polling recovers lost hints. See [the adapter](hostinger-integration.md#durable-work-identity-and-progress) for exact intervals, concurrency limits, identity and progress semantics.

Starting with no saved Hostinger connection schedules no mail reads/subscriptions. Saving a Hostinger token explicitly enables automatic discovery, owned callback management and history/receiving. Sending always requires an authorized intent. No DNS edits or legacy migration/provisioning work runs.

## Decorative sender icons

[Sender avatars](../features/sender-avatars.md) add an independent worker lane for recoverable Redis cache misses. The queue deduplicates at most 512 domains, leases each for 30 seconds and processes one lookup at a time per worker. Each lookup is bounded to ten seconds and eight HTTPS requests including at most two same-domain redirect hops per candidate, independently of provider quotas and heartbeat/search/notice processing. Positive/negative cache expiry and eviction permit refetch without changing stored messages. No avatar work runs until an authorized reader requests an eligible sender image. No migration or extra deployment service is needed.

## Verification evidence

[Hostinger integration verification](../engineering/testing.md#hostinger-integration-verification) records disposable-schema lifecycle/restart/concurrency/uncertainty checks. [Foundation verification](../engineering/testing.md#connection-foundation-verification) remains historical evidence for the preserved notice/search queues. Live Hostinger latency, quota behavior and external ingress remain unverified.

## Attachment original recovery and cleanup

The existing [preview recovery lane](../features/attachment-previews.md) now coalesces [original-file download preparation](attachment-storage.md) per message, with interactive priority, digest/occurrence checks, generation/lease fencing and explicit bounded transient retry. The worker stores new originals during ingestion and stages recovered files outside finalization transactions. A separate hourly, two-minute bounded cleanup pass processes durable deleted/replaced keys and old unreferenced temporary/blob files, with a 24-hour grace and current-reference checks. Neither lane modifies message reading or body snapshots.

## History content recovery

[History recovery](hostinger-history.md) separates completed partial verification from full coverage. A single independent `content` claim processes one due exception per step using the history budget. Deterministic failures back off from one minute to 24 hours; re-observation does not restart that backoff. Raw-digest/parser-version evidence allows skipping repeated local parsing/ingestion, with missing attachment/body recovery preserved. Per-item cursor/progress updates remain durable. Migration 27 adds error generations/retry metadata, occurrence parser version, progress diagnostics and a shared status view; no reset or new service is required.

## Resumable receiving follow-up

[UID-range receiving](mail-receiving.md) now follows the recent ten-entry probe with a durable scan of unseen arrivals. Freshness, catch-up, observation/conversion exceptions and private-file capacity are separate facts; a successful recent probe does not imply an empty backlog. Existing history reconciliation, callback fallback, authority and request-budget limits remain required.
