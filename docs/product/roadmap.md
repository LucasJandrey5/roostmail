---
title: Email Delivery Roadmap
type: subject
status: active
tags: [product, roadmap]
---

# Email Delivery Roadmap

## Implemented foundation

Go API, Next.js, PostgreSQL, Redis, migrations, operational heartbeat, authentication/TOTP, inbox assignments and Resend sign-in notices run. Local mail browsing, safe formatted reading, shared inbox read state and PostgreSQL search remain available. The [connection cleanup](../architecture/provider-connections.md) adds neutral source identity/ingestion/status and a reproducible development reset while removing legacy provisioning/import/runtime flows.

## First provider delivery

The owner selected [Hostinger first](../platform/hostinger-integration.md). Its lifecycle is now implemented and verified with local synthetic fixtures; complete live validation before starting the second provider:

1. Credential validation and automatic discovery/mapping without duplicate local boxes.
2. Resumable bounded history alongside independent low-latency official incoming events and gap reconciliation.
3. Provider-owned authorized sending, durable submission identity and correct uncertain-result/delivery handling.
4. Independent connection/history/receiving/sending state, restart/failure recovery, live inbox permissions and bilingual UI.

A Hostinger installation must work with no Resend connection or resources. Current Resend credential validation exists only to preserve sign-in notices. Hostinger now has a full independent adapter, including plain-text composition/replies. Real account/callback/send/receive validation remains pending. [Official synchronization support and latency limits](../platform/mail-synchronization.md) guide the provider task; public HTTPS callbacks and provider-specific authentication/identity need verification.

## Later scope

Shared read/unread controls, favorites, Archive/Trash, rich-text drafts, composition/replies and private attachment uploads/downloads are implemented. Search works locally; Meilisearch remains optional future work. Version 0.1.0 adds [production installation](../engineering/production-deployment.md), coordinated backups and a verified fresh-project restoration workflow. Complete live Hostinger delivery/callback validation, off-server backups, capacity sizing and broader failure-recovery exercises remain follow-up work. Documents and Google Calendar remain future ideas.

See [the accepted direction](../decisions/provider-independent-connections.md), [testing](../engineering/testing.md#connection-foundation-verification) and [local development](../engineering/local-development.md).
