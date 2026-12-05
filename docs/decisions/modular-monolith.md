---
title: Modular Monolith
type: decision
status: accepted
tags:
  - decisions
  - architecture
---

# Modular Monolith

## Decision

Use one repository with a Next.js frontend and one Go backend module. Build separate API and worker executables from that module, sharing feature services and database migrations.

## Why

The first product has closely related operations: managing inbox access, persisting messages, and scheduling provider work. Shared code and a single transactional store keep those operations straightforward. The worker can process slow operations without delaying browser requests.

## Alternatives

| Option | Benefit | Cost |
| --- | --- | --- |
| Recommended modular Go application | Shared policies and transactions; independent API and worker restarts. | Module boundaries need discipline; both processes share schema compatibility. |
| Single API process with in-process jobs | Fewer processes to run. | Background work competes with request handling and shares its restarts. |
| Separate network services per feature | Independent deployments and ownership. | More contracts, deployment work, and cross-service consistency handling. |

## Consequences

Use feature packages for authentication, users, inboxes, and mail. Keep infrastructure adapters reusable but avoid generic abstractions without actual consumers. Start with PostgreSQL-backed jobs and a same-origin API boundary. Review these supporting recommendations as part of accepting the proposal.

## Implementation status and locations

Adopted for the initial scaffold when the project owner requested starting the application after reviewing the recommendation. The API, worker with an independent heartbeat, migrations, and frontend now exist. Local mail reading/search, the connection foundation and sign-in notices are implemented. The old provider-operation/native-mail runtime was removed; new provider mail integrations and outgoing delivery remain planned. Actual paths are detailed in [repository layout](../architecture/repository-layout.md).

## Related notes

- [System overview](../architecture/system-overview.md)
- [Background jobs](../platform/background-jobs.md)
- [Open questions](open-questions.md)
