---
title: Provider-independent Connections
type: decision
status: accepted
tags: [decisions, providers, email]
---

# Provider-independent Connections

## Decision

On 2026-12-04 the owner requested a clean connection/mail foundation, explicitly authorizing loss of imported development data and recreation through migrations. Keep Go, Next.js, PostgreSQL, Redis, backend inbox authorization and English/Brazilian Portuguese catalogs.

An administrator creates a provider connection. After validating credentials, each adapter must automatically discover all accessible mailboxes and map each to its local inbox without duplication. Resend and Hostinger are the initial providers. A Hostinger connection must never need a Resend key, domain, subscription or mailbox.

Every completed integration must support history, continuous receiving and sending through its own provider. History and incoming events must progress independently, with bounded transactions and shared idempotent storage. Prefer official webhooks/events for low latency and use reconciliation for gaps. Show connection credentials, history, receiving and sending independently; completed history is not delivery readiness.

## Delivery boundary

This task implements only [the common foundation](../architecture/provider-connections.md), removes incompatible workflows and resets development storage. No complete mail integration is delivered. Preserve authentication/TOTP, access assignments, secret encryption/rotation, local mail reading/search and the existing installation-owned Resend sign-in notice sender.

Next, implement and validate one provider from connection/automatic discovery through history, live receiving and sending. Only then start the second provider. On 2026-12-04 the owner chose Hostinger first and requested an analysis and implementation prompt for simple automatic setup. The [Hostinger implementation](../platform/hostinger-integration.md) now delivers the first adapter with synthetic lifecycle/browser verification and explicit pending live checks. The follow-up implementation request authorizes automatic token-only setup, plain-text composition/replies and independent durable lanes. Shared remote organization and attachment downloads remain outside scope.

## Consequences

The old [Resend provisioning decision](resend-connections-and-inboxes.md), migration wizard, IMAP one-time importer and provider-specific runtime queues are superseded. Old development databases are incompatible; this baseline has no upgrade/data-preservation promise. Production migration is outside this authorized development reset.

The reusable schema and ingestion/mapping primitives are implemented, and Hostinger adds its discovery scheduler, webhook receiver, outgoing intents and adapter-specific capabilities through incremental migration 14. Resend full mail integration remains provider work. [Synchronization requirements](../platform/mail-synchronization.md) record the verified official event support and latency limitations.

## Connection-scoped local inbox configuration

On 2026-12-07 the owner required inbox creation inside connection details and a mandatory Hostinger or Resend connection. Local configuration now reserves the selected connection before provider discovery. Existing authoritative sources backfill that owner; legacy unbound inboxes are preserved. Discovery must respect the reservation and retain memberships. This adds local configuration ownership without changing automatic provider discovery, provisioning remote resources or advancing Resend's pending mail integration. [Inbox access](../features/inbox-access.md#connection-owned-creation) and [the foundation](../architecture/provider-connections.md#local-configuration-ownership) record the implemented boundary.

## Hostinger mailbox creation stays in Hostinger

On 2026-12-07 the owner chose external mailbox creation for Hostinger. Remove its local creation form from connection details and provide a short guide on a dedicated page, reached through Add mailbox. The page explains the Hostinger panel and token access and offers an explicit Verify and discover mailboxes action through the existing independent discovery worker. The administrative API capability investigated in [Hostinger integration](../platform/hostinger-integration.md#mailbox-creation-in-hostinger) is not selected for implementation. Resend’s existing local configuration flow remains unchanged; this decision adds no administrative provider credential or remote provisioning operation.


## Installation email sender

On 2026-12-07 the owner clarified that the sender for automatic system emails can belong to any supported sending connector, including Hostinger. The earlier Resend-only notice sender is superseded. Keep the sender explicitly selected by an administrator from a saved connection's validated identities, without an extra key or automatic provider fallback. [Sign-in notices](../platform/sign-in-notifications.md#administrator-configuration) now implement Hostinger mailbox selection alongside the retained Resend verified-domain flow. Additional connectors must implement identity validation and safe dispatch semantics before becoming eligible. This decision does not itself add another automatic email category or another provider integration.
