---
title: Compose Button Proposals
type: subject
status: implemented
tags: [product, design, mail, navigation]
---

# Compose Button Proposals

## Purpose

Compare three owner-requested refinements of the sidebar Compose button. The supplied screenshot and [InboxFolders](../../frontend/src/features/mail/mail-workspace.tsx) and [Mail stylesheet](../../frontend/src/features/mail/mail.module.css) established the original layout: Compose had a 10px extra horizontal inset relative to folder rows, centered content and a 20px gap below the address. These choices made the action appear detached from the surrounding navigation.

The [interactive comparison](../../design/compose-button-proposals.html) retains DM Sans, neutral light/dark roles, the mailbox identity, folder icons and message totals. All three alternatives align the action deliberately with either the folders or the mailbox identity. The owner selected option 1, **Destaque**, which is now implemented in the application. The other alternatives remain comparison history.

## Alternatives

| Name | Arrangement | Tradeoff |
| --- | --- | --- |
| Destaque | Filled primary action below the address, with the same outer bounds and left icon/text alignment as folder rows. | Clearest primary action; gives Compose more visual weight. |
| Integrado | A quiet action row immediately below the identity divider and above Inbox, sharing the folder alignment. | Stronger integration with navigation; less emphasis than a filled primary action. |
| Compacto | A compact, visibly labeled action beside the mailbox name, with the domain below. | Removes the standalone button band; leaves less space for a long mailbox name. |

The carousel opens on Destaque. Each mock has a 44px Compose target, visible focus and local composition preview with recipient, subject and body. Close or Escape restores trigger focus. On narrow screens the composition preview replaces the sidebar. Folder selection and the copy-check icon demonstration are local visual feedback only. The comparison neither reads nor sends mail, accesses the clipboard nor calls application APIs. Message samples are synthetic; the supplied mailbox identity and counts reproduce the screenshot.

The English-default fixture catalog also includes Brazilian Portuguese; the initial Portuguese preview matches the screenshot. Optional host controls adjust language, button height and radius. Product colors follow the host appearance; reduced motion removes button transitions. These controls do not change application preferences, translations or design tokens.

## Selected implementation

Compose uses the existing primary-button roles: dark fill/light text in light mode and light fill/dark text in dark mode. Its 44px target spans the same width as the folder rows; icon and label share their left alignment. The action sits 16px below the address and 16px above the divider. DM Sans, the Lucide compose icon and existing English/Brazilian Portuguese text are preserved. The same styles serve desktop and the mobile drawer.

The implementation changes only the button class and scoped Mail styles. Existing `can_send` gating, drawer dismissal, recipient focus and composition/navigation behavior are retained. No backend, provider, permission, translation, dependency or shared token changes are involved.

## Verification

On 2026-12-05, Chromium checks passed for all three alternatives at 736px and 320px in light and dark themes (12 combinations). Checks covered carousel navigation, viewport/address containment, loaded icons, 44px Compose targets, local composition, recipient focus, Escape/focus restoration and local folder selection. Reduced motion removed transitions and no runtime errors occurred. Desktop and mobile captures were inspected under the ignored `.cache/compose-button-preview/` directory. The first harness run used an incorrect accessible-name locator for Favorites; that locator was corrected before the successful run. Inspection also found different narrow-stage heights; the comparison now reserves enough space to keep carousel navigation stable.

The scoped UI detector returned no findings. Fragment JavaScript syntax and affected relative documentation links were checked locally. The temporary standalone preview is available on loopback port 3124 while its server runs, independently of the application. This original proposal-only run changed no frontend application source, backend, provider, catalog or shared design token.

For the selected implementation on 2026-12-05, all six focused desktop/mobile Chromium cases passed: Compose placement/recipient focus/drawer dismissal/navigation reset, Portuguese dark narrow rendering and absence of Compose/reply controls for read-only mailboxes. The desktop 1440px and mobile 320px Portuguese dark sidebar captures under `/tmp/roostmail-preferences/` were visually inspected. Targeted ESLint, Prettier, route generation/TypeScript and the scoped UI detector passed. See [implementation verification](../engineering/testing.md#sidebar-compose-destaque). Production builds, live sending, other browser engines, physical devices and full assistive-technology verification were not repeated for this presentation-only change.

## Related notes

- [Product index](index.md)
- [Mail navigation](../features/mail-navigation.md#mailbox-identity-and-unread-badges)
- [Visual identity](visual-identity.md)

## Sources

The owner's screenshot and request define the scope. Focused `ui-ux-pro-max` guidance and the existing monochrome interface inform alignment, interaction feedback and pointer targets. The application's current authorization and Compose behavior remain as documented in Mail navigation.
