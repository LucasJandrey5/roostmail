---
title: Documentation Status
type: subject
status: active
tags:
  - engineering
  - documentation
---

# Documentation Status

## Purpose

Record the documentation review requested on 2026-12-04 and distinguish navigation quality from agreement with the current checkout. This is a dated source inspection; it does not establish the state of a deployed installation or change accepted product decisions.

## Reconciliation after the connection cleanup

The review below captured the checkout while the 2026-12-04 connection cleanup was in progress. Its source observations and counts are retained as dated evidence. The completed [connection foundation](../architecture/provider-connections.md) now reconciles provider/mail/setup/architecture/root summaries and the roadmap; obsolete workflows are marked superseded and historical tests are explicitly separated from current verification. Missing implementation paths were removed with their claims or replaced by actual current locations. [Fresh verification](testing.md#connection-foundation-verification) records the reset, runtime, database, browser, contract and build checks, including the unavailable race detector.

The current source/link reconciliation covers heading anchors as well as file targets. The original snapshot's missing-link counts no longer describe the completed checkout. The absence of an automatic documentation gate remains an accurate maintenance limitation; no new CI/deployment/publication workflow was introduced.

The subsequent [Hostinger implementation](../platform/hostinger-integration.md) changes the provider capabilities described in the historical table below. Current architecture/platform/feature/setup/root notes now describe its automatic lifecycle, incremental migration 14, bearer callback authentication, encrypted secret rotation, outgoing uncertainty and pending live evidence. [Hostinger verification](testing.md#hostinger-integration-verification) supersedes the earlier pending-adapter summary without rewriting that dated review.

## Assessment at review time

Documentation is partially maintained, but several implementation summaries are out of date. The [required workflow](documentation-conventions.md) and [pull request template](../../.github/pull_request_template.md) require documentation updates and verification. The source inspection below found gaps in their application.

The baseline contained 77 Markdown notes under `docs/`. Their required YAML fields were present, and subject/decision notes appeared in their category indexes. Across those notes and seven root entry documents, 1,324 relative inline Markdown file-link occurrences were checked. Of these, 81 occurrences in 21 notes pointed to 39 distinct missing code, contract, or migration files. These are missing local targets, not failures of external websites. Images and heading anchors were outside this count.

## Discrepancies recorded at review time

| Subject | Documentation claim | Current source evidence |
| --- | --- | --- |
| Workspace interface | The current-state paragraph in [AGENTS.md](../../AGENTS.md) describes the workspace mail UI as planned. | [Mail workspace](../../frontend/src/features/mail/mail-workspace.tsx), [message reader](../../frontend/src/features/mail/message-reader.tsx), and the [root route](../../frontend/src/app/page.tsx) exist. |
| Search | [README](../../README.md) lists search as next, and [roadmap](../product/roadmap.md) milestone 6 marks basic search as planned. | The [search handler](../../backend/internal/mail/handler.go), [search implementation](../../backend/internal/mail/search.go), and [search controls](../../frontend/src/features/mail/search-controls.tsx) exist. The focused [search note](../features/email-search.md) already describes implementation. |
| Synchronization and provider jobs | [Mail synchronization](../platform/mail-synchronization.md) and [background jobs](../platform/background-jobs.md) describe active scheduling, durable provider operations, and verified mail webhooks. | The current [worker](../../backend/internal/app/worker.go) runs local search indexing, sign-in notices, and its heartbeat. The scheduler, mail queue, webhook receiver, and provider queue paths linked by those notes are absent. |
| Mail API | [Mail API](../features/mail-api.md) describes administrator resync, webhook configuration/receiving, and old-provider history routes as implemented. | The current [mail handler](../../backend/internal/mail/handler.go) registers status, search, thread/message queries, and personal read state. The described resync/webhook handlers and history-import contract are absent. |
| Provider capabilities | [Resend administration](../platform/resend-domains.md), [inbox provisioning](../features/inbox-provisioning.md), [history import](../platform/history-import.md), and [Hostinger migration](../platform/hostinger-migration.md) describe implementations with missing files. | The current [provider definitions](../../backend/internal/providers/types.go) advertise Resend credential support but no provider mail capability; Hostinger credentials and mail are unavailable. [Service construction](../../backend/internal/providers/service.go) installs only a Resend credential validator. The [mail schema](../../backend/db/migrations/00008_mail.sql) defaults history, receiving, and sending stages to `not_implemented`. |
| Setup and migrations | [Local development](local-development.md) instructs operators to apply history/Hostinger migrations that are absent. Several architecture/platform notes link the former Resend migrations. | The current connection migration is [00005_connections.sql](../../backend/db/migrations/00005_connections.sql). The referenced `00005_resend.sql`, `00006_provider_dispatch.sql`, `00007_automatic_domains.sql`, `00009_history_import.sql`, and `00012_hostinger_migration.sql` do not exist in the checkout. |
| Verification evidence | [Testing](testing.md) retains dated successful checks and links to removed provider/history fixtures. | Those records describe earlier source states. They do not verify the current connection model or demonstrate that removed synchronization/import capabilities still work. |

The [Hostinger connected-workspace proposal](../platform/hostinger-connected-workspace.md) also assumes discovery/history adapters that are now absent. Its proposal status does not make those baseline implementation claims current.

## Maintenance gaps and remaining work

Reconcile the provider/mail subject notes, setup instructions, architecture, root summaries, and roadmap with the current source before treating their implementation labels as authoritative. Preserve dated test results as historical evidence and record fresh verification against the code actually present. Missing old paths must be explained or replaced with verified current locations; removing links alone would leave inaccurate behavior claims.

The current [Makefile](../../Makefile) has no documentation-link or implementation-status check in `make check`. The local `.github/` directory contains issue and pull request templates, with no workflow files. Maintenance is currently enforced through written instructions and review, without an automated documentation gate.

The branch has no commits, and the documentation tree is untracked in this checkout. Git history therefore cannot establish whether documentation accompanied each previous code change. No commit or publication was created for this review.

## Verification and limits

The review checked the documentation home, all category indexes, conventions, assistant context, skill routing, and selected product, architecture, platform, feature, setup, and testing notes against actual source locations. A local file-link scan produced the counts above; required YAML fields and category membership were checked separately. Source comparison confirmed the discrepancies before this note was written.

Post-edit checks passed for all 85 relative file links in the three changed documents, required YAML fields and category membership across the resulting 78 notes, and whitespace in the changed files. `git diff --check` passed for tracked changes. The repository-wide rescan retained the same 81 missing-target occurrences, with no new missing targets.

This task adds the review record and links it from the documentation and engineering indexes. It does not reconcile every affected subject note. No application code changed, and application tests, service startup, migrations, browser journeys, external links, and live provider behavior were not run or verified. Existing test success records were not represented as new results.

## Related notes

- [Documentation conventions](documentation-conventions.md)
- [Assistant context](assistant-context.md)
- [Engineering index](index.md)
- [Documentation home](../index.md)
