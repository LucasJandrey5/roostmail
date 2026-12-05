---
title: Backend Structure
type: subject
status: implemented
tags: [architecture, backend]
---

# Backend Structure

## Running modules

One Go module, `roostmail/backend`, supplies API, worker, migrations, account recovery, TOTP reset and credential-key rotation commands. [API wiring](../../backend/internal/app/api.go) opens PostgreSQL/Redis, constructs shared authentication protection, registers account/inbox/connection/local-mail routes and applies bounded HTTP timeouts.

[The worker](../../backend/internal/app/worker.go) independently runs its five-second heartbeat, durable local search indexing and installation-owned sign-in notices. The old provider configuration, native mail synchronization and migration workers were removed. Hostinger now has separate persistent discovery/webhook/history/receiving/outgoing loops with installation-wide claim limits, generation fences and per-token Redis budgets.

| Package | Responsibility |
| --- | --- |
| [auth](../../backend/internal/auth/handler.go) | First-administrator setup, Argon2id/passwords, sessions, invitations, audit, recovery, CSRF/Origin/throttling and TOTP. Shared `Protect` enforces current session/factor requirements. |
| [inboxes](../../backend/internal/inboxes/service.go) | Local inbox configuration, normalization, live administrator/member read/send authorization, assignments and access audit. |
| [providers](../../backend/internal/providers/service.go) | Common connection credentials/lifecycle and internal [idempotent mailbox mapping](../../backend/internal/providers/mailboxes.go). Resend notice settings/catalog are separate files in this module. |
| [integrations/resend](../../backend/internal/integrations/resend/client.go) | Fixed-origin bounded HTTP for preserved notice domain checks and sending only; no native mailbox adapter remains. |
| [mail](../../backend/internal/mail/service.go) | Local authorized queries, shared inbox reading, independent stage status, provider-neutral transactional ingestion/MIME and PostgreSQL search. |
| [mailavatars](../../backend/internal/mailavatars/cache.go) | Bounded, recoverable Redis domain-icon cache/queue and independent HTTPS/raster fetcher; mail handlers enforce live inbox/message access. |
| [mailfiles](../../backend/internal/mailfiles/store.go) | Private bounded original files, integrity checks, atomic publication and filesystem cleanup; API mounts read-only, worker mounts read/write. |
| [notifications](../../backend/internal/notifications/queue.go) | Audit-linked sign-in outbox, frozen sender identity/payload, idempotency, retry and expiry. |
| [platform](../../backend/internal/platform/config/config.go) | Configuration, clients, health, purpose-bound secret encryption and localizable validation. |

## Boundaries

Adapters translate external data to local mail inputs; remote calls never belong in browser list/reader requests or ingestion transactions. Common source identity references only its own connection/provider. A Hostinger mailbox must work without any Resend domain/key. Small consumer-owned interfaces cover actual boundaries; no generic plugin framework or idle placeholder job queues are introduced.

Credential replacement/disconnect is password-confirmed at HTTP entry, rechecks live administrator authority and fences work with generation changes. The preserved notice sender owns its dispatch lease; future mail workers must not hold it across a history import. [Connection foundation](provider-connections.md) and [jobs](../platform/background-jobs.md) define the current/planned separation.

`pgx`, Goose, `go-redis`, `slog`, `go-message` and the current Go toolchain remain. The removed IMAP importer no longer needs `go-imap`/`go-sasl`. SQL remains feature-owned; sqlc remains deferred. The [shared validation package](../../backend/internal/platform/validation/errors.go) provides stable error metadata, translated through the frontend catalogs.

## Verification

See [foundation verification](../engineering/testing.md#connection-foundation-verification) for builds, Go tests/vet, disposable PostgreSQL/Redis fixtures and runtime reset/readiness evidence. Source inspection confirms authentication/TOTP/inbox authorization are preserved. [Hostinger](../platform/hostinger-integration.md) now implements the first independent mail lifecycle, with [synthetic integration/browser verification](../engineering/testing.md#hostinger-integration-verification). No live external mail action or production readiness is claimed.

[Hostinger HTTP transport](../../backend/internal/integrations/hostinger/client.go) owns provider DTOs and fixed-origin requests. [Its durable worker](../../backend/internal/providers/hostinger_worker.go) reuses provider mapping and canonical mail ingestion; [mail outgoing](../../backend/internal/mail/outgoing.go) owns immutable intents and live dispatch authority. Callback authentication is separate from session/CSRF protection and uses only the stored per-source bearer secret.
