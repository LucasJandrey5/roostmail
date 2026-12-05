---
title: Redis
type: subject
status: implemented
tags:
  - platform
  - redis
---

# Redis

## Purpose

Redis provides short-lived coordination, with durable application state held in PostgreSQL.

## Initial responsibilities

Authentication uses atomic expiring counters for account/IP rate limits and expiring synchronizer CSRF state bound to each anonymous or authenticated session. CSRF state expires after one hour; account/IP counters expire after 15 minutes. The [security implementation](../../backend/internal/auth/security.go) uses `go-redis`. Durable sessions, invitation/reset token hashes, and login audit rows live in PostgreSQL. See [authentication](authentication.md) for limits and failure behavior. Add disposable application caching only for measured needs, with explicit key scopes, TTLs, and invalidation rules.

Do not use Redis Pub/Sub as the sole transport for incoming messages or pending sends. Redis documents Pub/Sub as at-most-once delivery: disconnected subscribers can miss messages. If used later for interface notifications, clients must recover state from the authorized API.

## Failure behavior

A Redis restart must not lose messages, sessions, assignments, or jobs. Avoid caching authorization grants initially. If the rate-limit backend is unavailable, protected login and send operations should return a temporary failure until a safe fallback is explicitly designed. Health checks and logs must distinguish this dependency failure.

## Implementation status and locations

The [client configuration](../../backend/internal/platform/connections/connections.go), [readiness check](../../backend/internal/app/api.go), and [local Redis service](../../deploy/compose.dev.yaml) exist. The development image is Redis 8.12.0, pinned by digest. Actual Redis outage and recovery were exercised. Authentication rate limiting fails closed when Redis is unavailable. There is no permission cache; active users and roles are checked against PostgreSQL for each protected request. Real Redis integration checks cover throttling and CSRF; see [testing](../engineering/testing.md). See [foundation tooling](../decisions/foundation-tooling.md) for versions and distribution references.

## Related notes

- [PostgreSQL](postgresql.md)
- [Background jobs](background-jobs.md)

## Sources

[Redis Pub/Sub delivery semantics](https://redis.io/docs/latest/develop/pubsub/). The authentication coordination and outage policy are implemented; broader application caching and event transport remain proposals.
