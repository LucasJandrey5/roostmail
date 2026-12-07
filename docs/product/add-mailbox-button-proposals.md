---
title: Add Mailbox Button Proposals
type: subject
status: proposed
tags: [product, design, hostinger]
---

# Add Mailbox Button Proposals

## Purpose and scope

On 2026-12-07 the owner rejected the centered Add mailbox button in Hostinger connection details and requested three mocks to choose from. [The interactive comparison](../../design/add-mailbox-button-proposals.html) preserves the supplied Connections header, tabs, first mailbox card and observed status/count reference data. Only the add action's placement and visual emphasis vary. The owner has not selected an option; none of these alternatives is applied to the application yet.

## Alternatives

| Name | Placement and appearance |
| --- | --- |
| 1 · Ação à direita | Compact filled button with Plus at the right edge of the mailbox heading; count stays beside the heading. |
| 2 · Ação discreta | Unframed Plus and Add action immediately beside the heading and count. |
| 3 · Ação na lista | Full-width add row beneath the existing mailbox card, with a Plus, short explanation and arrow. |

All three retain the monochrome light/dark palette, embedded licensed DM Sans and Lucide icons. Controls remain keyboard accessible and adapt at 320px. The carousel shows one complete design at a time. Each action locally previews the same external Hostinger creation guide and manual discovery button; the simulated result is explicitly marked as a demonstration. No preview reads a provider, opens an external panel, saves credentials or creates a mailbox. The application's [dedicated setup page and manual discovery](../platform/hostinger-integration.md#mailbox-creation-in-hostinger) remain implemented independently of this pending visual choice.

## Verification

Six isolated Chromium renders covered all three alternatives at desktop/light (1024px) and mobile/dark (320px), with no horizontal overflow or uncaught script errors. Carousel navigation, guide opening, simulated discovery and back/focus restoration passed. The first mobile check exposed wrapping in the toolbar/header; the responsive layout was corrected. Captures were inspected together; the final shared mobile stage height prevents carousel jumps, and reduced tab gaps keep the existing navigation together. The preview renderer's external icon request was intercepted with locally installed Lucide icons; no network access or provider operation was performed. The mechanical detector, whitespace and relative file links were checked. Ignored evidence is under `.cache/hostinger-discovery/ui/`.

## Related notes

- [Product index](index.md)
- [Connections layout proposals](connections-layout-proposals.md)
- [Inbox access](../features/inbox-access.md)
- [Hostinger integration](../platform/hostinger-integration.md)

## Sources

The owner's screenshot and three-option request define the scope. Existing provider components and [visual identity](visual-identity.md) supply the incumbent layout, fonts and palette. Labels use Brazilian Portuguese to match the supplied screen; production interface copy remains in the English and Brazilian Portuguese catalogs.
