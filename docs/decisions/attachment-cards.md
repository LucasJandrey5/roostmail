---
title: Compact Attachment Thumbnails
type: decision
status: accepted
tags: [decisions, frontend, attachments]
---

# Compact Attachment Thumbnails

## Decision

Use **Miniaturas**, the second attachment-card proposal, with smaller Gmail-like cards. The owner selected this direction after reviewing three mocks on 2026-12-04. Keep a contained thumbnail above a compact filename/type/size footer. The full card opens the preview; cards wrap without expanding to fill the reader.

## Rationale and consequences

Thumbnails identify image attachments more easily than the former text list. Compact dimensions keep attachments secondary to the message body. Preserve the existing neutral themes, DM Sans, keyboard focus and per-inbox Go authorization. The implemented preview requires bounded private derivatives and an authorized serving route. The subsequent [original-download decision](attachment-original-downloads.md) selects private local storage without changing the thumbnail layout.

The [selected mock and feasibility note](../product/attachment-card-proposals.md) records the dimensions and local design reference. The owner subsequently requested implementation. [Attachment cards/previews](../features/attachment-previews.md) now implement the compact layout and authorized PNG/JPEG/GIF derivatives. Exact pixel values are the selected refinement, not a claim of Gmail parity.

For this bounded delivery, store only re-encoded PNG derivatives in PostgreSQL alongside attachment metadata through migration 17. This reuses authoritative inbox/message placement and existing database backup/transaction boundaries without requiring another service. That original delivery deferred original files; [original downloads](attachment-original-downloads.md) now use private persistent local storage. Recovery of older previews uses the existing Hostinger originals in a bounded background lane, with digest and generation checks; it never changes personal reading or stored message bodies.

## Alternatives

Compact icon-only cards and the hybrid thumbnail/text layout were considered and not selected.
