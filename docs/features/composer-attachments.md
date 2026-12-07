---
title: Composer Attachments
type: subject
status: implemented
tags: [features, mail, composition, attachments]
---

# Composer Attachments

## Scope and policy

Composition stage 5 adds private outgoing files to the [formatted composer](composer-formatting.md) and [individual drafts](mail-drafts.md). The owner authorized this increment after stage 4. Files can be added, removed, retried, downloaded and retained across saved-draft reloads and sender/conflict copies. Scheduling remains excluded.

The initial application limits are **20 files, 5 MiB per file and 10 MiB aggregate decoded bytes**. Empty files are supported. Filenames must be nonblank UTF-8, at most 255 bytes, without control characters or path separators. Duplicate filenames are allowed; identities are generated UUIDs. These are RoostMail limits, not a statement of a provider API guarantee. The official Hostinger Mail support table currently publishes 25 MB outgoing attachments and 35 MB complete outgoing messages; its public send schema has no attachment count/array bound and no remote draft/upload endpoint. The conservative application cap leaves room for base64/body overhead and the installation's separate 25 MiB RFC822 ingestion ceiling. Tenant plan/rate restrictions still apply.

## User flow and recovery

A discreet paperclip-only button beside Send in the fixed footer opens the native multiple-file picker directly. Its accessible name and tooltip remain localized. Upload limits are available as an accessible description and validation feedback instead of a permanent visible instruction row. The composer saves its draft identity before starting the first upload. Files upload one at a time, with browser-reported percentages when total length is available, otherwise an indeterminate uploading message. Upload completion waits for the server response; pending membership is then saved through the normal serialized draft lane. Errors expose Retry and Remove. Retry uses the same file UUID and bytes, including after a lost response; the server does not create another retained object for an acknowledged replay.

Minimizing keeps uploads running. Pending/failed files block sending, sender changes, window close and replacement by another draft, with a localized explanation and a Remove action. A hard navigation/reload warns while pending files exist. Leaving the Mail workspace cancels unconfirmed uploads; pending `File` objects live only in memory and must be selected again after a reload/navigation. Confirmed draft membership and its bytes survive window closure, reload and another authenticated device. The temporary tab buffer stores only private IDs/filename/size metadata and content operations, never file bytes or credentials; failed membership saves retain this metadata for retry.

Attachments use bordered cards with a document icon, wrapping filename/download, filename extension, size and a separate Remove action. Upload cards retain the filename and size, show a native determinate/indeterminate progress bar with announced status, and expose Retry/Remove on failure. Downloads use native browser handling rather than React blobs; a membership save must finish before the new link is enabled. Removal saves the new ordered membership with the existing revision/CAS rules. Sender/conflict copies reuse the same immutable files owned by that user; removing/discarding one copy does not detach another. The new inbox still requires active send permission. Other users, including administrators, cannot adopt/download another owner's staged files or private drafts.

The interface preserves existing neutral tokens and the scrolling window/footer. The compact minimum body height keeps the first attachment card visible in the verified desktop/mobile window; larger file lists remain scrollable. Adding files brings the latest card into the visible composer content without moving the fixed footer. Attachment controls use visible focus, names, 44px coarse-pointer targets, announced progress/errors and English/Brazilian Portuguese catalogs. Files are downloaded, never embedded as active editor content. Inline/CID images and attachment previews in the composer are outside this increment.

## API and data model

[Migration 24](../../backend/db/migrations/00024_compose_attachments.sql) adds `mail_compose_files`, with owner, original inbox/draft, immutable upload UUID, filename, opaque storage key, SHA-256, actual size and creation time. Ordered `attachment_ids` arrays on drafts and outgoing intents are bounded to 20. Internal keys/hashes never appear in the API. The application canonicalizes UUID case, rejects duplicate identities and validates every referenced UUID against the current owner and aggregate limit before binding it; only server code can populate an outgoing intent's file references.

[OpenAPI 0.17.0](../../api/openapi.yaml) extends draft input/output with optional ordered `attachment_ids` and output attachment metadata. An explicit empty array removes membership. Omission/null cannot erase an existing nonempty membership through an older client. Both text/document and attachments participate in immutable mutation replay and CAS. Discard clears membership along with private message fields. Previously saved drafts and queued intents default to no attachments.

The new route is `/api/v1/inboxes/{id}/drafts/{draft_id}/attachments/{attachment_id}`:

| Method | Behavior |
| --- | --- |
| PUT | Exactly one multipart `file`, at most 5 MiB plus a 64 KiB envelope; current session/MFA, CSRF/Origin, active send grant and draft owner. The draft must already exist and be active. Same ID/name/bytes replays safely; a changed upload under that ID conflicts. |
| GET | Native download of a file currently attached to the authorized private draft. Rechecks active send authority/owner, verifies local size/SHA-256, uses octet-stream/attachment disposition, no-store, nosniff, same-origin policy and restrictive CSP. No provider request. |

Uploads authorize before consuming the body, stage the private file outside a short transaction, then recheck current grant, draft ownership and active state before publishing metadata. A denied or failed commit can leave an unreferenced staged object for bounded cleanup. File creation alone does not attach it: draft membership is a separate versioned save. Upload progress is browser-to-RoostMail progress, not remote delivery.

## Storage, cleanup and dispatch

The existing [private local file adapter](../platform/attachment-storage.md) retains original bytes with opaque generated keys, exclusive staging/fsync/rename, quotas, object-count/free-space bounds and integrity-checked reads. Uploads require **API and worker write access** to the existing private `mail_files` volume; no public directory, new cloud credential or separate storage service is introduced. This intentionally replaces the earlier API read-only mount. The coordinated database/volume backup procedure still applies.

The file worker preserves references from received attachments, compose-file metadata and pending deletion records. Up to 100 unreferenced compose metadata records older than 24 hours are removed in an hourly pass; deletion queues use the existing additional 24-hour object grace. Draft binding shares an advisory lock with this cleanup so adopting a staged file cannot race its deletion. Active copies and immutable outgoing references retain their files. Submitted/uncertain intent retention remains unchanged and has no automatic purge; quotas stop new writes instead of silently evicting attachments.

Submitting locks the saved draft revision and atomically records its ordered file IDs on the existing immutable outgoing intent. File bytes/base64 are not duplicated in PostgreSQL's outgoing JSON. Immediately before the existing final grant/generation fence, the worker loads and verifies the referenced private objects and builds the provider attachment payload. Missing/corrupt storage rejects locally with `mail_attachment_unavailable`, no provider call, and an explanation to save a copy and remove/reselect the file. Files are never silently omitted. Lost submission responses reuse the intent; uncertain remote outcomes remain locked and are never automatically resent.

Outgoing parts use `application/octet-stream` with the original filename, retaining binary bytes through local storage/serialization and avoiding the `text/*` charset/line-ending path observed in stage 1. This is a conservative MIME strategy, **not new live proof of provider byte preservation**. The earlier single authorized live text attachment changed LF to CRLF; another live comparison, maximum-size behavior and recipient-side opening remain unverified. This stage uses synthetic traffic and does not send another real email.

## Code and verification

- [Upload/download/dispatch preparation](../../backend/internal/mail/compose_attachments.go), [draft membership](../../backend/internal/mail/drafts.go), [outgoing identity](../../backend/internal/mail/outgoing.go), [provider worker](../../backend/internal/providers/hostinger_outgoing.go), [cleanup](../../backend/internal/mail/attachment_downloads.go).
- [Attachment controls](../../frontend/src/features/mail/composition/draft-attachments.tsx), [XHR upload](../../frontend/src/features/mail/composition/attachment-upload.ts), [session/recovery](../../frontend/src/features/mail/composition/draft-session.ts), [composer](../../frontend/src/features/mail/composer.tsx).
- [Go storage/authority tests](../../backend/internal/mail/compose_attachments_test.go), [HTTP tests](../../backend/internal/mail/handler_test.go), [provider dispatch tests](../../backend/internal/providers/hostinger_test.go), [browser scenarios](../../frontend/e2e/mail-compose-attachments.spec.ts), [combined config](../../frontend/playwright.attachments.config.ts).

[Stage 5 verification](../engineering/testing.md#composition-stage-5-attachments) records actual checks, local integration and remaining limitations. [Card and submission feedback verification](../engineering/testing.md#composer-cards-and-submission-feedback) records the subsequent scoped visual refinement. [Local development](../engineering/local-development.md#composition-stage-5) owns migration and mount recreation. Other browser engines, physical devices, full assistive technology and live provider/recipient byte preservation remain release checks.

### Paperclip action verification

On 2026-12-07, the attachment action moved beside Send as a small icon without a permanent border or visible label. Final full ESLint, route generation/TypeScript, catalog parity/ICU (798 messages per locale) and production build passed. All 18 desktop/mobile attachment and submission-feedback journeys passed (46.6 seconds), including direct native-picker opening from the icon, immutable upload retry, reload/download, pending-file guards and Portuguese/dark 320px layout. Desktop/light and mobile/dark captures were inspected together; existing cards and footer fit. The scoped UI detector returned `[]`.

The initial run exposed the internal visually hidden file input and the new action as duplicate accessible buttons. The input now uses native `hidden`, leaving one accessible action while preserving direct picker activation. The unsuccessful run is not counted as passing. Evidence remains ignored under `.cache/composer-paperclip-final/`. Relative links and whitespace were checked. No backend/provider operation or real send was involved; physical devices and other browser engines were not exercised.

## Sources

- [Hostinger Mail parameters and limits](https://www.hostinger.com/support/4625828-parameters-and-limits-of-hostinger-email/) (checked 2026-12-05).
- [Hostinger public Mail API schema](https://api.mail.hostinger.com/openapi/openapi.json), the retained [stage-1 contract experiment](../engineering/composer-validation.md) and current local transport implementation.
