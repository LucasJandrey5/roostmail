---
title: Live Mail Updates
type: subject
status: implemented
tags: [features, mail, realtime, authorization]
---

# Live Mail Updates

## Behavior

An authorized browser subscribes to `GET /api/v1/inboxes/{id}/mail-events` for the active inbox. The same-origin cookie-authenticated SSE stream sends only `dirty` hints with empty JSON data. A hint refreshes local status and the visible first conversation page; it never contains mail, counts, mailbox identifiers or provider credentials. Search, continuation pages and an open reader retain their snapshots. In Rows, returning to an unpaged list applies a pending hint. Side by side refreshes its visible first list page even with a reader open, without remounting or refetching that reader. Shared inbox reading still requires the normal explicit-message/versioned mutation.

A [manual check](../architecture/http-api.md#manual-inbox-check) also emits a dirty hint after completion, including an empty listing. Only explicit folder Refresh can request remote work from Mail. The [check hook](../../frontend/src/features/mail/use-inbox-check.ts) announces progress, last check and known retry times in the active locale. A successful check reloads the page and reports pending conversion separately. While visible and pending, it requests local status every 1.5 seconds or every five seconds during provider delays. After 90 seconds it returns to ordinary recovery. Scope changes invalidate the result. Navigation aborts outstanding requests, and access loss clears the workspace.

Hidden tabs close their stream and reconnect when visible. Inbox changes and unmounts close the preceding stream. Network errors recheck through the normal API, with periodic 15-second visible status/list refresh retained as recovery. A blocked or disconnected stream therefore does not disable mail. SSE accelerates **local storage to browser**; Hostinger still needs public HTTPS callbacks for provider push and uses 60-second polling otherwise. Neither mode establishes a guaranteed end-to-end delivery time.

## Commit and connection boundary

[Canonical ingestion](../../backend/internal/mail/ingest.go) emits `pg_notify('roostmail_mail_changed', inbox_id)` inside the transaction only when its local list revision changes. Rollbacks emit nothing; duplicate ingestion with no list change emits nothing. [One listener per API process](../../backend/internal/platform/signals/postgres.go) fans out through a [bounded in-memory hub](../../backend/internal/mail/changes.go), not one database connection per browser. Each subscriber has a one-slot coalescing channel. A reconnecting database listener requests refresh for all its subscribers.

PostgreSQL notifications are best-effort hints, not a durable event log. Local tables remain authoritative; reconnect sends an initial dirty hint and periodic refresh recovers lost notifications. No schema change or migration is required. The API pool reserves one of its ten connections for LISTEN; the worker independently reserves one for callback wake-ups. Listener cancellation closes that connection before releasing it to the pool.

## Authorization and bounds

[Stream authentication](../../backend/internal/auth/feature.go) performs the existing bounded session/MFA checks initially. [The event handler](../../backend/internal/mail/events.go) rechecks current session activity, expiry/revocation, current TOTP policy and live inbox read authority before each dirty event and every five seconds. A failed recheck emits content-free `unavailable` and closes the stream; the browser clears the private inbox region. Initial anonymous/incomplete-MFA/foreign-inbox requests are rejected by the normal API boundary. Read-only members can subscribe to assigned active boxes; administrators retain their existing stored-mail access policy.

Hints coalesce at 500 ms. Heartbeat comments are written every five seconds; each write has a five-second deadline, overriding the ordinary ten-second server write timeout only for this stream. Streams have a 45-second lifetime and request a three-second reconnect delay, with no replay cursor or `Last-Event-ID` guarantee. Capacity is eight simultaneous streams per user and 256 per API process; saturation returns 503 and retains browser polling. Refresh fetches are serialized per resource/version, coalescing a burst into one pending follow-up. Navigation/reload aborts obsolete refreshes.

Ingress must stream `text/event-stream`, preserve session cookies and avoid response buffering/cache. The API sets `Cache-Control: no-store` and `X-Accel-Buffering: no`; reverse proxies must honor the equivalent policy and permit heartbeat traffic. The ordinary Next.js `/api/v1/*` rewrite remains the same-origin route. A custom production proxy must be verified separately.

## Implementation and verification

- [API contract](../../api/mail.yaml), included by [OpenAPI](../../api/openapi.yaml), version 0.9.0.
- [Browser connection lifecycle](../../frontend/src/features/mail/use-mail-events.ts), [workspace integration](../../frontend/src/features/mail/mail-workspace.tsx), [serialized refresh](../../frontend/src/features/mail/use-resource.ts).
- [PostgreSQL/real HTTP stream tests](../../backend/internal/mail/events_test.go): committed ingestion, rollback and duplicate suppression, reconnect, read-only access, session/membership/inbox/MFA revocation, ordinary write/auth timeout independence, idle expiry detection, scoped coalescing and capacity.
- [Synthetic browser stream tests](../../frontend/e2e/mail-events.spec.ts): immediate list refresh, retained reader/search/continuation snapshots, inbox switch/revocation, burst follow-up, periodic recovery and visibility lifecycle. These use a controlled EventSource substitute; they do not prove live ingress streaming or Hostinger callbacks.

[Testing evidence](../engineering/testing.md) records executed commands and remaining live checks. [Hostinger performance](../platform/hostinger-performance.md) separates prior real read-only API samples from simulated latency and subsequent implementation results. Existing brand, layout, translation catalogs and provider outcome semantics remain unchanged.

## Shared reading hints

[Shared read/unread actions](shared-mail-reading.md) also advance the inbox read revision and publish the same transactional content-free dirty hint. Authorized visible lists and status counts requery the common marker; reader snapshots remain stable until reopening, explicit manual state refresh or a read-version conflict. Personal read revisions are no longer used.
