---
title: Service Health
type: subject
status: implemented
tags:
  - platform
---

# Service Health

## Purpose

Distinguish a live API process from a foundation that is ready to serve work. Report real component states without exposing connection secrets.

## How it works

Liveness is an independent process check. Readiness runs PostgreSQL, Redis, and worker checks concurrently with a shared two-second deadline. Failure returns HTTP 503 and an `unavailable` state for each failing check.

The worker writes its heartbeat to PostgreSQL every five seconds. A heartbeat older than thirty seconds makes the worker unavailable. This is a liveness signal only: it does not prove email processing is configured or provider delivery works. The worker now runs independent Hostinger discovery/callback/receiving/history/sending/attachment lanes, local search and sign-in notices alongside attachment cleanup and avatars. A healthy heartbeat does not certify each lane or a live provider.

The frontend displays the latest explicit check result. It does not automatically poll; use **Check connections** to refresh. A network error is different from a reachable API reporting a failed dependency.

## Implementation locations

- [Readiness checker](../../backend/internal/platform/health/health.go)
- [API checks and routes](../../backend/internal/app/api.go)
- [Worker heartbeat](../../backend/internal/app/worker.go)
- [Heartbeat schema migration](../../backend/db/migrations/00001_runtime_heartbeats.sql)
- [Health tests](../../backend/internal/platform/health/health_test.go)

## Verification

Unit tests cover failed checks, bounded cancellation, cache policy, and secret-safe responses. Local integration checks stopped this project's Redis container and verified readiness 503 with liveness 200, then restored it. A stopped worker with an expired heartbeat also produced readiness 503 and recovered after restart. Migrations were rerun successfully.

## Limits

Core readiness deliberately excludes Resend availability. Administrators inspect independent connection/history/receiving/sending states through [provider connections](../architecture/provider-connections.md); this does not change the public health contract. The public operational status screen at `/status` contains no user or email data; authenticated account and inbox views are separate. These endpoints must not be interpreted as a production-readiness certification.

## Related notes

- [HTTP API](../architecture/http-api.md)
- [Workspace setup](../features/workspace-setup.md)
