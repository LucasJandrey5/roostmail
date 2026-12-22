---
title: HTTP API
type: subject
status: implemented
tags:
  - architecture
---

# HTTP API

## Purpose

Define the Go/Next.js contract independently of the email provider. The current contract includes health, authentication/user management, and protected inbox operations.

## Implemented endpoints

| Method and path | Behavior |
| --- | --- |
| `GET /api/v1/health/live` | Returns 200 if the API process responds, independently of dependency availability. |
| `GET /api/v1/health/ready` | Returns 200 when PostgreSQL, Redis, and a recent worker heartbeat are available; otherwise 503 with individual check states. |
| `GET /api/v1/auth/context` | Initialization state, current user or null, and session-bound CSRF token. |
| `GET /api/v1/setup/status`, `POST /api/v1/setup/administrator` | Check initialization or create the first administrator exactly once. |
| `POST /api/v1/auth/login`, `POST /api/v1/auth/logout` | Authenticate with audited outcomes or revoke the session. |
| `GET /api/v1/auth/me`, `POST /api/v1/auth/change-password` | Read identity or change credentials and revoke prior sessions. |
| `GET/PUT /api/v1/auth/preferences` | Read/save the session owner's regional format; PUT requires Origin/CSRF and accepts only `en-US` or `pt-BR`. See [message-list dates](../features/mail-list-dates.md). |
| `POST /api/v1/auth/invitation`, `POST /api/v1/auth/accept-invitation` | Inspect or atomically consume a member invitation. |
| `POST /api/v1/auth/reset-password` | Consume an operator-issued recovery link. |
| `GET /api/v1/admin/users`, `PATCH /api/v1/admin/users/{id}` | Administrator-only listing and member activation/deactivation. |
| `GET/POST /api/v1/admin/invitations`, `DELETE /api/v1/admin/invitations/{id}` | Administrator-only invitation listing, creation/reissue, and revocation. |
| `GET /api/v1/admin/login-attempts` | Administrator-only audit paging, 50 records per id cursor. |
| `GET/PUT /api/v1/admin/notification-sender` | Read or configure the sign-in notice sender using a saved sending connection; updates require current-password proof. |

JSON responses and private image/original streams use `Cache-Control: no-store`. Dependency errors and credentials are not returned. Unknown paths return a JSON 404. Account endpoints are supplied by authentication. [Inbox endpoints](../features/inbox-access.md) support configuration/access; [connection endpoints](provider-connections.md) manage neutral saved credentials and the preserved notice catalog. The [mail contract](../features/mail-api.md) exposes local status, reading and search. [Hostinger discovery/history/receiving/sending](../platform/hostinger-integration.md) and [authorized original attachment downloads](../platform/attachment-storage.md) are implemented. Shared folder mutation remains planned.

## Private composition drafts

The draft contract, introduced in OpenAPI 0.14.0, includes [mail-drafts.yaml](../../api/mail-drafts.yaml): owner-scoped GET list/detail, revision/mutation PUT, revision DELETE and atomic saved-revision POST send. All endpoints enforce current active-inbox/send permission, including reads; mutation CSRF/Origin/MFA and no-store behavior are unchanged. The draft PUT envelope is bounded to 512 KiB with stricter UTF-8 byte limits per field. `can_manage_drafts` does not depend on provider readiness. [Private drafts](../features/mail-drafts.md) owns concurrency, paging, quotas and send recovery.

## Implementation locations

- [OpenAPI contract](../../api/openapi.yaml)
- [Go router](../../backend/internal/app/api.go)
- [Readiness handler](../../backend/internal/platform/health/health.go)
- [Account handlers](../../backend/internal/auth/handler.go)
- [Frontend account client](../../frontend/src/lib/api/auth.ts)
- [Frontend health client](../../frontend/src/lib/api/health.ts)
- [Generated client types](../../frontend/src/lib/api/schema.d.ts)

Run `pnpm --dir frontend generate:api` after changing the contract and commit the resulting generated type file. Go response types are currently handwritten and must remain consistent with the contract.

## Localizable error metadata

The Error schema preserves `code`, safe English `message`, and legacy `fields`, with optional structured `field_errors` containing a stable code and bounded integer parameters for each invalid field. Account and inbox validation provide this metadata; the frontend translates it into the selected language. Unknown codes receive a localized generic fallback rather than raw server text. See [internationalization](internationalization.md). Regenerate the client types when changing the schema.

## Authentication controls

[Authentication](../platform/authentication.md) owns cookie settings, one-time initialization, CSRF binding, exact Origin/JSON requirements for mutations, generic login errors, revocation, and throttling. No public signup or emailed recovery exists. [TOTP](../platform/totp.md) provides status, enrollment/confirmation, verification, recovery-code regeneration, optional disabling, and the administrator requirement endpoint. Restricted sessions can use only context, factor lifecycle as authorized, and logout; ordinary application endpoints reject incomplete factors. The root OpenAPI document defines account request/response shapes.

## Application mail endpoints

Inbox operations enforce the current user, administrator role or membership in Go, with UUID cursor pagination and safe errors. Cookie-authenticated inbox mutations reuse authentication CSRF/origin checks. The [inbox OpenAPI fragment](../../api/inboxes.yaml) is included from the root contract; generated types cover both files. The Hostinger callback is separately registered with its own bearer-secret authentication and durable mailbox wake-up boundary.

[Local mail](../features/mail-api.md) uses PostgreSQL, signed resource/user-bound cursors, committed message snapshots and versioned personal-read mutations. Status separates connection credentials, history, receiving and sending; no completed import implies delivery readiness. Inactive/revoked/foreign resources fail closed. The old history, sync and webhook routes and unimplemented shared-folder contract were removed from Go/OpenAPI/generated types.

## Verification

The browser consumes the real readiness response through the Next.js rewrite. Unit tests and real service outage checks verify readiness failure behavior. Account unit/integration and isolated browser journeys verify authentication/session/CSRF behavior against the same-origin API. See [service health](../platform/service-health.md) and [testing](../engineering/testing.md).

## Connection administration contract

[api/providers.yaml](../../api/providers.yaml) supplies GET/POST `/api/v1/admin/connections`, PATCH `/{cid}`, POST `/{cid}/check`, POST `/{cid}/disconnect`, GET `/{cid}/sender-domains` and GET `/api/v1/admin/providers`. All use live administrator/MFA protection and no-store responses. Mutations require CSRF/Origin; key replacement and disconnect also require current-password proof. Hostinger validates its Mail API token and enables independent automatic discovery/history/receiving/sending; Resend credentials remain notice-only. `GET /api/v1/admin/connections/{cid}/hostinger` reports safe discovery conflicts and independent mailbox stages.

`sender-domains` performs a bounded read-only refresh of Resend sending-domain metadata for notices; it never discovers or creates mailboxes. [The connection foundation](provider-connections.md) owns provider-neutral mapping/storage and the current/planned boundary.

[api/notification-sender.yaml](../../api/notification-sender.yaml) retains GET/PUT notice settings. PUT requires administrator authority, MFA, CSRF/Origin, an explicit enabled flag, current-password proof and the current settings version. Enabling checks the exact Hostinger mailbox (`source_id`) or Resend domain (`domain_id` plus `local_part`) through the chosen saved key; responses expose no key. GET `/api/v1/admin/connections/{cid}/notification-mailboxes` lists eligible active local Hostinger sender identities in 100-item source-UUID pages, protected by the same administrator/MFA boundary. [Sign-in notices](../platform/sign-in-notifications.md) retain their durable outbox.

## Hostinger outgoing and callback contracts

[Mail API](../features/mail-api.md) adds POST `/{inbox}/outgoing` (202 durable immutable intent) and GET `/{inbox}/outgoing/{outgoing_id}` (submitter-only minimal outcome with current inbox access). CSRF/Origin and Go inbox send authority protect submissions; dispatch rechecks live authority and generations. Timeout/crash ambiguity is terminal uncertainty, without blind retry.

`POST /api/v1/webhooks/hostinger/{source_id}/{ownership_id}` is public to the provider with per-source bearer authentication instead of session/CSRF. It accepts bounded opaque JSON and commits reconciliation work before 204; it does not trust payload fields, IDs, content or URLs. [Hostinger](../platform/hostinger-integration.md) owns the exact official contract, encryption, setup and live-validation boundary.

## Live local mail hints

OpenAPI 0.9.0 adds cookie-authenticated `GET /api/v1/inboxes/{id}/mail-events` with `text/event-stream`. [Live mail updates](../features/mail-live-updates.md) owns dirty/unavailable frames, live session/TOTP/inbox checks, deadlines/heartbeat, bounds and polling recovery. This route uses the original request lifetime after bounded initial authentication; ordinary API timeouts and CSRF rules are preserved. It is a local API hint stream, independent of the provider webhook endpoint.

## Manual Inbox check

[`POST /api/v1/inboxes/{id}/mail-refresh`](../../api/mail.yaml) takes no input fields. The [handler](../../backend/internal/mail/handler.go) requires a session and CSRF. The [service](../../backend/internal/mail/refresh.go) locks current read authority, including assigned read-only members, and checks active Inbox, available Hostinger mailbox, connected credentials, feature flags and matching source and connection generations. Unassigned access is concealed with 404. An ineligible source returns 409. Requests for new work are limited to one per user every three seconds and one per mailbox every ten seconds. A rejected repeat returns 429 and `Retry-After: 10`.

A 202 response identifies queued or shared work. A click can request one follow-up after a listing starts. New work wakes the [receiving worker](../platform/mail-receiving.md#priority-inbox-checks) on commit. The authorized `mail-status` response includes `hostinger.inbox_check` only while eligible. Compare decimal revision strings numerically, within the same opaque scope. A check has finished when `checked_at` exists and `completed` covers the accepted revision. The states are `queued`, `checking`, `delayed`, `failed` and `idle`. The last check timestamp and retry deadline may be null. Completion covers the recent Inbox listing and capture work. Conversion and full reconciliation have separate status.

## Personal inbox navigation

[Personal inbox navigation](../features/inbox-navigation-preferences.md) adds `PUT /api/v1/inboxes/navigation` for the session owner's ordered inbox/color snapshot. Existing list responses include personal colors and apply positions before the UUID cursor tie-breaker. Unknown/inaccessible boxes abort the save. Current session, MFA, CSRF and Origin rules apply.

## Connection-owned inbox creation

`POST /api/v1/admin/inboxes` requires `connection_id` alongside name/address. The administrator must select an existing connected Hostinger or Resend connection with stored credentials; malformed/missing selections return structured 400 validation errors, and unavailable/unknown selections return 400 `inbox_connection`. The service locks live administrator/connection authority through commit. Inbox responses include the owning `connection_id`, omitted for legacy unbound inboxes. `PATCH` rejects connection changes. No remote provisioning or sending-readiness claim is made. [Inbox access](../features/inbox-access.md#connection-owned-creation) owns scope and migration behavior; [OpenAPI](../../api/inboxes.yaml) and generated frontend types carry the contract.

## Hostinger history activity

Administrator connection summaries and authorized inbox status include a nested `progress` object with independent phase/coverage, stored-message and active-exception counts, progress/check/retry timestamps and safe previous error/HTTP status. [History recovery](../platform/hostinger-history.md) defines the shared projection and semantics. Existing administrator/per-inbox authorization, private caching policy and credential exclusion remain; no manual retry or provider operation endpoint is added.

## Hostinger manual mailbox discovery

A successful administrator `POST /api/v1/admin/connections/{cid}/check` for Hostinger now queues immediate authoritative mailbox discovery and wakes the worker after commit; its 204 response means validation and scheduling succeeded, not that discovery finished. Validation failures schedule no new discovery. Other providers keep credential-check behavior. The existing generation and live administrator checks, session/MFA and CSRF/origin protection apply. `GET /api/v1/admin/connections/{cid}/hostinger` adds `discovery_state` (`pending/running/complete/failed/paused`) and safe `discovery_error`; the dedicated [mailbox setup page](../../frontend/src/features/providers/hostinger-mailbox-setup.tsx) polls these fields to distinguish queued work from results. Job requests coalesce without replacing an active lease. No remote-provisioning endpoint is added. See [Hostinger integration](../platform/hostinger-integration.md#mailbox-creation-in-hostinger).
