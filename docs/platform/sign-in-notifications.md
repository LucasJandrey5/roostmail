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

The worker claims due notices with `FOR UPDATE SKIP LOCKED`, a random lease token, a 90-second lease, and at most six attempts. It acquires the selected connection's existing mail lease, decrypts its saved key in worker memory, and renders/persists the complete email and connection generation before dispatch. Retries retain the same payload and `login-notice/<notice-id>` key. A settings-version mismatch or a changed generation for an already frozen payload cancels the notice; it never follows a different sender or connection. Stale workers cannot finalize another lease. Calls use the existing fixed-origin Resend adapter, bounded responses, five-second HTTP timeout, installation-wide Redis rate budget, and provider cooldown handling. A notification operation has a 15-second context; heartbeat persistence remains independent.

Network errors, 429, 5xx, and a concurrent idempotent request retry with exponential delays starting at 30 seconds and honoring `Retry-After`. Other 4xx failures are terminal. Abandoned sixth-attempt leases fail without another send. Notices older than 23 hours expire before dispatch to stay within Resend's 24-hour deduplication window. Disabled accounts are cancelled at claim time. A disabled/replaced sender cancels prior unsent intents. Temporarily unavailable credentials, an unready domain, or a busy connection postpones work without consuming a provider-send attempt, bounded by the same 23-hour expiry. New notices while disabled are cancelled immediately and are not replayed when enabled.

States are `queued`, `running`, `sent`, `failed`, `expired`, and `cancelled`. `sent` means Resend accepted the request; delivery to a recipient mailbox is not verified. Terminal failures emit only a notice ID and safe error code. Outbox status is operator-visible in PostgreSQL. The administrator panel exposes sender configuration and cached readiness, rather than individual delivery-job management. Metadata and payload have no automatic retention purge in this version, matching the unresolved authentication-audit retention policy. Application and database operators must protect this account metadata.

## Administrator configuration

The owner clarified on 2026-12-03 that the sender must use a Resend connection already saved in the application. This supersedes the earlier separate environment-key configuration. `AUTH_NOTIFICATION_FROM`, `AUTH_NOTIFICATION_RESEND_API_KEY`, and `AUTH_NOTIFICATION_RESEND_KEY_FILE` are retired and have no fallback behavior.

Under **Your account → Sign-in notices**, an administrator chooses a saved connected account, an active verified sending domain belonging to it, and the address name before `@`. The full address is previewed before review/current-password confirmation. The display name is RoostMail. Saving defines a sending address; it does not create a native Inbox, mailbox, domain, or DNS resource. No second API key is entered or copied. A separate action disables notices, with current-password confirmation. Members cannot view or change the configuration.

[Migration 00011](../../backend/db/migrations/00011_notification_sender.sql) creates one `notification_sender_settings` row, disabled initially, and adds sender-version/connection-generation metadata to the outbox. It cancels older unbound unsent notices rather than routing them through a new key. The composite sender-domain/connection foreign key enforces ownership. The `resend_sender_domains` catalog is refreshed explicitly through `/api/v1/admin/connections/{cid}/sender-domains`, using bounded read-only calls. It never binds or provisions mailboxes. No credential is duplicated into settings, outbox payloads, public responses, or audit. The existing provider master key remains the deployment requirement.

`GET /api/v1/admin/notification-sender` returns saved fields, version, and locally cached readiness. `PUT` requires administrator authority, full MFA assurance, CSRF, an explicit enabled flag, and current-password proof. Enabled updates normalize/validate the local part, reject mismatched/suspended domains, and retrieve the exact remote domain using the selected connection's key to verify sending. The final transaction rechecks administrator activity, connection generation, domain identity, and configuration version, updates the cached domain snapshot, records provider audit, and cancels older unsent intents. A version conflict requires reloading saved settings before retrying.

Before dispatch the worker rechecks the saved version, domain lifecycle/cached sending readiness, usable credential, and any frozen generation. It uses its own short connection notice-dispatch lease; key replacement, disconnect, and sender changes cannot proceed during an active dispatch. The lease is released with its token, so stale release cannot clear a newer owner. No alternate connection is selected on failure. Cached readiness is advisory; Resend still authoritatively accepts or rejects sending.

The interface preserves the existing neutral settings panels and concise copy. Native selects, associated labels, address preview, focused validation, retry, save/cancel, cleared confirmation credentials, and focus restoration are implemented in English/Brazilian Portuguese. Missing connections link to Connections; unavailable saved connections require a new explicit selection. No domain without cached sending verification is selectable. The backend repeats authoritative checks independently of these controls.

Apply migrations before starting the updated API/worker. Default installations and disposable browser installations have notices disabled until an administrator configures the sender. Backend tests use disposable schemas and synthetic provider transports; browser tests intercept APIs. No real credential, provider resource, or email send is needed. See [local development](../engineering/local-development.md).

This feature implements only authentication notices. Workspace outgoing messages, password-reset email delivery, invitation sending, device recognition, individual notification preferences, delivery webhooks, and mailbox-delivery monitoring remain separate work.

## Foundation preservation

The 2026-12-04 [connection cleanup](../architecture/provider-connections.md) preserves this feature while removing provider mailbox operations and old shared queue dependencies. Only saved Resend credentials can configure a sender. Domains are isolated to the notice catalog; Hostinger mailbox integration has no dependency on them. Current credential administration shares `/settings` with inboxes; legacy `/settings/connections` links redirect there, and credential replacement checks continued visibility/sending readiness of the selected notice domain. The development reset restores notices to disabled. [Foundation verification](../engineering/testing.md#connection-foundation-verification) records current checks.

## Implementation and verification

- [Session/audit/outbox transaction](../../backend/internal/auth/store.go), [MFA completion](../../backend/internal/auth/totp_store.go), and [locale selection](../../backend/internal/auth/security.go).
- [Notification worker](../../backend/internal/notifications/queue.go), [message rendering](../../backend/internal/notifications/message.go), [Resend send adapter](../../backend/internal/integrations/resend/send.go), and [worker wiring](../../backend/internal/app/worker.go).
- [Saved sender validation and credential leases](../../backend/internal/providers/notification_sender.go), [administrator HTTP handler](../../backend/internal/providers/handler.go), [contract](../../api/notification-sender.yaml), and [account panel](../../frontend/src/features/auth/notification-settings.tsx).
- [Authentication/delivery integration tests](../../backend/internal/auth/notifications_integration_test.go), [message tests](../../backend/internal/notifications/message_test.go), [adapter tests](../../backend/internal/integrations/resend/send_test.go), [sender/lease integration tests](../../backend/internal/providers/notification_sender_test.go), and [browser cases](../../frontend/e2e/notification-sender.spec.ts).

Executed checks and remaining validation limits are recorded in [testing](../engineering/testing.md). No real API credential, recipient, or provider send is required by the automated tests.

## Sources

- [Resend sending contract](https://resend.com/docs/api-reference/emails/send-email) and [idempotency keys](https://resend.com/docs/dashboard/emails/idempotency-keys), checked on 2026-12-03.
- [OWASP session management](https://cheatsheetseries.owasp.org/cheatsheets/Session_Management_Cheat_Sheet.html#simultaneous-session-logons).
