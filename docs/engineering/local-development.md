---
title: Local Development
type: subject
status: implemented
tags:
  - engineering
---

# Local Development

## Purpose

Run the foundation locally without installing Go, PostgreSQL, or Redis on the host. Docker Compose owns those services and the Next.js development server.

## Start the application

Requirements: Docker with Compose and GNU Make. From the repository root:

```sh
make dev
```

Open [http://localhost:3100](http://localhost:3100). The command waits for the readiness check; first startup downloads dependencies and compiles the backend. Existing applications on other ports are left alone.

The first access asks for name, email, and password to create the administrator. Later access uses login. Administrators generate invitation links in Team; Login history shows the audit trail. Operational service checks are available at `/status`. The Language selector offers English (default) and Brazilian Portuguese before and after login, with a browser cookie retaining the explicit choice.

The authenticated home `/` opens [the responsive mail shell](../features/mail-navigation.md); `/?view=mail` remains compatible. It lists stored conversation summaries and shows independent connection/history/receiving/sending states. [The message reader](../features/mail-reader.md) opens chronological pages and marks only displayed inbound bodies read for everyone with inbox access. Inbox configuration lives at `/settings`, with selection at `/settings?inbox=<id>`; the gear opens configuration and the logo returns to messages.

The stack has a Go API, a mail/search/notification worker with an independent heartbeat, a one-shot migration command, Next.js, PostgreSQL, and Redis. Only the frontend is published, bound to `127.0.0.1`; browser API requests use the same origin. This development configuration is not a production deployment. Use [production deployment](production-deployment.md) for compiled images, HTTPS and persistent server operations.

## Configuration

Defaults work without an environment file. Copy [.env.example](../../.env.example) to a root `.env` only to override the port or container UID/GID. `APP_PORT=3200 make dev` selects another port. On Linux, set `LOCAL_UID` and `LOCAL_GID` to your user IDs if they differ from 1000 so Go cache files remain writable.

Service URLs and clearly local-only database credentials are in [compose.dev.yaml](../../deploy/compose.dev.yaml). PostgreSQL and Redis are not published to the host. The standalone [backend environment example](../../backend/.env.example) is for a separate host-based service setup, not for connecting to these unexposed Compose services.

Authentication requires an exact `APP_ORIGIN`. Compose sets `http://localhost:${APP_PORT:-3100}` and explicitly enables local HTTP cookies. Open the documented hostname; switching to another origin can reject mutations. Separate production configuration must use HTTPS, Secure cookies, and a verified proxy policy. `TRUSTED_PROXY_CIDRS` is empty in development, so audit/IP limits identify the immediate frontend connection rather than an unverified forwarded client address. See [authentication](../platform/authentication.md).

Go module/build caches live in ignored `.cache/` directories. PostgreSQL and Redis use named volumes. The frontend has separate named volumes for container dependencies and build output, keeping host checks independent from the Alpine development container. Fonts are bundled locally; no Google Fonts request is needed to build.

## Development database reset

The 2026-12-04 [connection foundation](../architecture/provider-connections.md) intentionally rewrites migration versions 5/8/11 and removes old migrations/flows. Old development databases are incompatible; ordinary `make migrate` does not upgrade them. The owner authorized discarding all development data.

```sh
make dev-reset
```

[The script](../../scripts/dev-reset.sh) fixes the Compose project/database to `roostmail`, stops API/worker/frontend, recreates PostgreSQL, clears only `roostmail:*` Redis keys, applies migrations twice and starts/waits for the stack. Accounts, sessions, settings, connections and imported mail are erased. Encryption-key volumes stay intact. Reopen the application and create a new first administrator. Do not use this command as a production upgrade.

For an already rebuilt or new installation, `make dev`/`make migrate` remain reproducible and incremental. Retained migration numbers are 1, 2, 3, 4, 5, 8, 10, 11 and 13, plus incremental Hostinger migration 14; the gaps are intentional.

## Authenticator encryption and recovery

Compose's one-shot `auth-key` service creates a persistent private TOTP key in the `auth_keys` volume, and application containers mount it read-only. Keep this volume when restarting; deleting it prevents decrypting existing authenticator seeds. Separate deployments must supply a persistent raw 32-byte `AUTH_TOTP_KEY_FILE` or base64 `AUTH_TOTP_ENCRYPTION_KEY`. Never copy keys into source or logs. See [TOTP](../platform/totp.md) for storage and recovery limits.

An administrator configures the team requirement under **Your account → Two-step verification → Team requirement**. The initial policy is optional. The administrator enrolls their own authenticator before making enrollment mandatory for everyone. If a user loses all factors and recovery codes, a trusted operator can run `docker compose -f deploy/compose.dev.yaml run --rm api go run ./cmd/reset-totp` after verifying ownership. It requires explicit `RESET`, revokes sessions, and preserves required policy.

## Useful commands

| Command | Purpose |
| --- | --- |
| `make dev` | Start services and wait for readiness. |
| `make dev-reset` | Destroy/recreate the fixed development database and application Redis namespace, apply migrations twice, and restart. |
| `make logs` | Follow the development logs. |
| `make restart-backend` | Rebuild API and worker after Go changes. |
| `make migrate` | Apply outstanding SQL migrations; rerunning is safe. |
| `make stop` | Stop the stack; retain data volumes. |
| `make test` | Run Go tests in the pinned Go container. |

Next.js reloads frontend edits. API and worker binaries are rebuilt when their containers start; Go hot reload is not configured.

## Host-side frontend checks

For the isolated stage-1 editor proof, production-server browser checks and optional library bundle benchmark, follow [composition validation](composer-validation.md#reproduction). Its route is disabled by default and does not send email or persist drafts. No database reset or Compose restart is required.

Use Node 24.22.1 or a compatible 24.x patch and pnpm 10.13.1:

```sh
pnpm --dir frontend install --frozen-lockfile
pnpm --dir frontend exec playwright install chromium
make check
make test-browser
```

Browser tests require `make dev` first. See [testing](testing.md) for the precise coverage and remaining gaps.

## Isolated account checks

Run `make test-integration` against the running local database/Redis for authentication tests in disposable database schemas and isolated Redis key prefixes. Run `make test-browser-auth` for a separate full Compose installation on port 3101 (`AUTH_TEST_PORT` overrides it). It verifies account journeys and removes only its own volumes; the development administrator remains yours to create. Browser checks require host dependencies and Chromium.

For an administrator who has lost their password, run `docker compose -f deploy/compose.dev.yaml run --rm api go run ./cmd/recover-account` interactively. Enter the account email and open the private, short-lived recovery link. This is an operator action with database access; no public reset-email delivery is implemented.

## Isolated inbox checks

Run `make test-inboxes` after installing the host frontend dependencies and Chromium. It creates and removes its own Compose project and volumes, using port 3127 by default (`INBOX_TEST_PORT` overrides it). It verifies database/HTTP inbox authorization and desktop/mobile journeys without modifying development accounts.

## Implementation and verification

Actual entry points: [Makefile](../../Makefile), [Compose configuration](../../deploy/compose.dev.yaml), [Go API](../../backend/cmd/api/main.go), [Go worker](../../backend/cmd/worker/main.go), and [Next.js page](../../frontend/src/app/page.tsx).

The rebuilt stack has been started locally and its migrations reapplied. Authentication, TOTP, inbox configuration/access, sign-in notices, local mail reading and search remain. [Foundation verification](testing.md#connection-foundation-verification) records checks. Production deployment and restore remain separate verification.

## Connections and sign-in notices

Development retains the persistent provider encryption key. `/settings/connections` supports saved Resend credentials for installation sign-in notices only. Configure the sender under **Your account → Sign-in notices** with a saved connected account: an existing sending mailbox for Hostinger, or a verified sending domain/address name for Resend. Both require current-password proof. Apply additive migration 28 before restarting the updated API/worker; no development reset is needed. Delivery is disabled initially. No additional key is requested. See [credential operations](../platform/provider-credentials.md) and [sign-in notices](../platform/sign-in-notifications.md).

Hostinger credential/mail integration is implemented; Resend mailbox discovery/history/receiving/sending remains pending. Saving a Hostinger connection enables automatic discovery, history/receiving and owned callbacks. No legacy import/remote-provisioning flow remains. [Synchronization requirements](../platform/mail-synchronization.md) record public HTTPS prerequisites and official event/latency limits. Startup without saved Hostinger credentials creates no provider work.

## Sender-avatar cache

The [sender-avatar worker](../features/sender-avatars.md) uses the existing Redis and worker services. Rebuild/restart API and worker after updating Go; no migration, new credentials or extra service is required for avatars. Opening an eligible sender queues a bounded HTTPS icon lookup; initial/failing requests keep initials. Redis stores recoverable images and negative results with expiry, separate from authoritative mail. Synthetic cache checks run with `MAIL_TEST_REDIS_URL` and isolated test prefixes. The home-page redirect discovery upgrade automatically requeues negative results from either earlier resolver version on the next authorized avatar request; no manual Redis flush or message reimport is required. Reopen the conversation or reload the visible list after restarting API/worker to trigger that lookup.

## Attachment preview migration

Apply additive migration 17 with `make migrate`, then rebuild/restart API and worker with `make restart-backend`. No reset, new service or storage credential is required. The reader's [compact image cards](../features/attachment-previews.md) use PNG derivatives in PostgreSQL. Existing metadata-only image attachments queue bounded Hostinger original retrieval when an authorized reader opens their message; this does not restart history, rewrite bodies or reset shared inbox reading. Unavailable originals keep metadata. The subsequent [original download extension](#private-original-attachment-downloads) adds private original files; CID resolution remains unavailable.

## PostgreSQL search migration

The baseline includes migration 00013. After the required foundation reset, apply subsequent search changes with `make migrate`. It installs `unaccent` and `pg_trgm` in `public`, creates the projection/queue/indexes, and enqueues existing history. The worker indexes locally without provider calls. The database role needs extension-install permission or operator-preinstalled extensions; rollback leaves shared extensions installed. Initial search coverage can lag browsing while the queue drains. Production ingress logs must omit/redact the mail-search query string; Next.js development logging excludes that route.

Incremental migration 16 requeues messages with MIME-encoded address metadata for readable-name indexing. Apply it with `make migrate` and restart the Go services after updating the code. No reset, provider refetch or metadata rewrite is required. Affected search results can lag until the local queue drains; unrelated messages are not reindexed.

## Shared inbox favorites

Apply incremental migration 15 with `make migrate` and restart the Go services after updating the code. Existing messages start unstarred; no reset or provider operation is required. See [favorites](../features/mail-favorites.md).

## Hostinger development

Apply outstanding migration 14 with `make migrate`; do not run another reset for this integration. Save a Mail API token under Connections to enable automatic discovery/receiving/history. Without public HTTPS, receiving uses automatic polling with its interval/freshness displayed. To test callbacks, configure `HOSTINGER_CALLBACK_ORIGIN` once in the root `.env` with a public HTTPS origin, route its `/api/v1/webhooks/hostinger/*` path to this installation, preserve Authorization and recreate API/worker to apply the environment. Default deployments use `APP_ORIGIN`; no manual per-mailbox subscription is needed. [Hostinger setup/security/limits](../platform/hostinger-integration.md) owns the complete prerequisites.

The browser streams [local commit hints](../features/mail-live-updates.md) through the existing Next.js rewrite. HTTPS ingress must disable SSE buffering/cache and permit five-second heartbeats. Local SSE works even while the provider itself is in polling mode; it does not replace public HTTPS for Hostinger callbacks. History uses larger pages and bounded parallel fetches with a reserved receiving budget. No new migration or reset is required for these optimizations.

`make test-hostinger` uses synthetic provider HTTP and intercepted browser APIs, never real credentials or sends. Live tests need an appropriate Mail API token, reachable HTTPS and an explicitly selected controlled recipient. No token should be committed or put into a command line/log.

## Private composition drafts

[Migration 21](../../backend/db/migrations/00021_mail_drafts.sql) is additive. Apply `make migrate`, then `make restart-backend`; the running Next.js server reloads the frontend. No reset, new service, credential or attachment volume change is required. [Drafts](../features/mail-drafts.md) are local and remain usable while a provider is disconnected. Use `APP_URL=http://localhost:3100 pnpm --dir frontend test:drafts` for synthetic browser checks; the dedicated config mocks mail/auth responses and never sends provider email.

## Private original attachment downloads

[Migration 18](../../backend/db/migrations/00018_attachment_originals.sql) is additive; no reset/reimport is required. Apply `make migrate`, then run `docker compose -f deploy/compose.dev.yaml up -d --no-deps attachment-storage` to initialize the new private volume and `docker compose -f deploy/compose.dev.yaml up -d --no-deps --force-recreate api worker` to apply mounts/environment. A simple restart does not add a new mount. `make dev` also manages these dependencies for a complete startup.

The worker mounts `mail_files` read/write at `/run/mailfiles`; the API now mounts it read/write for [composer uploads](../features/composer-attachments.md). The initializer creates ownership/mode for `LOCAL_UID`/`LOCAL_GID`. Root `.env` may override `ATTACHMENT_STORAGE_MAX_BYTES` (default 10737418240, 10 GiB) and `ATTACHMENT_STORAGE_RESERVE_BYTES` (268435456, 256 MiB). The adapter also caps blob/temporary object count at 100,000. Defaults bound local retention; measure disk and directory-scan throughput for the intended installation. New storage failures keep mail readable and offer bounded retrieval retry rather than evicting existing files.

Outside Compose, configure a persistent private absolute `ATTACHMENT_STORAGE_DIR` and the same limits in API/worker, giving the API and worker write access for composer uploads. Omitting the directory leaves original downloads explicitly unconfigured; configured missing directories/invalid limits fail startup. See [storage and backup/restore](../platform/attachment-storage.md#deployment-backups-and-restore) before deployment. PostgreSQL-only backups do not contain originals; retain the volume and coordinate snapshots with database metadata. Destructive `dev-reset` is unrelated and must not be used to enable downloads.

## Shared reading upgrade

Migration 19 converts existing personal reads to inbox-wide reads, preserving messages already read by anyone. Migration 20 adds a separate inbox read revision so reading does not invalidate ordinary pagination. Stop the old Go services before conversion, then apply the migration and rebuild them:

```sh
docker compose -f deploy/compose.dev.yaml stop api worker
make migrate
make restart-backend
```

No reset or reimport is needed. See [shared reading](../features/shared-mail-reading.md) for permissions, controls, rollback limits and verification.

## Shared conversation archive

[Archive/Move to Inbox](../features/mail-archive.md) uses the existing migration-8 storage, so no new migration or reset is required. After Go changes, rebuild the API/worker with `make restart-backend`; the running Next.js development server reloads frontend changes.

The [Trash extension](../features/mail-trash.md) also uses the existing storage without a migration/reset. Rebuild the Go services after the placement change; the frontend reloads through the development server.

## Message-list regional format

[Migration 22](../../backend/db/migrations/00022_regional_format.sql) adds the per-account region without resetting data or changing UTC timestamps. Apply `make migrate`, then `make restart-backend` after updating the Go code. Next.js reloads the frontend. Select Brazil or United States in Mail preferences; this choice is independent of the browser-owned interface language. See [message-list dates](../features/mail-list-dates.md) for persistence, midnight updates and verification.


## Composer window verification

[Stage 3 composition](../features/composer-window.md) changes only frontend behavior and catalogs; no migration, provider setup, new dependency or backend restart is required. The Next.js development server reloads the source. Run `APP_URL=http://localhost:3100 pnpm --dir frontend test:composer-window` for the combined synthetic window/draft/Hostinger/preferences suite. Its API routes are intercepted; it never sends real mail. Use only synthetic content for captures.

## Composition stage 4

[Migration 23](../../backend/db/migrations/00023_draft_rich_body.sql) is additive: apply `make migrate`, then `make restart-backend`. No reset, new service, dependency or provider credential is needed. Existing plain drafts remain available. [Formatting](../features/composer-formatting.md) documents the rich-body contract. `APP_URL=http://localhost:3100 pnpm --dir frontend test:rich-composer` runs synthetic combined browser checks, intercepting API traffic without sending real mail.

## Composition stage 5

[Migration 24](../../backend/db/migrations/00024_compose_attachments.sql) adds private upload metadata and ordered draft/outgoing membership. Apply `make migrate`, then `docker compose -f deploy/compose.dev.yaml up -d --no-deps --force-recreate api worker` to apply the API's new write mount on the existing `mail_files` volume. Restart alone does not change the old read-only mount. No reset, new volume, provider credential or dependency is needed. Keep database and volume backups coordinated. [Composer attachments](../features/composer-attachments.md) documents application caps, cleanup and unconfirmed-upload limits. Run `APP_URL=http://localhost:3100 pnpm --dir frontend test:attachments` for the combined synthetic browser suite; it does not send real email.

## Personal inbox bar

[Migration 25](../../backend/db/migrations/00025_inbox_navigation_preferences.sql) is additive. Apply `make migrate`, then `make restart-backend`; no reset, provider credential or new dependency is required. Drag sidebar circles or open their hover/focus Palette control to save personal colors/order immediately (hold on touch). Mail Preferences → Customize inbox bar remains an optional batch editor. The direct-sidebar follow-up changes only frontend code/catalogs; it needs no additional migration, dependency or backend restart. `APP_URL=http://localhost:3100 pnpm --dir frontend exec playwright test --config playwright.inbox-navigation.config.ts` runs synthetic navigation, preferences and regional-format journeys. The [feature note](../features/inbox-navigation-preferences.md) describes the bounded editor and persistence.

## Inbox connection ownership upgrade

[Migration 26](../../backend/db/migrations/00026_inbox_connections.sql) is an incremental upgrade: apply ordinary migrations to an existing compatible installation, then rebuild the API and frontend. It backfills discovered inbox owners and preserves legacy unbound inboxes, mail and memberships; no development reset is needed for this change. New inboxes are created inside a saved Hostinger or Resend connection's details. [The inbox verification script](../../scripts/test-inboxes.sh) seeds one synthetic Resend connection in its disposable installation and passes its UUID to the browser journey. It never validates that fixture credential or sends mail through it.

## Hostinger history progress upgrade

Apply additive [migration 27](../../backend/db/migrations/00027_hostinger_history_progress.sql) with `make migrate`, then `make restart-backend`. No reset, new credentials, storage volume or service is needed. Existing canonical mail stays available while normal verification populates parser versions and current exception evidence. [History recovery](../platform/hostinger-history.md) describes the independent content lane and honest status feedback. `APP_URL=http://localhost:3100 pnpm --dir frontend exec playwright test --config playwright.history-progress.config.ts` runs its synthetic desktop/mobile browser checks.

## Retained original mail

[Original capture](../platform/mail-original-capture.md) adds migration 30 and independent local conversion after streamed capture. Apply outstanding additive migrations and rebuild/restart API/worker; preserve the existing files/key volumes. `MAIL_RAW_MAX_BYTES` defaults to 67108864 (64 MiB), with an accepted 25–128 MiB range. Both Compose configurations pass it through. Existing attachment and rendered-body limits remain separate; private originals participate in coordinated backups and cleanup protection. No reset or send is required.

## Priority mail checks

Apply [migration 33](../../backend/db/migrations/00033_hostinger_inbox_checks.sql) and outstanding earlier migrations with `make migrate` before `make restart-backend`. Existing original storage, credentials and regular cursors remain in place. No reset, new key, dependency or environment variable is needed. See [receiving behavior](../platform/mail-receiving.md#priority-inbox-checks) and [verification](testing.md#hostinger-receiving-latency).
