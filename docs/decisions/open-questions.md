---
title: Open Questions
type: subject
status: active
tags:
  - decisions
---

# Open Questions

## Purpose

Make remaining choices visible without blocking unrelated documentation work. Recommendations below are proposals, not defaults that have already been accepted. Resolve each question when its implementation needs it, then record the decision in a dedicated note.

## Foundation choices already made

The application scaffold now uses the modular monorepo, `net/http`, `pgx`, Goose, `go-redis`, Next.js App Router, TypeScript, pnpm, Tailwind CSS, OpenAPI types, and local Docker Compose. See [foundation tooling](foundation-tooling.md) for versions, consequences, and deferred libraries.

`sqlc`, shadcn/ui, and TanStack Query are deferred until actual feature needs justify them. [Current background jobs](../platform/background-jobs.md) cover local search and the sign-in notice outbox. [Provider-independent connections](provider-independent-connections.md) is accepted; old provisioning/import/native-mail runtime was removed. The owner selected [Hostinger first](../platform/hostinger-integration.md); validate its complete lifecycle before adding the second provider. Provider history/event/outgoing queues and production hosting remain open.

## Account follow-up decisions

The project owner selected [email and password](email-password-authentication.md), [administrator-issued invitations](administrator-issued-invitations.md), [first-access administrator setup](first-administrator-setup.md), [HttpOnly cookies](session-cookies.md), and [database login auditing](login-attempt-auditing.md). These are implemented with the defaults recorded in [authentication](../platform/authentication.md). [Administrator-controlled TOTP](administrator-controlled-totp.md) is implemented with the lifecycle and defaults in [TOTP](../platform/totp.md).

| Question | Recommendation | Reason |
| --- | --- | --- |
| Automated invitation and recovery delivery? | Add email delivery and ownership verification when outbound email exists. | Current invitations are manually shared 72-hour links; operator recovery links last 30 minutes. |
| Login audit retention? | Choose a retention duration and controlled cleanup policy before adding deletion. | Records currently remain indefinitely; normal application endpoints cannot edit/delete them. |
| Production proxy/client-IP attribution? | Configure only an ingress that replaces forwarding headers, then verify TLS, cookies, and addresses. | Development does not trust forwarded headers; IP audit/rate limits identify the immediate frontend connection. |
| Compromised-password screening? | Select a maintained local blocklist or another privacy-preserving source. | The current long-password policy uses a starter blocklist, not a comprehensive compromised corpus. |
| Sign-in notice live rollout? | Verify the exact saved connection/domain through the preserved [notice sender](../platform/sign-in-notifications.md). | Credential storage and notice dispatch exist; a full mail integration, forwarding setup and live account validation are separate work. |

[Resend credential management](resend-credential-management.md) is accepted: administrators configure the API key through the panel, with encrypted server-side storage. This choice is implemented; [provider credential operations](../platform/provider-credentials.md) documents deployment and recovery.

The former [Resend-first Inbox provisioning](resend-connections-and-inboxes.md) sequence is superseded by independent provider connections and automatic mailbox discovery. Its provisioning/import runtime was removed.

[Inbox permissions](inbox-permissions.md) are accepted: administrators have automatic access to all inboxes; members receive read-only or read-and-send assignments. Inbox administration and authorization are implemented; actual email operations remain separate milestones.

## Internationalization choice resolved

The owner accepted [English-default and Brazilian Portuguese internationalization](internationalization.md) with `next-intl`, unchanged URLs, and a browser cookie. This increment is implemented; cross-device preferences, additional languages, and automatic detection remain separate future choices.

## Before email workflows and release

The product name is [RoostMail](product-name.md), applied across the interface and technical surfaces. The [original perched-bird logo](product-logo.md) is accepted and applied; the tagline remains open.

[Inbox mail storage and collaboration state](inbox-mail-storage-and-state.md) retains local PostgreSQL storage, shared inbox reading and shared-local-organization permission rules. Read-only members may update the shared read marker; see [the selected behavior](../features/shared-mail-reading.md). The common ingestion primitive, local reader and search remain implemented; provider backfill/receiving workers were removed and must be rebuilt for Hostinger. Shared folder mutations remain planned.

| Question | Recommendation | Reason |
| --- | --- | --- |
| Draft collaboration beyond individual ownership? | Individual user/inbox ownership is accepted and implemented in composition stage 2. | [Draft ownership](draft-ownership.md) keeps unfinished content private; sharing, transfer, retention and administrator recovery remain separate future decisions. |
| Hostinger live contract and recovery? | Follow the [Hostinger implementation brief](../platform/hostinger-integration.md): confirm callback authentication/payload, message identity and pagination during changes, permission checks and uncertain send reconciliation. | A permanent independent connection is accepted and selected first. Its adapter is not implemented; the old migration snapshot was removed. Official callbacks should precede history completion and coexist with reconciliation. |
| Email search follow-up? | Preserve [the PostgreSQL implementation](../architecture/email-search.md); measure varied vocabularies/body sizes, broad multiword/continuation queries, concurrent ingestion, storage amplification, and sustained load. Add generation cutover/rebuild administration before configurable normalization; implement optional Meilisearch later. | The initial design was approved and shipped. Synthetic 100,000-message retrieval is evidence for its specific fixture, not production capacity or exhaustive recall. |
| Browser realtime updates? | Start with authorized local-API polling and explicit refresh. | This is separate from official provider callbacks and reconciliation. Browser streaming can follow a demonstrated need. |
| Attachment storage follow-up? | Preserve the accepted [private local originals](attachment-original-downloads.md); measure capacity/large-directory throughput and verify coordinated backup/restore before broader deployment. | Original downloads now have a persistent private volume; an S3-compatible adapter remains future work. |
| Retention policy and backup/restore? | Initial backfill covers accessible provider history and local history has no automatic purge. Local content/MIME bounds are implemented; provider sync limits and configurable retention/backup operations remain future work. | Provider retention and quotas must not be mistaken for application guarantees; original retention is bounded by configured local capacity and does not guarantee that older provider files remain recoverable. |

The owner selected [Apache 2.0](open-source-license.md) on 2026-12-03. The root license and contribution terms are in place; [GitHub publication](../engineering/open-source.md) remains deferred.

## TOTP follow-up work

The installation-wide optional/required policy, optional self-enrollment, administrator enrollment, immediate existing-session gating, ten-minute restricted sessions, encrypted seeds, replay prevention, recovery codes, and operator recovery are implemented. Required-mode self-service authenticator replacement, outbound security notifications, production key rotation, and verified backup/restore remain follow-up work. See [TOTP](../platform/totp.md).

## Implementation status and locations

This is the remaining decision backlog in `docs/decisions/`. The foundation tooling note distinguishes installed choices from these unresolved product and infrastructure decisions.

## Related notes

- [Technology stack](technology-stack.md)
- [Single-team installations](single-team-installations.md)
- [Roadmap](../product/roadmap.md)
