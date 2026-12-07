---
title: New Sign-in Notifications
type: subject
status: implemented
tags: [platform, authentication, email]
---

# New Sign-in Notifications

## Behavior

Each completed email/password sign-in records one audit-linked notification intent for the account's registered address. When the administrator has enabled a sender, the intent is queued; otherwise it is recorded as cancelled with `notification_disabled`. Enrolled accounts complete TOTP or a recovery code first; required first-time enrollment also completes the sign-in. Incorrect credentials, unfinished/rejected MFA, context refresh, logout, account setup, invitation acceptance, password recovery/change, optional factor enrollment, and factor-management session rotations do not create a new sign-in notice. This identifies a new authenticated session, not a previously unknown physical device.

The email includes completion time in UTC, a bounded advisory browser name, and the network address available to the authentication audit. Browser identity is self-reported. IP handling uses the existing trusted-proxy policy; local Next.js development reports the immediate proxy address. No geographic lookup or device fingerprint is performed. Unknown browser/address values use a localized unavailable label. Raw User-Agent text is not echoed into the message.

English is the default. The validated `roostmail-locale` browser cookie selects Brazilian Portuguese; a pending sign-in preserves that selection through MFA. The backend has embedded [English](../../backend/internal/notifications/messages/en.json) and [Brazilian Portuguese](../../backend/internal/notifications/messages/pt-BR.json) catalogs. Messages include plain text and escaped semantic HTML without images, tracking, attachments, or session/recovery credentials. The account's email is a destination, not a new verified-email claim.

## Transaction and delivery

[Migration 00010](../../backend/db/migrations/00010_login_notifications.sql) adds pending-sign-in/locale metadata to sessions and the `login_notifications` outbox. Authentication completion, success audit, and notice intent commit together; an enqueue failure rolls back authentication. The notice references its unique audit event and snapshots the registered recipient. Migration 00011 binds new intents to the saved sender version. No provider call occurs in the login request, so a delivery outage cannot block authentication.

The worker claims due notices with `FOR UPDATE SKIP LOCKED`, a random lease token, a 90-second lease, and at most six attempts. It acquires the selected connection's existing mail lease, decrypts its saved key in worker memory, and renders/persists the complete email and connection generation before dispatch. Retries retain the same payload and `login-notice/<notice-id>` key. A settings-version mismatch or a changed generation for an already frozen payload cancels the notice; it never follows a different sender or connection. Stale workers cannot finalize another lease. Dispatch uses the selected provider adapter and its fixed origin, bounded responses/timeouts and Redis request budget. Resend retains idempotent retries; Hostinger uses a durable single-attempt dispatch marker as described below. A notification operation has a 15-second context; heartbeat persistence remains independent.

For Resend, network errors, 429, 5xx, and a concurrent idempotent request retry with exponential delays starting at 30 seconds and honoring `Retry-After`. Other 4xx failures are terminal. Abandoned sixth-attempt leases fail without another send. Notices older than 23 hours expire before dispatch to stay within Resend's 24-hour deduplication window. Disabled accounts are cancelled at claim time. A disabled/replaced sender cancels prior unsent intents. Temporarily unavailable credentials, an unready domain, or a busy connection postpones work without consuming a provider-send attempt, bounded by the same 23-hour expiry. New notices while disabled are cancelled immediately and are not replayed when enabled.

States are `queued`, `running`, `sent`, `failed`, `expired`, and `cancelled`. `sent` means the selected provider accepted the request; delivery to a recipient mailbox is not verified. Terminal failures emit only a notice ID and safe error code. Outbox status is operator-visible in PostgreSQL. The administrator panel exposes sender configuration and cached readiness, rather than individual delivery-job management. Metadata and payload have no automatic retention purge in this version, matching the unresolved authentication-audit retention policy. Application and database operators must protect this account metadata.

## Administrator configuration

On 2026-12-07 the owner clarified that automatic system emails can use any supported connector with sending capability. This supersedes the Resend-only sender decision of 2026-12-03. The implemented automatic email remains the sign-in notice; this change does not add invitation or recovery delivery. `AUTH_NOTIFICATION_FROM`, `AUTH_NOTIFICATION_RESEND_API_KEY`, and `AUTH_NOTIFICATION_RESEND_KEY_FILE` remain retired without fallback behavior.

Under **Your account → Sign-in notices**, an administrator chooses a saved connected account. A Hostinger connection offers its existing active, accessible mailboxes with pending or ready sending. The full mailbox address is the sender; no arbitrary local part, domain or second key is entered. A Resend connection retains its verified sending-domain and address-name flow. Each connector must validate its own sender identity before it can be added; unknown or unimplemented senders are never treated as ready. The full address is previewed before current-password confirmation. A separate password-confirmed action disables notices. Members cannot read or change this installation setting.

[Migration 00028](../../backend/db/migrations/00028_notification_mailbox_sender.sql) extends the existing singleton with an optional source, mailbox-generation and address snapshot. A composite source/connection foreign key prevents cross-connection selection. Existing Resend settings and queued work are preserved. Saving a Hostinger sender verifies the exact remote resource/address using the selected saved key, then rechecks active administrator authority, connection generation, source generation, local address/activity and cached accessibility under transaction locks. It creates no provider resource, mailbox or domain. Credentials remain only in the connection's encrypted storage and worker memory.

`GET /api/v1/admin/connections/{cid}/notification-mailboxes` lists eligible local sender identities, at most 100 per page with a source UUID cursor. It requires administrator/MFA authority and makes no provider call. `GET /api/v1/admin/notification-sender` returns saved fields, version and locally cached readiness. `PUT` retains administrator/MFA, CSRF/Origin, explicit enabled flag, current-password proof and version checks. Hostinger uses `source_id`; Resend uses `domain_id` and `local_part`. The inputs are mutually exclusive. The existing `resend_sender_domains` catalog and `/sender-domains` endpoint remain isolated to Resend notices.

Before dispatch the worker rechecks settings version, connection state/credential, any frozen connection generation and the exact mailbox generation/address/activity/accessibility or Resend domain readiness. It holds the existing short connection dispatch lease; replacement, disconnect and sender changes cannot race that lease. Changing or disabling settings cancels older unsent intents. No alternate connection or sender is chosen on failure. Cached readiness is advisory; provider acceptance remains authoritative.

For Hostinger, `login_notifications.dispatch_started` is committed before the remote call. A send error or a reclaimed marked dispatch ends as `failed` with `notification_send_uncertain`, without another automatic send, even if the previous process crashed before recording its result. This favors avoiding duplicates over replaying a potentially unsent notice. Temporary local source unavailability still postpones work without consuming a send attempt, subject to the existing 23-hour expiry. Hostinger sends the same localized HTML/plain content from the managed mailbox; its mailbox identity controls the From display name. Resend retains the RoostMail display name, frozen payload and stable idempotency key. Both `sent` states mean acceptance, not verified recipient delivery.

The interface preserves existing neutral panels, native labeled selects, preview/review, focus restoration, password clearing, loading/error retry, cancellation and version-conflict recovery in English/Brazilian Portuguese. Changing connections clears the previous sender selection and pending catalog; stale catalog responses cannot replace the current connection's options. Empty mailbox lists explain how to check discovery and sending access. Backend checks remain authoritative.

Apply migrations before starting the updated API/worker. Default installations and disposable browser installations have notices disabled until an administrator configures the sender. Backend tests use disposable schemas and synthetic provider transports; browser tests intercept APIs. No real credential, provider resource, or email send is needed. See [local development](../engineering/local-development.md).

This feature implements only authentication notices. Workspace outgoing messages, password-reset email delivery, invitation sending, device recognition, individual notification preferences, delivery webhooks, and mailbox-delivery monitoring remain separate work.

## Foundation preservation

The 2026-12-04 [connection cleanup](../architecture/provider-connections.md) preserves this feature while removing provider mailbox operations and old shared queue dependencies. The original cleanup retained a Resend-only sender; migration 28 adds Hostinger mailbox senders. Domains remain isolated to the Resend notice catalog; Hostinger notices have no dependency on them. Current credential administration shares `/settings` with inboxes; legacy `/settings/connections` links redirect there, and credential replacement checks continued visibility/sending readiness of the selected notice domain. The development reset restores notices to disabled. [Foundation verification](../engineering/testing.md#connection-foundation-verification) records current checks.

## Implementation and verification

- [Session/audit/outbox transaction](../../backend/internal/auth/store.go), [MFA completion](../../backend/internal/auth/totp_store.go), and [locale selection](../../backend/internal/auth/security.go).
- [Notification worker](../../backend/internal/notifications/queue.go), [message rendering](../../backend/internal/notifications/message.go), [Resend send adapter](../../backend/internal/integrations/resend/send.go), and [worker wiring](../../backend/internal/app/worker.go).
- [Mailbox sender catalog and provider dispatch](../../backend/internal/providers/notification_mailboxes.go), [mailbox sender regression checks](../../backend/internal/providers/notification_mailboxes_test.go).
- [Saved sender validation and credential leases](../../backend/internal/providers/notification_sender.go), [administrator HTTP handler](../../backend/internal/providers/handler.go), [contract](../../api/notification-sender.yaml), and [account panel](../../frontend/src/features/auth/notification-settings.tsx).
- [Authentication/delivery integration tests](../../backend/internal/auth/notifications_integration_test.go), [message tests](../../backend/internal/notifications/message_test.go), [adapter tests](../../backend/internal/integrations/resend/send_test.go), [sender/lease integration tests](../../backend/internal/providers/notification_sender_test.go), and [browser cases](../../frontend/e2e/notification-sender.spec.ts).

Executed checks and remaining validation limits are recorded in [testing](../engineering/testing.md). No real API credential, recipient, or provider send is required by the automated tests.

## Sources

- [Resend sending contract](https://resend.com/docs/api-reference/emails/send-email) and [idempotency keys](https://resend.com/docs/dashboard/emails/idempotency-keys), checked on 2026-12-03.
- [Hostinger managed-mailbox sending contract](https://github.com/hostinger/mail-api-php-sdk/blob/main/docs/Api/SendApi.md), checked on 2026-12-07; the existing adapter does not establish remote idempotency, so notices do not retry uncertain sends.
- [OWASP session management](https://cheatsheetseries.owasp.org/cheatsheets/Session_Management_Cheat_Sheet.html#simultaneous-session-logons).
