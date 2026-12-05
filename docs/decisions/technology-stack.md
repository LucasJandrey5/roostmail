---
title: Technology Stack
type: decision
status: accepted
tags:
  - decisions
  - stack
---

# Technology Stack

## Decision

| Responsibility | Confirmed technology |
| --- | --- |
| Backend | Go |
| Frontend | Next.js |
| Durable database | PostgreSQL |
| Supporting in-memory service | Redis |
| Initial mail providers | Resend and Hostinger, independently; one integration at a time |

## Context

The project owner selected these technologies while defining the initial structure. The initial runtime versions and clients are now recorded in [foundation tooling](foundation-tooling.md). Authentication, provider integration, and durable queue choices remain separate decisions.

## Consequences

Maintain Go and JavaScript toolchains, a typed HTTP boundary, database migrations, and deployment configuration for PostgreSQL and Redis. Keep each provider integration behind a server-side boundary. [Provider-independent connections](provider-independent-connections.md) extends the original Resend-first scope without changing the Go/Next.js/PostgreSQL/Redis stack.

The accepted technologies do not prescribe a microservice topology, an ORM, or Redis as a durable queue. Those are separate decisions.

## Implementation status and locations

The Go and frontend manifests, lockfiles, migrations, and development services now exist. Actual locations are described in [repository layout](../architecture/repository-layout.md); pinned versions are recorded in [foundation tooling](foundation-tooling.md).

## Related notes

- [System overview](../architecture/system-overview.md)
- [Open questions](open-questions.md)
