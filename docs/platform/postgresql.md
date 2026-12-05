---
title: PostgreSQL
type: subject
status: implemented
tags:
  - platform
---

# PostgreSQL

## Purpose

PostgreSQL is the durable application database. It stores worker heartbeat state, accounts, sessions, login audit, invitations/recovery tokens, and inbox configuration and permissions. It also stores provider configuration and operations, local mail content, shared inbox reading, synchronization checkpoints, and verified webhook envelopes.

## How it works

The Go application creates a `pgx` pool with bounded connection setup. Goose applies embedded SQL migrations through a separate command. The first migration creates `runtime_heartbeats`, keyed by service name, with a timestamp for readiness checks.

## Implementation locations

- [Connection pool](../../backend/internal/platform/connections/connections.go)
- [Migration command](../../backend/cmd/migrate/main.go)
- [Embedded migration files](../../backend/db/migrations.go)
- [Heartbeat migration](../../backend/db/migrations/00001_runtime_heartbeats.sql)
- [Authentication migration](../../backend/db/migrations/00002_authentication.sql)
- [Inbox migration](../../backend/db/migrations/00003_inboxes.sql)
- [Local service and persistent volume](../../deploy/compose.dev.yaml)

Run `make migrate` to apply migrations. Startup orders the API and worker after a successful migration. The development image is PostgreSQL 18.7, pinned by digest, with its data volume mounted at `/var/lib/postgresql`.

## Planned use

The [authentication store](../../backend/internal/auth/store.go) and [inbox service](../../backend/internal/inboxes/service.go) implement feature-owned SQL with foreign keys, uniqueness constraints, and transactional state changes. Conversations, messages, attachment metadata, verified events, and mail jobs already live here through migration 00008 and the mail ingestion/query paths. Future features must preserve their constraints and save durable operations and their jobs in the same transaction. A query generator remains deferred; no `sqlc` tooling is installed.

PostgreSQL is the [accepted default search engine](../decisions/email-search-scope.md), with optional Meilisearch later. The [search architecture](../architecture/email-search.md) implements stored full-text vectors, accent normalization, bounded trigram word correction, and ordered exact-word postings through migration 00013. Search is functionally verified with disposable fixtures; representative production capacity, retention, backup, and restore remain unverified. Redis is not a fallback for failed durable writes.

## Mail persistence

[Migration 00008](../../backend/db/migrations/00008_mail.sql) adds retained mail sources/content, personal state, run/job checkpoints, webhook configuration/events, and source-generation triggers. Apply it before restarting the updated API or worker. Its down migration removes the mail tables and is intended for disposable verification, not history-preserving rollback.

## Verification

Migrations through version 3 and idempotent reapplication have been exercised. Real PostgreSQL tests cover concurrent administrator creation, single-use invitation consumption, session revocation, audit atomicity, and inbox authorization; see [testing](../engineering/testing.md). Actual readiness checks query the database and worker timestamp. Later mail verification exercises migration 00008 up/down/up and persistence/concurrency in disposable schemas; see [mail verification](../engineering/testing.md#mail-runtime-verification). Production restore remains unverified.

The 2026-12-03 search proposal review reconfirmed existing mail persistence in migration 00008 and corrected the stale future-tense description above. That proposal review was documentation-only. The later search implementation adds migration 00013 and functional/synthetic-load checks recorded in the search architecture and testing notes.

## Related notes

- [Data model](../architecture/data-model.md)
- [Background jobs](background-jobs.md)
- [Local development](../engineering/local-development.md)

## Sources

[PostgreSQL Docker image storage layout](https://hub.docker.com/_/postgres) documents the data-directory layout for PostgreSQL 18 and later.
