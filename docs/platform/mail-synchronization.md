---
title: Mail Synchronization
type: subject
status: implemented
tags: [platform, email, providers]
---

# Mail Synchronization

## Accepted behavior and implemented boundary

The [independent-provider decision](../decisions/provider-independent-connections.md) requires history, ongoing receiving and sending for each connection, with separate status. The old native Resend scheduler, queues, webhook endpoint and IMAP/Hostinger migration workers have been removed. The [common mapping/ingestion/status foundation](../architecture/provider-connections.md), local reading/search and sign-in notice outbox remain. [Hostinger](hostinger-integration.md) now adds independent persistent receiving/history/sending and automatic callbacks with polling fallback; bounded live read-only Mail API measurements exist; end-to-end callback/send/receive validation remains pending.

[Priority Inbox checks](mail-receiving.md#priority-inbox-checks) handle Hostinger callback hints independently of scheduled all-folder probes. They preserve receiving and history checkpoints and respect generation-specific retry deadlines.

## Required coordination for the first adapter

After validated automatic discovery, establish ongoing receiving without waiting for history completion. Persist history checkpoints and incoming-event work independently; schedule bounded history pages with a reserved incoming processing lane and a provider-specific request budget. An entire import must never own the connection dispatch lock. Provider calls occur outside database transactions; use the common generation-fenced `Ingest` transaction for both lanes. History/event overlap deduplicates by source and stable remote message identity.

Acknowledge incoming callbacks only after authentication, connection/mailbox association and durable pending work commit. A provider without a documented event schema can supply an opaque wake-up hint; do not invent an event identity. Fetch authoritative message content separately. Duplicate, late or reordered callbacks must be safe. Resume history after restart and reconcile event gaps after downtime. Locally retained content and shared inbox read state survive provider failure/deletion/disconnect. Do not equate an enumerated snapshot with uninterrupted receiving or sending readiness.

Hostinger now implements separate jobs/checkpoints, encrypted callback storage and outgoing intents. Resend full mail work remains future scope. Outgoing dispatch must recheck inbox send authority, use provider-specific idempotency when available and expose uncertain acceptance instead of blind resend.

## Official incoming mechanisms, checked 2026-12-04

| Provider | Official mechanism | Latency and verification limits |
| --- | --- | --- |
| Resend | Native Inbox callbacks include `inbox.email.received` and `inbox.email.sent`; verify raw-body Svix headers. Domain-level `email.received` is a different resource path and must not be confused with native Inbox identity. | Prefer callbacks plus reconciliation. The inspected docs give no guaranteed receipt-to-local-storage latency. Network, ingestion backlog and body retrieval add delay. Failed deliveries retry with increasing delays from seconds to hours; repeatedly failing endpoints can be disabled. |
| Hostinger Mail API | Per-mailbox HTTPS callbacks; OpenAPI 1.4.0 lists `message.received`. Tokens can have separate mailbox/action/webhook permissions. The create schema requires a public domain, not localhost/IP/internal hosts. | The inspected docs/specification give no fixed delivery-latency SLA or retry schedule. Repeated failures can pause callbacks. Only incoming-message events are enumerated; no complete sent/move/delete stream is documented. |

For Hostinger, the overview mentions signatures while the exact create/secret schemas describe `Authorization: Bearer <secret>` on deliveries. The exact OpenAPI contract and official CLI agree on bearer delivery, which the receiver implements. The undocumented JSON body is an opaque hint, so no event fields or signature headers are guessed. The URL and encrypted per-source secret establish association; live headers/body still need observation. Resend's Svix verifier is not reused.

Hostinger is the selected first adapter. The [Hostinger implementation](hostinger-integration.md) includes automatic subscription setup/recovery, mailbox discovery, history identity/pagination validation and outgoing acceptance/uncertainty requirements. The current official Mail API token belongs to one email order and differs from a general hosting API token; discover only what its authenticated account response permits.

The loopback-only development deployment cannot receive provider callbacks directly. An explicitly configured reachable HTTPS deployment or development tunnel is a prerequisite. No tunnel or remote callback was created in this task. Without a reachable receiver, automatic polling waits 60 seconds between recent-folder passes. Full reconciliation repeats 15 minutes after stable coverage. Message arrival timing within the interval, processing time, downtime, rate limiting and queue backlog affect freshness without a fixed upper bound. The interface reports configured interval and last successful scan, independently of history/sending. Browser updates are a separate [authorized SSE channel](../features/mail-live-updates.md) after local commit, with 15-second visible/unpaged refresh as recovery; reader/search/continuation snapshots remain stable. The shared request budget prioritizes foreground receiving while retaining history capacity; [performance implementation](hostinger-performance.md) documents larger pages, bounded downloads, wake-ups and preserved verification.

## Official sources and verification

[Resend's own Inbox guidance](https://github.com/resend/resend-skills/blob/main/skills/agent-email-inbox/references/webhook-setup.md) documents the native event subscription. [Signature verification](https://resend.com/docs/webhooks/verify-webhooks-requests) requires the original request bytes. [Retries and replays](https://resend.com/docs/webhooks/retries-and-replays) documents failure backoff and endpoint disablement.

[Hostinger Agentic Mail](https://docs.hostinger.com/emails/agentic-mail) documents HTTPS callbacks, token scope and repeated-failure pausing. [Webhook creation](https://docs.hostinger.com/emails/mail-api/webhooks/create-webhook) points to the [live official OpenAPI](https://api.mail.hostinger.com/openapi/openapi.json). Its 1.4.0 `V1.Webhooks.CreateRequest`/`WebhookWithSecret` schemas were fetched read-only and inspected for the event enum, public HTTPS requirement and bearer-secret authentication. No live account, webhook or delivery was tested.

## Resumable receiving follow-up

[UID-range receiving](mail-receiving.md) now follows the recent ten-entry probe with a durable scan of unseen arrivals. Freshness, catch-up, observation/conversion exceptions and private-file capacity are separate facts; a successful recent probe does not imply an empty backlog. Existing history reconciliation, callback fallback, authority and request-budget limits remain required.
