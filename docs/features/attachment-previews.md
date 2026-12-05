---
title: Attachment Cards and Image Previews
type: subject
status: implemented
tags: [features, email, attachments, security]
---

# Attachment Cards and Image Previews

## Behavior

The owner selected [compact Miniaturas cards](../decisions/attachment-cards.md) after reviewing the [mock](../product/attachment-card-proposals.md). The reader now displays attachment cards at 180px wide, with an 84px contained thumbnail region and a compact filename/type/size footer. Cards wrap without stretching. Long filenames use ellipsis, with the full name in the accessible name, native tooltip and preview heading. Byte sizes use localized explicit binary units. English remains the default; Brazilian Portuguese has the same controls and states.

Eligible PNG, JPEG and GIF files receive real raster previews; GIF uses its first frame. Clicking a loaded card opens a larger native modal dialog centered horizontally and vertically in the viewport, independently of reader scroll. Clicking the backdrop outside the dialog closes it; clicking the image or interior padding keeps it open. Close, backdrop dismissal and Escape restore the initiating card's focus; Tab/Shift+Tab stay within the modal's available controls. Pending retrieval, unavailable content, loading failure and retry have distinct states. Other file types show file icons and filename/type/size without a preview warning. Every file has an independent [original download](../platform/attachment-storage.md) action; missing/unsupported image previews never disable it. Full image bytes load only when opening the dialog. Expanded message content mounts thumbnails; collapsed messages do not. Preview activity never writes mail reading or changes message snapshots.

## Private preview pipeline

[MIME extraction](../../backend/internal/mail/mime.go) creates passive PNG derivatives through [the bounded raster helper](../../backend/internal/mail/attachment_images.go). It validates decoded format/dimensions before full decoding. Original files, SVG, HTML and document viewers are not embedded. [Ingestion](../../backend/internal/mail/ingest.go) stores the derivatives transactionally with attachment metadata; failed later extraction preserves an existing available preview.

Limits are 8 MiB encoded input per image, 16 million decoded pixels per image, 32 million pixels and 8 MiB derivative output per message. Thumbnail output is at most 320px on its longest edge and 512 KiB; larger preview output is at most 1600px and 2 MiB. Oversized, corrupt and unsupported parts keep metadata with no image. The existing 25 MiB original-message and body/MIME-part bounds still apply. Downscaling preserves aspect ratio/transparency, uses nearest-neighbor sampling, and does not apply JPEG EXIF rotation.

[Migration 17](../../backend/db/migrations/00017_attachment_previews.sql) adds private `thumbnail_png`, `preview_png` and `preview_checked` columns to `mail_attachments`, with output-size/pair constraints. These are bounded PNG derivatives in PostgreSQL, not original-file storage. The subsequent [original-download decision](../decisions/attachment-original-downloads.md) adds a separate private persistent local store for originals. Standard database backups include these derivatives; deleting attachment rows removes their derivatives; message-level jobs cascade on message deletion. The composite attachment FK requires deleting attachments before their message; it does not cascade attachment rows.

## Authorized API and old messages

The optional attachment `preview_url` points to `GET /api/v1/inboxes/{id}/messages/{message_id}/attachments/{attachment_id}/preview`. Only the exact `size=thumbnail` query is accepted; omit it for the larger derivative. The route requires a current session/MFA and rechecks current inbox/message/attachment placement before any cache hit or queue write. Read-only members may preview. Administrators retain access to already stored previews for inactive/disconnected inboxes; fetching missing bytes requires a currently active/available Hostinger source.

[The handler/service](../../backend/internal/mail/attachment_previews.go) returns `200 image/png`, `202` with `Retry-After: 2` for pending work, or `204` for unavailable content. All responses are uncached, with `nosniff` and same-origin resource policy. Filenames/provider URLs are never used as paths. Missing/foreign/revoked resources fail closed. This route exposes derivatives only; [original download routes](../platform/attachment-storage.md#api-and-permissions) are separate.

For existing metadata-only attachments, an authorized request coalesces a durable job per local message. At most 200 pending jobs are queued; the queue is not user-specific because all later byte reads still require current authorization. [The provider worker](../../backend/internal/providers/attachment_previews.go) processes at most one leased job at a time, reuses the existing Hostinger limiter at history priority, and retrieves the stored folder/UID occurrence with a 45-second work timeout and 60-second lease. Its SHA-256 digest must equal the stored occurrence before decoding. Connection/source generations, source availability and lease ownership are rechecked before persistence. A changed/deleted original is terminal; transient retrieval errors retry up to three attempts with five-second delays. Expired leases may repeat safely.

The request only queues work; it never downloads a provider original synchronously. One background original retrieval fills every eligible attachment in the message. Backfill updates attachment derivatives only, preserving body/metadata, favorites, read versions and ingestion snapshots. A removed/changed original or exhausted job leaves an unavailable card. The browser polls at two-second intervals up to 30 responses, then offers retry. Pending state may exceed that window while a queue is busy. The subsequent original-download extension permits an explicit retry of exhausted transient work after a cooldown, while permanent source/digest failures remain terminal.

## Frontend and lifecycle

[AttachmentCards](../../frontend/src/features/mail/attachment-cards.tsx) and its [scoped styles](../../frontend/src/features/mail/attachments.module.css) replace the divided text list in [MessageReader](../../frontend/src/features/mail/message-reader.tsx). The typed client validates preview URLs against the expected local inbox/message/attachment path. Authenticated `no-store` fetches reject redirects and unexpected MIME types, bound accepted blobs, abort on unmount and revoke object URLs. A denied image response clears the selected private reader through its existing denial handler. No attachment image is placed in browser storage or in the sender HTML document.

CID body-image resolution, animated image playback, PDF/Office previews and JPEG orientation handling remain outside this delivery. Original storage/downloads are now implemented separately in [attachment storage](../platform/attachment-storage.md). This does not add attachment sending.

## Verification

[Attachment verification](../engineering/testing.md#attachment-cards-and-preview-verification) records executed Go/PostgreSQL, synthetic Hostinger, API authority, browser/static/build checks and limits. Real Hostinger originals, physical devices, other browser engines and full assistive-technology behavior remain unverified.

## Related notes

- [Reader](mail-reader.md)
- [Mail API](mail-api.md)
- [Local mail data model](../architecture/mail-data-model.md)
- [Local development](../engineering/local-development.md)
