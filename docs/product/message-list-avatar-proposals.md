---
title: Message List Avatar Proposals
type: subject
status: implemented
tags: [product, design, mail, avatars]
---

# Message List Avatar Proposals

## Purpose

The owner requested a layout preview of decorative sender logos beside conversation rows on 2026-12-04. The [comparison](../../design/message-list-avatar-proposals.html) extends the existing monochrome Mail list, DM Sans, checkboxes, favorites, unread emphasis, timestamps and preview text. The owner subsequently selected **Lateral** for implementation. The application uses that placement in desktop wide/compact lists. The later [Classic mobile choice](mobile-message-list-proposals.md#selected-implementation) supersedes its mobile placement and size; the other variants remain design history.

## Alternatives

| Name | Placement | Tradeoff |
| --- | --- | --- |
| Lateral | A fixed 28px circle after the star, before the sender/text group; vertically centered beside stacked compact content. | Recognizable at a glance and consistent with the reader; the additional column reduces subject/preview space. |
| Junto ao nome | A fixed 20px circle inside the existing sender column, beside its name; subject/preview retain their own compact lines. | Preserves more body width, especially on phones; sender names truncate sooner and the smaller artwork is less prominent. |
| Atual | No avatar, preserving the current list's structure as the comparison baseline. | Retains the most text space, without sender artwork. |

The original preview opens on Lateral. The owner originally selected Lateral for both wide and compact lists, superseding the earlier recommendation of Junto ao nome on phones. The subsequently selected Classic mobile layout now uses 40px avatars inside selection targets with right-side stars below 760px; the dimensions in this paragraph describe retained desktop behavior and the original mock. Both original proposed placements retain 44px wide rows and 76px stacked rows. The implemented row button retains those minimum heights; its outer separator adds one pixel. Narrow application rows move the timestamp alongside the excerpt to preserve sender/subject width; narrow split lists keep message-count/attachment metadata accessible without a visible extra column. The split pane has a 320px minimum width to accommodate the additional avatar slot. Initials reserve the same space as a loaded logo, so loading must not shift text. Logos identify the visible sender's domain, not the inbox's email provider, and never indicate verified identity. Repeated Hostinger senders show the same logo; other synthetic senders demonstrate initials.

The prototype includes a wide list and a 388px compact-list example. Below 540px it shows only the responsive main example. Coarse-pointer controls have 44px targets, with tighter toolbar gutters to fit 320px. Product UI copy is English; Portuguese alternative names belong to the design comparison. The application retains its English/Brazilian Portuguese catalogs.

## Implementation status and locations

The implemented lateral list lives in [MailWorkspace](../../frontend/src/features/mail/mail-workspace.tsx) and [Mail styles](../../frontend/src/features/mail/mail.module.css). The [sender-avatar feature](../features/sender-avatars.md) is reused by the reader and list. The client builds only the exact existing inbox/message avatar route from validated UUIDs: the latest message for browsing and the matched message for search, independent of the starred message. Missing/invalid references retain initials. Intersection/visibility observation starts and cancels list image work; a shared four-request pool bounds reader/list traffic. Existing Redis logic coalesces background domain work. No API contract, backend route, migration or provider call was added.

The comparison uses the public Hostinger favicon, embedded at its original proportions, and bundled DM Sans with its font license. It uses synthetic message content and makes no mail/provider API calls. Checkbox selection, stars and selected rows are local mock states. Optional host controls switch loaded logos to initials. Disabled pagination and selection-options controls do not imply working product actions. The comparison does not open messages, mark them read or send anything.

## Local preview

The original comparison was served at [http://localhost:3116/](http://localhost:3116/) using the visualization renderer's `--serve --port 3116` command with the existing fragment. This temporary loopback-only process serves the rendered preview while running; it is separate from the application on port 3100 and does not expose the repository directory. A local HTTP check returned 200 and confirmed the expected comparison on 2026-12-04.

## Verification

The local comparison is rendered through the visualization runtime. Chromium checks cover all three alternatives at 736px and 320px in light/dark themes, including image decoding, row heights, viewport containment, local select-all/reset and keyboard star toggling. Review captures and results are under the ignored `.cache/list-avatar-preview/` directory. The first review confirmed row heights and artwork; subsequent touch-target adjustment exposed a 320px toolbar overflow, repaired with narrower gutters. The initial failed confirmation is not passing evidence. The corrected final run passed all 12 renders with no horizontal overflow, broken images or uncaught JavaScript errors; 44px coarse-pointer target bounds, local controls and the 44px/76px row heights also passed. Light/dark desktop and mobile captures were visually inspected.

The targeted layout detector returned no findings. No application build, backend suite, live mailbox inspection or provider delivery test is required for this design-only change. The subsequent application integration passed 14 list and ten reader browser cases, scoped ESLint, TypeScript and the frontend production build; see [implementation verification](../engineering/testing.md#lateral-list-sender-avatars). Actual live logo coverage and assistive-technology behavior remain unverified.

## Open questions

Lateral is selected and implemented. The owner subsequently rejected the dot beside the avatar and requested [unread-indicator alternatives](unread-indicator-proposals.md); the final selection is a background-only unread state, implemented without the dot or an avatar outline.

## Related notes and sources

- [Product index](index.md)
- [Mail navigation](../features/mail-navigation.md)
- [Sender avatars](../features/sender-avatars.md)
- [Frontend structure](../architecture/frontend.md)
- [Design reference](../../DESIGN.md)
- [Hostinger public favicon](https://www.hostinger.com/favicon.ico)

The owner's request and incumbent list components supply the product requirements. The selected Lateral desktop placement and subsequent Classic mobile layout are accepted, implemented decisions. Unselected alternatives remain design recommendations.
