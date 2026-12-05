---
title: Attachment Card Proposals
type: subject
status: implemented
tags: [product, design, attachments]
---

# Attachment Card Proposals

## Purpose

Replace the reader's text-only attachment list with recognizable file cards. The owner requested several mocks and a preview feasibility investigation on 2026-12-04, then selected **Miniaturas** with smaller Gmail-like cards. [The decision](../decisions/attachment-cards.md) records that selection. The owner subsequently requested implementation. The [running feature](../features/attachment-previews.md) now supplies compact cards and authorized raster derivatives, including bounded recovery of old Hostinger previews.

## Alternatives

The original comparison offered these three alternatives. The [interactive mock](../../design/attachment-card-proposals.html) now opens directly on the selected compact Miniaturas direction:

| Name | Structure | Tradeoff |
| --- | --- | --- |
| Compacto | File icon, filename, type/size and preview affordance in a horizontal card. | Smallest footprint; identifying the image requires opening it. Can retain its structure with metadata alone. |
| Miniaturas | Contained image above filename and type/size; the entire card opens the preview. | Selected, with a smaller footprint requested by the owner. |
| Híbrido | Small contained thumbnail beside filename/type/size, with a labeled preview action below. | Considered but not selected. |

## Selected mock

The revised mock uses 180px-wide cards with an 84px thumbnail region and a compact footer. These dimensions are the current design iteration, not a measured copy of Gmail. Cards keep their width instead of stretching across half the reader; a wrapping grid shows as many as fit with 12px gaps. There is no separate repeated Visualize row in the available state. An image-type icon accompanies the filename, and type/size remain visible below. Long filenames use one-line ellipsis with the full filename in the accessible button name, tooltip and expanded preview. The preview itself retains its larger viewing area.

The review now shows only the selected direction, removing the carousel and its reserved empty space. The same compact layout is now implemented in the reader; the mock remains illustrative design history. The [Gmail attachment help](https://support.google.com/mail/answer/30719?co=GENIE.Platform%3DDesktop&hl=en) informs the familiar click-to-preview interaction; local tokens, typography and permissions remain authoritative.

Each version uses the screenshot's `b62bf5fb.png` (45,133 bytes) and `assi.png` (185,923 bytes). Human-readable sizes use explicit binary units: 44.1 KiB and 181.6 KiB, localized in the preview. The mock's image artwork is synthetic, code-drawn illustration, not the private attachment content. A visible label identifies illustrative previews. Activating a card opens a local expanded view; Back or Escape restores the cards and focus to the opener. No real file is retrieved or downloaded.

The mock retains DM Sans, neutral light/dark roles, 6px corners and Lucide icons. Cards wrap onto additional rows on narrow screens and keep essential metadata visible without hover. Optional host design controls expose available/loading/unavailable/error preview states, spacing and a long filename. Loading/unavailable cards retain metadata without an active preview action; error cards support a simulated local retry. These are design demonstrations, not API-backed states. The source fragment is response content, not an application route.

At the owner's request, the existing visualization was also rendered for local browser review with the current `visualize` skill's `scripts/render.py`. The temporary loopback server uses `http://localhost:3101/`; it is available while that renderer process remains running and renders the current source on each request. An ignored standalone export is generated at `.impeccable/mocks/attachments/index.html`. The fragment above remains the editable source. The standalone wrapper supplies local preview interactions; optional host design controls are not available there.

## Original feasibility findings

Before implementation, the screenshot matched the metadata-only reader and existing documentation. The following findings record that stage:

- [MessageReader](../../frontend/src/features/mail/message-reader.tsx) previously rendered names, MIME types, byte sizes and a metadata-only notice. [Reader styles](../../frontend/src/features/mail/reader.module.css) previously implemented a divided text list.
- [The attachment API schema](../../api/mail.yaml) originally exposed a scoped local ID, filename, content type, byte size and content ID, without bytes or a URL. [The service types](../../backend/internal/mail/types.go) match that contract.
- [Hostinger scanning](../../backend/internal/providers/hostinger_scan.go) already retrieves bounded original messages before calling [ParseMIME](../../backend/internal/mail/mime.go). The parser originally read attachment parts into memory for metadata, then discarded their bytes. [Ingestion](../../backend/internal/mail/ingest.go) originally persisted metadata only, leaving no stored image for a thumbnail.

The original conclusion was that cards could use existing metadata immediately, while real PNG previews needed backend work. Native browser image rendering can display a supplied PNG through an image source; it cannot recover bytes from metadata. See the [image element documentation](https://developer.mozilla.org/en-US/docs/Web/HTML/Reference/Elements/img). No provider API addition appears necessary for future Hostinger ingestion because the existing original-message path already yields those parts. This is a source-based inference, not a live provider validation.

## Implemented delivery

[AttachmentCards](../../frontend/src/features/mail/attachment-cards.tsx) implements the selected geometry in the actual reader. [Migration 17](../../backend/db/migrations/00017_attachment_previews.sql), bounded MIME rasterization, an authorized PNG route and a single background Hostinger recovery lane supply real PNG/JPEG/GIF derivatives. Only passive PNG derivatives are persisted in PostgreSQL; original file storage/downloads, PDF/Office viewing and CID body-image resolution remain pending. The original storage-adapter question is not resolved by this derivative cache. [The feature note](../features/attachment-previews.md) records exact limits, authority, old-message recovery and lifecycle. [Implementation verification](../engineering/testing.md#attachment-cards-and-preview-verification) is separate from the mock-only evidence below.

## Mock verification

The initial comparison was checked in Chromium across all three alternatives at 736px and 320px in both themes (12 renders). All 24 file-preview openings passed, including Enter activation, Back/Escape dismissal and focus restoration. All 48 preview-state checks passed, including simulated retry, unavailable/loading actions and long filenames, without horizontal page/product overflow or uncaught JavaScript errors. The embedded licensed DM Sans font loaded successfully. Desktop/mobile cards and the expanded preview were visually inspected in one bounded round; no visual corrections were required.

The fragment's JavaScript syntax check and focused mechanical design detector passed; the detector returned no findings. Relative documentation links and changed-file whitespace were checked. Local captures and the temporary review harness/results live under `/tmp/roostmail-attachment-review/`; they are verification evidence, not a committed test suite. Optional Tweak controls were exercised with a local helper stub; host-panel interaction itself remains unverified. Application builds, backend tests, live provider actions, other browser engines and full assistive-technology verification were not run for this mock-only change.

The initial local HTTP preview returned HTTP 200 on port 3101. A Chromium check through `http://localhost:3101/` confirmed carousel navigation and attachment-preview opening without JavaScript errors. The local-development note remains accurate: this separate temporary preview does not change the application server on port 3100.

The selected compact mock subsequently passed six live HTTP Chromium cases at 320px, 390px and 736px in both themes. Cards measure 180px by 138.5px with an 84px thumbnail region; their width does not expand to fill the reader. All 12 keyboard preview openings/returns and 24 preview-state checks passed, including long-name tooltips/accessibility labels and simulated retries, with no page/product horizontal overflow or JavaScript errors. The comparison carousel is absent. Desktop/light and mobile/dark captures were visually inspected in one bounded round. The standalone export was refreshed, JavaScript syntax passed, and the focused mechanical detector returned no findings. Local evidence remains under `/tmp/roostmail-attachment-review/`.

## Related notes

- [Product index](index.md)
- [Reader](../features/mail-reader.md)
- [Attachment storage](../platform/attachment-storage.md)
- [Mail API](../features/mail-api.md)

## Sources

The owner's screenshot/request and subsequent Miniaturas selection, the linked local reader/schema/parser/ingestion/scanner files, the current reader/storage notes and the linked browser documentation inform this direction. The selected card layout and bounded raster-preview pipeline are implemented. Original-file storage/downloads and broader document previews remain pending.
