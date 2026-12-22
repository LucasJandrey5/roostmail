---
title: Documentation Home
type: index
status: active
tags:
  - documentation
---

# Documentation Home

This is the documentation entry point for RoostMail, an email workspace licensed under [Apache 2.0](decisions/open-source-license.md). The [product name decision](decisions/product-name.md) records the naming rationale and its application across the project. Open `docs/` as an Obsidian vault, or follow these same Markdown links in GitHub or an editor. No Obsidian plugins are required.

For server installation, use [production deployment](engineering/production-deployment.md) and [release management](engineering/releases.md).

For outside contributions, start with [CONTRIBUTING.md](../CONTRIBUTING.md) and the [publication and license status](engineering/open-source.md).

## Categories

| Category | Start here | Covers |
| --- | --- | --- |
| Product | [Product index](product/index.md) | Scope and delivery sequence. |
| Architecture | [Architecture index](architecture/index.md) | Runtime boundaries, code layout, API, and data model. |
| Features | [Features index](features/index.md) | Inbox permissions and email behavior. |
| Platform | [Platform index](platform/index.md) | Authentication, databases, jobs, attachments, and Resend. |
| Engineering | [Engineering index](engineering/index.md) | Documentation, assistant context, [skill usage](engineering/skill-usage.md), development, and verification. |
| Decisions | [Decisions index](decisions/index.md) | Accepted choices, recommendations, and unresolved questions. |

## First reading

1. [Product scope](product/scope.md): what we are building.
2. [Accepted technology stack](decisions/technology-stack.md): choices already made.
3. [Single-team installations](decisions/single-team-installations.md): the deployment boundary.
4. [System overview](architecture/system-overview.md): the running foundation and future boundaries.
5. [Open questions](decisions/open-questions.md): what still needs a decision.

## Documentation state

[Provider-independent connections](decisions/provider-independent-connections.md) is the accepted direction. The [connection/mail foundation](architecture/provider-connections.md) preserves authentication/TOTP, inbox permissions, credential security/rotation, provider-selected sign-in notices and local reader/search. It removes incompatible provisioning/import/synchronization flows and resets development storage reproducibly. Hostinger now supplies the first complete independent adapter, with synthetic verification and bounded live read-only measurements; end-to-end real delivery validation remains pending. Resend full mail integration remains pending.

The [history progress and recovery](platform/hostinger-history.md) follow-up separates current activity from retained coverage, converges with content exceptions and reuses verified local content.

The [mail visibility and loss review](platform/mail-visibility-review.md) records observed messages excluded by size limits, a failed search projection and verified receiving/recovery boundaries; current synchronization does not guarantee that every received message appears locally.

The [Hostinger receiving latency plan](platform/hostinger-receiving-latency-plan.md) records the five-minute incident, priority Inbox checks, explicit Refresh and validation limits.

The accepted [mail reliability plan](platform/mail-reliability-plan.md) defines durable discovery, raw-message retention, paginated receiving and search recovery. [Durable capture](platform/mail-capture.md) implements visible unresolved observations, and [private originals](platform/mail-original-capture.md) add bounded streaming storage and independent local conversion. [Resumable receiving](platform/mail-receiving.md) drains older arrivals with bounded UID ranges and separate diagnostics. [Partial search recovery](architecture/email-search.md#partial-projection-recovery--2026-12-07) retains supported fields and explicit coverage when content is unavailable or contains unsupported tokens.

The [Hostinger integration](platform/hostinger-integration.md) implements automatic token-only setup, durable history/receiving/sending, owned callbacks/polling and composition/replies. It separates official contract evidence, local tests and live validation still required. The [performance investigation](platform/hostinger-performance.md) measures local receiving/history bottlenecks and records historical experiments, the implemented scheduler/page/download optimizations and remaining live checks. [Authorized live updates](features/mail-live-updates.md) bring locally committed mail to visible lists while retaining periodic recovery and reader/search snapshots.

[Private original attachment downloads](platform/attachment-storage.md) complement image previews with authorized native file downloads, local persistence and bounded recovery of older Hostinger originals.

[Message-list row actions](features/mail-row-actions.md) add Gmail-like hover/keyboard controls in place of trailing indicators and timestamps, reusing shared Delete, Archive and read/unread actions.

The owner selected **Clássico** from the [mobile message-list proposals](product/mobile-message-list-proposals.md). Below 760px, the implemented list uses avatar/hold selection, three text lines, right-side stars and a contextual action header.

[Message-list regional dates](features/mail-list-dates.md) show time today, day/month this year and a full date in other years. The account-owned regional choice stays independent of interface language; the browser's calendar drives automatic midnight/year rollover.

[Shared conversation Trash](features/mail-trash.md) adds reversible deletion and restoration for the team, preserving locally stored messages and attachments.

[Shared conversation archive](features/mail-archive.md) adds local Archive/Inbox actions to the reader and selected-row toolbar, preserving shared reading and favorites.

[Shared inbox favorites](features/mail-favorites.md) add message stars and a Favorites view shared by all authorized readers of each inbox; shared inbox reading remains independent. The [message-list avatar proposals](product/message-list-avatar-proposals.md) record the selected, implemented lateral sender logos. The [unread-indicator proposals](product/unread-indicator-proposals.md) record the selected, implemented background-only replacement for the separate dot.

[Compact attachment cards and image previews](features/attachment-previews.md) add authorized passive PNG derivatives for PNG/JPEG/GIF attachments, with bounded background recovery of older Hostinger originals. The preview dialog is centered in the viewport and closes on outside clicks or Escape. Original-file downloads and document/CID previews remain future work.

The authenticated [Mail home](features/mail-navigation.md) opens at `/`; settings use `/settings` and section routes, with inboxes and provider connections together at `/settings` (legacy `/settings/connections` URLs redirect). Settings display independent connection/history/receiving/sending states; Mail navigation contains inbox identity and folders. [Local reading](features/mail-reader.md) and [PostgreSQL search](features/email-search.md) remain implemented, with per-inbox Go authorization and English/Brazilian Portuguese catalogs.

The [Compose button proposals](product/compose-button-proposals.md) record three sidebar arrangements and the selected, implemented Destaque primary action aligned with folder rows.

[Composition stage 1 validation](engineering/composer-validation.md) adds an opt-in Tiptap proof, measured library bundles and a bounded authorized Hostinger HTML/attachment experiment. Stage 1 kept the normal composer plain text; [stage 2 private drafts](features/mail-drafts.md) now persist per user/inbox with autosave, conflict protection and durable send recovery. [Stage 3](features/composer-window.md) adds the floating/minimized/expanded composer, full mobile presentation and explicit sender selection. [Stage 4 formatting](features/composer-formatting.md) integrates durable rich text and backend-generated HTML/plain alternatives; [stage 5 attachments](features/composer-attachments.md) now adds private uploads, durable membership and verified local dispatch. The live text attachment showed LF-to-CRLF normalization, so exact preservation is not yet established for all file types.

Start with [local development](engineering/local-development.md), including the destructive `make dev-reset` required for old development schemas. [Current verification](engineering/testing.md#connection-foundation-verification) distinguishes this baseline from older historical test records. [Synchronization requirements](platform/mail-synchronization.md) documents official callbacks and latency/deployment limits. Older migration/provisioning/UX notes are marked superseded and link to the replacement.

The dated [documentation review and reconciliation](engineering/documentation-status.md) records earlier stale claims and the completed cleanup without treating historical verification as current runtime evidence.

[Personal inbox-bar preferences](features/inbox-navigation-preferences.md) add per-user circle colors and drag-and-drop order, persisted in PostgreSQL and applied before inbox pagination.
