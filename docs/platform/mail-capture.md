---
title: Durable Mail Capture
type: subject
status: implemented
tags: [platform, email, hostinger, reliability]
---

# Durable Mail Capture

## Purpose and current boundary

The owner authorized the [reliability proposal](mail-reliability-plan.md) on 2026-12-07. Its first delivery durably records provider observations before source downloads and shows unresolved content in Mail. Larger raw storage, paginated receiving and partial search recovery are subsequent deliveries in that plan; this first delivery does not change their existing limits.

## Recording and verified identity

[Migration 29](../../backend/db/migrations/00029_mail_capture.sql) adds `mail_capture_items` and an independent `mail_inbox_state.capture_revision`. The adapter commits bounded listing metadata and its durable page cursor in one transaction before fetching any source. Existing verified occurrences are backfilled as linked records; active current-generation content exceptions become visible unlinked records. Inbound BCC is excluded from capture metadata.

The observation's source/folder/UID identifies retrieval work, not canonical content. Raw digests still determine verified occurrence identity. New content under an old UID preserves the original canonical message and makes a failed replacement independently visible. Successful ingestion links the observation to its message in the same canonical transaction; a verified cache hit can link an observation without rewriting good bodies. Exact replay does not create another visible record.

Upgrade recovery also records pages saved by older workers before fetching their remaining source entries. The saved page is preserved rather than replaced with a fresh offset listing. A regression verifies that an entry deleted after an old listing still gets a retained 404 observation after upgrade.

A source 404 retains an unavailable observation with `source_disappeared`. Invalid MIME, oversize sources and transient retrieval failures retain safe categories. Failed observations never erase existing canonical mail, shared reading or favorites. Generation/availability/claim checks fence writes, and inbox-before-observation locking follows canonical ingestion's order. Capture changes publish the existing commit-bound content-free refresh hint.

## API and Mail behavior

`GET /api/v1/inboxes/{id}/mail-capture?folder=inbox&limit=25` applies the existing Go session/MFA/current inbox-read boundary. Administrators can inspect retained observations in inactive inboxes; members need an active assigned inbox. The [contract](../../api/mail-capture.yaml), included in OpenAPI 0.18.0, returns bounded envelope summaries, date, reported size, pending/unavailable state and a safe reason. Provider folder/UID, credentials and storage paths are not returned.

Pending entries have **separate pagination and totals** from canonical conversations. Signed cursors bind actor/inbox/physical folder/limit/capture revision, expire after 15 minutes and reject changed state. Canonical conversation/reader snapshots and counts retain their scope. Capture entries do not accept read, favorite or folder actions; these begin only with verified content. This implements provisional-list behavior without inventing canonical messages or changing their immutable identity.

[CaptureList](../../frontend/src/features/mail/capture-list.tsx) appears above ordinary conversations for the current physical folder, outside search and Favorites. Each native disclosure shows available subject/sender/date and explains pending content or failure. Missing fields use localized fallbacks. Recovery removes the provisional entry after commit. The region revalidates on local refresh hints and visible 15-second polling, with independent Previous/Next pages and explicit stale-page recovery. Authority failures clear private inbox content; navigation aborts obsolete requests. English/Brazilian Portuguese, shared tokens, keyboard disclosures and narrow layouts are retained.

## Verification

Synthetic checks use a disposable PostgreSQL/Redis installation in one isolated loopback namespace, read-only source/toolchains, an empty allowlisted environment, bounded CPU/memory/process/file size, scratch-only writes and no external network. No real provider operation or application-data mutation was performed by these tests.

- Full providers, mail and Hostinger-client packages passed: **99.080 s / 107.992 s / 0.005 s**. Focused capture/recovery tests additionally exercise committed observations before retrieval, retained 404/MIME failures, canonical linking, recovery, current read authority and actor/folder/revision-bound pagination. An initial fixture incorrectly treated another assigned member as unassigned; its membership is now explicitly removed before asserting denial.
- Frontend route generation/TypeScript, scoped ESLint and catalog/ICU checks passed (**924 messages per locale**). The initial six-case browser run passed four cases and failed two because the test used the wrong locale-cookie name; the fixture now uses `roostmail-locale`.
- The final Turbopack browser aggregate passed all **six desktop/mobile cases (16.1 s)**. A preceding six-case webpack run passed (24.1 s), but its visual captures bypassed the project's Turbopack-only Tailwind loader; they are not evidence of final typography. The correct sandbox mounts source/dependencies at their actual workspace paths and runs the normal Turbopack server. A bounded confirmation covers Portuguese/dark desktop and 320px layout after constraining long summary text. The scoped mechanical UI detector returned `[]`. Earlier Go attempts used a non-executable scratch mount and did not run tests; the executable scratch sandbox corrected that setup before the passing package checks.
- The final two-case Portuguese/dark confirmation passed (**9.4 s**); both captures were inspected together with the actual DM Sans typography and no horizontal overflow. The production Turbopack build, including TypeScript and page generation, passed. Focused provider/mail/client Go vet and whole-Go compilation passed; the final capture regressions passed again after bounding optional metadata (**2.234 s**). All **335 relative file links** across the nine changed notes resolved, and scoped whitespace checks passed.

Live delivery, public HTTPS callbacks and remote recovery remain separate verification. This feature accounts for mail after it is enumerated; it cannot recover bytes deleted before observation/download.

## Implementation locations

- [Provider capture/checkpoint/link handling](../../backend/internal/providers/hostinger_capture.go), [scan](../../backend/internal/providers/hostinger_scan.go) and [content exceptions](../../backend/internal/providers/hostinger_content.go)
- [Authorized capture query](../../backend/internal/mail/capture.go), [HTTP handler](../../backend/internal/mail/handler.go) and [atomic canonical ingestion](../../backend/internal/mail/ingest.go)
- [Provider regressions](../../backend/internal/providers/hostinger_capture_test.go), [authority/pagination regressions](../../backend/internal/mail/capture_test.go) and [browser journeys](../../frontend/e2e/mail-capture.spec.ts)

## Related notes

- [Reliability proposal](mail-reliability-plan.md)
- [Visibility investigation](mail-visibility-review.md)
- [History progress and recovery](hostinger-history.md)
- [Mail API](../features/mail-api.md)
- [Mail data model](../architecture/mail-data-model.md)
