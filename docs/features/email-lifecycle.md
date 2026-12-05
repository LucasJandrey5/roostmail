---
title: Email Lifecycle
type: subject
status: accepted
tags: [features, email]
---

# Email Lifecycle

## Current local behavior

Local inbox configuration/access, retained message queries, safe reader, mail reading and PostgreSQL search remain implemented. [The neutral ingestion boundary](../../backend/internal/mail/incoming.go) checks the owning connection/source generations and local inbox before committing messages. Provider thread/message IDs are source scoped; overlapping backfill/events deduplicate without changing mail reading.

The previous Resend-first provisioning, snapshot import, native synchronization and callback routes/workers were removed. The original reset removed imported mail; incremental migration 14 preserves current data. Hostinger now receives/imports and sends workspace mail through its own adapter; live validation remains pending. [the preserved sign-in notice sender](../platform/sign-in-notifications.md) is an independent installation feature.

## Accepted provider lifecycle

1. An administrator saves a provider connection. Validate its own credentials/capabilities and automatically discover every accessible mailbox.
2. Map each remote identity idempotently to its local inbox, preserving normalized address uniqueness and existing user grants. Hostinger never creates or depends on Resend destinations.
3. Run resumable history alongside independent official incoming events/reconciliation, fetching authoritative content outside database transactions. A slow history run cannot own the receiving lane.
4. Submit authorized outgoing messages through that same provider, rechecking live inbox send authority and recording acceptance separately from delivery. Retries and uncertain results follow the provider's actual guarantees.
5. Show credential connection, history, receiving and sending readiness separately. Retain local history/read state on interruption or disconnect.

Hostinger implements these stages with synthetic integration/browser verification; its remaining live checks are recorded in [the adapter note](../platform/hostinger-integration.md). Resend full mail integration remains pending. [Connection foundation](../architecture/provider-connections.md), [synchronization requirements](../platform/mail-synchronization.md), [local mail contract](mail-api.md) and [reader](mail-reader.md) own the concrete boundaries. Shared remote organization and attachment downloads remain separate scope.
