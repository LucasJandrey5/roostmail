---
title: Private Attachment Storage and Downloads
type: subject
status: implemented
tags: [platform, attachments, storage]
---

# Private Attachment Storage and Downloads

## Purpose and decision

Make original email attachments downloadable with current inbox read permission. The owner accepted the download proposal on 2026-12-04: keep previews limited to images, retain compact cards and provide downloads for documents and images. [The decision](../decisions/attachment-original-downloads.md) selects private persistent local storage for this installation; S3-compatible storage is a future adapter, not a dependency.

## Reader behavior

[AttachmentCards](../../frontend/src/features/mail/attachment-cards.tsx) keeps supported image thumbnails and their larger modal. Every attachment has a separate Download action. Document cards show a file icon, name, concise type such as PDF/PPTX and size, without an unavailable-preview warning. Image preview failure or ineligibility does not disable downloading.

[AttachmentDownload](../../frontend/src/features/mail/attachment-download.tsx) initially reads local readiness without scheduling work. A ready file uses a normal browser link and the server's attachment disposition. Missing old files require explicit preparation, with inline pending/error/unavailable states and bounded retry. The client polls pending state every two seconds up to 60 times, then offers another explicit attempt; it never fabricates a percent complete. Preparation does not automatically start a later download. Ready focus is restored to the file action. Unmount/selection changes abort requests, including before a CSRF-protected mutation can be sent. Files do not become React blobs or enter browser storage. Download/preview controls are siblings, with paired English/pt-BR catalogs and existing themes.

## Source extraction and new mail

[ParseMIME](../../backend/internal/mail/mime.go) still prepares the safe local reader and image derivatives. [Original extraction](../../backend/internal/mail/attachment_originals.go) separately walks MIME leaves in depth-first `part-N` order, decoding transfer encodings without charset conversion. This matters because the pinned reader converts `text/*` bodies into UTF-8; persisting its reader body would alter some original text attachments. Original payload bytes, including empty files, are preserved. Encoded filenames remain metadata, never storage paths. Extraction does not unzip archives or interpret documents.

The legacy byte-buffer MIME entry retains its 25 MiB RFC822 ceiling. Hostinger now uses [retained streamed originals](mail-original-capture.md), defaulting to a 64 MiB raw cap. Original attachment extraction independently bounds aggregate decoded attachment output to 25 MiB, depth to 20 and leaves to 200; normal ingestion permits at most 100 attachments. Existing raster-preview limits are independent. An extraction/storage failure leaves explicit file error state without erasing an otherwise readable body or existing valid file.

[Ingest](../../backend/internal/mail/incoming.go) validates input, stages files outside its short transaction and then rechecks source/connection generations. [Persistence](../../backend/internal/mail/attachment_downloads.go) matches part ID, filename, type and content ID against the local attachment before committing object references. Actual stored size/hash are separate from legacy reader-derived metadata size. New Hostinger history/received sources save originals while their bytes are already available; no extra provider call is required. Reingestion preserves an existing local file.

## Storage and consistency

[mailfiles](../../backend/internal/mailfiles/store.go) provides the local adapter through the consumer-owned `mail.FileStore` interface. Generated opaque 64-hex keys identify private flat files. PostgreSQL stores object key, SHA-256, actual size and error state; these internal fields never enter message JSON. PNG derivatives remain bounded PostgreSQL values under [the image-preview feature](../features/attachment-previews.md).

The adapter uses a rooted directory, bounded payloads, exclusive temporary files, fsync and atomic rename, with an installation filesystem lock across writers. It counts retained file bytes before each write, stops at 100,000 blob/temporary objects, and checks a filesystem free-space reserve. Defaults are a 10 GiB retained-byte quota and 256 MiB free reserve. Capacity exhaustion preserves existing originals; it does not silently evict them. The current accounting scans directory entries on writes; large-directory throughput and production sizing require measurement. The initial adapter targets the Linux Compose deployment and uses filesystem locking/statfs.

[Outgoing compose files](../features/composer-attachments.md) reuse this volume/adapter; their metadata and immutable draft/outgoing references are included in cleanup protection. A ready database reference is published only after durable file creation. An unsuccessful database commit may leave an unreferenced file, reclaimed after a 24-hour staging grace. Retained raw-message references also protect their objects during deletion and orphan scans. Deleting/replacing an attachment reference queues its old key durably through [migration 18](../../backend/db/migrations/00018_attachment_originals.sql); the worker checks current references before deletion. Cleanup processes at most 100 deletion records and removes at most 100 old orphan/temporary files per hourly pass, with a two-minute execution bound. Recently detached files remain protected until their deletion grace expires. Open download descriptors remain usable across later filesystem unlink.

Source inspection found that the existing composite attachment-to-message FK does **not** cascade message deletion, contrary to the earlier preview note. This delivery preserves that FK: any future message-deletion operation must delete attachment rows first, which queues their objects. No message-deletion endpoint is introduced.

## Old attachments and recovery

[The generalized recovery worker](../../backend/internal/providers/attachment_previews.go) retains the existing `mail_attachment_preview_jobs` table/name and extends it with interactive priority, error reason and update time. One installation-wide leased worker retrieves a source for all matching attachments in a message, coalescing preview/download intent. Explicit download preparation upgrades pending work to the foreground request class; background-only previews retain history priority under the existing fair token budget.

Up to three known Hostinger folder/UID occurrences are considered within a 45-second work context. Each source must match its recorded SHA-256 before parsing; a missing/reused occurrence can fall back to another recorded copy. A changed/deleted original with no valid copy is terminal. Transient provider/storage errors retry up to three attempts with five-second delays; a user can explicitly reset exhausted transient work after a one-minute cooldown. Finalization rechecks lease ownership/expiry, source/connection generations and source/inbox availability. A generation change leaves retryable work rather than accepting stale files. New local files remain readable through later provider disconnects; old missing files require a currently available source.

There are at most 200 active queued jobs. Saturation returns explicit retry guidance and does not claim that missing work was queued. Readiness GETs never insert jobs. Opening a supported image may still schedule its existing preview recovery, which now also saves originals if file storage is configured. No bulk history reset/reimport is needed. Backfill changes attachment derivatives/references only, retaining message identities, body snapshots and read state.

## API and permissions

The [OpenAPI download contract](../../api/attachment-downloads.yaml) adds these operations beneath `/api/v1/inboxes/{id}/messages/{message_id}/attachments/{attachment_id}`:

| Operation | Behavior |
| --- | --- |
| `POST /download-requests` | Current session/MFA, inbox read permission and existing CSRF/Origin protection; returns ready/pending or explicit retry/unavailable state. |
| `GET /download-status` | Current authority and local readiness only; no provider retrieval or queue mutation. |
| `GET /download` | Current authority and local file integrity verification, followed by a bounded native download; no provider request. |

State is `unprepared`, `pending`, `ready`, `retryable` or `unavailable`. Reasons distinguish unconfigured storage, unavailable source, unrecoverable original, retryable retrieval and queue saturation. Pending responses use 202 with `Retry-After: 2`; other reported states use 200. Missing/not-ready binary requests return a controlled 409; denied/foreign resources fail closed. Message metadata optionally exposes a validated same-origin `download_url`, independent of `preview_url`.

Administrators retain access to stored files for inactive/disconnected inboxes. Assigned read-only members can download from active inboxes. A stale link, ID or cached readiness never grants access. Original responses use conservative `application/octet-stream`, sanitized Unicode attachment filenames, `no-store`, `nosniff`, same-origin resource policy and restrictive CSP. Byte ranges are supported; Range errors also retain `no-store`. A two-minute download write deadline overrides the API's normal ten-second bound for this route only. Starting a response does not prove that the browser saved it, and revocation cannot retract bytes already delivered. A missing/corrupt stored object is invalidated for explicit recovery rather than fetched synchronously.

## Deployment, backups and restore

[Local development](../engineering/local-development.md#private-original-attachment-downloads) owns migration/recreation commands. Compose initializes a private `mail_files` volume, mounted read/write by the worker and read/write by the API since [composer uploads](../features/composer-attachments.md). It is separate from PostgreSQL, Redis and keys. Do not run a destructive reset or remove this volume to enable downloads.

Outside Compose, configure an existing private absolute `ATTACHMENT_STORAGE_DIR` in API/worker, accessible with the same storage identity, plus optional `ATTACHMENT_STORAGE_MAX_BYTES` and `ATTACHMENT_STORAGE_RESERVE_BYTES`. Invalid configured limits/path fail startup; an unset directory leaves download storage explicitly unavailable while local mail remains usable. Provide filesystem permissions and disk encryption/backup access appropriate to private mail. No cloud credential is needed.

Back up database metadata and the file volume as one consistent set. For the initial single-server deployment, stop API/worker writers, take the PostgreSQL backup and copy the private volume, then restart services; include the existing credential/key backup procedure independently. Restore both from the same set, preserve ownership/modes and preserve the API/worker write mounts needed for uploads. A database-only restore can retain image derivatives but cannot recreate original files. Missing objects become recoverable only if an authorized valid provider original remains. Do not promise recovery of the screenshot's private files without checking their source availability. [Production deployment](../engineering/production-deployment.md) provides coordinated backup and fresh-project restoration commands, with executed drill evidence in [testing](../engineering/testing.md). Slow-client production-proxy behavior and real provider original recovery remain separate checks.

## Verification

See [download verification](../engineering/testing.md#original-attachment-download-verification) for executed synthetic Go/PostgreSQL/Redis and browser evidence, initial failures and remaining limits. No real message body or provider attachment was used for those tests.

## Related notes

- [Platform index](index.md)
- [Mail API](../features/mail-api.md)
- [Attachment previews](../features/attachment-previews.md)
- [Inbox access](../features/inbox-access.md)
- [Hostinger integration](hostinger-integration.md)

## Sources

- [RFC 6266](https://www.rfc-editor.org/rfc/rfc6266) defines attachment disposition and internationalized filename handling.
- [Pinned go-message v0.18.2](https://pkg.go.dev/github.com/emersion/go-message@v0.18.2) documents automatic transfer-encoding/charset decoding; local dependency source confirms `text/*` conversion.
- The owner-approved proposal and repository source define storage policy, limits, API and lifecycle.
