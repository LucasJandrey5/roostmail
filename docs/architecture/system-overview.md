---
title: System Overview
type: subject
status: implemented
tags:
  - architecture
---

# System Overview

## Purpose

Run a modular Go application beside Next.js in one repository, keeping browser requests separate from background execution and durable data.

## Current runtime

```mermaid
flowchart LR
    Browser -->|localhost:3100| Web[Next.js authenticated workspace]
    Web -->|Same-origin API rewrite| API[Go HTTP API]
    API --> DB[(PostgreSQL)]
    API --> Redis[(Redis)]
    API --> Resend[Resend API]
    Worker[Go mail, search and notice worker] --> DB
    Worker --> Redis
    Worker --> Resend
    Worker --> Hostinger[Hostinger Mail API]
    API --> Hostinger
    Hostinger -->|Authenticated callbacks| API
    Migrate[One-shot migrations] --> DB
```

Next.js proxies `/api/v1/*` requests to Go. Go owns live authentication/MFA, inbox authorization, local mail queries/read state, common connections and the installation-owned provider-selected sign-in sender. PostgreSQL owns durable application state, search indexing and notice delivery; Redis supplies CSRF/throttling and the notice provider budget. The worker also runs independent Hostinger discovery, callback management, history, receiving and outgoing lanes, indexes local mail, delivers explicitly configured sign-in notices and persists its independent heartbeat.

## Current and planned feature boundaries

[The common connection foundation](provider-connections.md) maps source identity directly to its own connection/provider and preserves local reading/search. The retained Resend calls only validate notice credentials/domains or dispatch notices. Native mailbox provisioning/synchronization, old import workers and webhook routes have been removed.

[Hostinger](../platform/hostinger-integration.md) implements credential validation, automatic mailbox discovery, independent history and incoming-event/reconciliation lanes, and sending. Its live provider validation remains pending; Resend full mail integration remains future scope. Provider-specific APIs/authentication stay behind Go adapters. A Hostinger connection cannot depend on a Resend resource. [Synchronization requirements](../platform/mail-synchronization.md) record official callback support and deployment/latency limits.

## Implementation locations

- [API entry point](../../backend/cmd/api/main.go)
- [Worker entry point](../../backend/cmd/worker/main.go)
- [Migration entry point](../../backend/cmd/migrate/main.go)
- [Next.js route](../../frontend/src/app/page.tsx)
- [Local runtime configuration](../../deploy/compose.dev.yaml)

## Verification

The full development stack has been started. Dependency checks, failure/recovery, migration reapplication, frontend build, and browser journeys have been exercised. See [testing](../engineering/testing.md) for limits.

The development database was recreated through the new baseline and reapplication was checked; [foundation verification](../engineering/testing.md#connection-foundation-verification) records current evidence.

## Related notes

- [Modular monolith decision](../decisions/modular-monolith.md)
- [Repository layout](repository-layout.md)
- [Service health](../platform/service-health.md)
