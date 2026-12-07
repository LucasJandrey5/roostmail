---
title: Mailbox Hover Proposals
type: subject
status: implemented
tags: [product, design, mail, motion]
---

# Mailbox Hover Proposals

## Purpose

Compare three owner-requested ways to reveal the full mailbox address beside a rail avatar. The [interactive comparison](../../design/mailbox-hover-proposals.html) preserves the supplied dark monochrome reference, circular initials, selected account and overlapping unread counts. The owner selected **Cápsula** and removed the original 500 ms opening delay because it felt unresponsive. Cápsula is now implemented in the application; the other alternatives remain comparison history.

## Alternatives

| Name | Appearance | Reveal animation |
| --- | --- | --- |
| Etiqueta | A compact floating address label beside the circle. | 180 ms fade and horizontal slide. |
| Cápsula | A continuous rounded surface extends from behind the avatar. | 220 ms horizontal clip reveal. |
| Cartão | A floating two-line mailbox name and full address. | 200 ms fade, horizontal slide and subtle scale. |

The comparison opens on the selected Cápsula variant. Each mock initially shows the fictional Sales address as a static design preview. Replay closes it and immediately replays the reveal. Moving over any avatar opens its address without an opening timer. A 140 ms closing grace period permits moving into the address. Keyboard focus and click reveal immediately; Escape closes it. Touch toggles the mock preview. Reduced motion disables movement and transitions. Optional host controls adjust reveal duration. Narrow screens wrap the address within the mock window. All data is illustrative; the fragment does not navigate, access mail, call APIs or mutate read counts.

## Local preview

The standalone comparison can be served locally with the installed visualization skill's `scripts/render.py`, passing the absolute fragment path followed by `--serve --port 3102`. While that preview process is running, open [http://localhost:3102/](http://localhost:3102/). This is a separate mock server; it does not change the application on port 3100. A local HTTP request returned 200 on 2026-12-04.

## Selected implementation

[InboxAccount](../../frontend/src/features/mail/inbox-account.tsx) opens Cápsula immediately on mouse entry or visible keyboard focus. A manual native popover places the full address in the top layer, outside the scrolling rail's clipping. Its background reveals horizontally in 220 ms; reduced motion skips that animation. [Mail styles](../../frontend/src/features/mail/mail.module.css) retain shared theme roles, initials, selected treatment and unread badges. Long addresses wrap within the viewport. The decorative overlay repeats the circle without creating another accessible control; the original button retains its complete localized identity/unread label, keyboard focus and navigation. Its native `title` is removed to avoid a second delayed tooltip.

Only one account preview is open at a time. Leaving closes after a 140 ms grace period unless the trigger or its Palette action retains focus; hovering the address cancels closing. Blur, Escape, resize, scrolling, account/address changes and activation dismiss it. Tap still navigates directly; holding on touch reveals the capsule without navigating. The 2026-12-07 [personal inbox-bar follow-up](../features/inbox-navigation-preferences.md) adds the localized Palette action beside the address, opening color and position controls that save personal preferences. Showing the address itself performs no API operation and changes no authority, count or read state. [Mail navigation](../features/mail-navigation.md#mailbox-identity-and-unread-badges) records the selected behavior.

## Verification

On 2026-12-04, focused Chromium checks passed for all three alternatives at 736px and 320px: closed state before 500 ms, pointer reveal after the delay, settled animation, keyboard focus, Escape, address bounds and no horizontal overflow. A narrow touch-enabled check also passed tap toggling, early-leave cancellation and pointer transfer into the reveal. Reduced motion removed transitions and no runtime errors occurred. Desktop Etiqueta/Cápsula and narrow Cartão screenshots were inspected under `/tmp/mailbox-hover-review/`. The scoped mechanical UI detector returned no findings; fragment syntax, literal markup and affected documentation links passed local validation.

The original checks above validate the historical 500 ms comparison. The selected implementation and immediate mock update are verified separately below. Other browsers, physical devices, a full screen-reader audit and production builds remain unverified. No translations, backend or provider behavior changed.

Selected implementation verification on 2026-12-04:

- The final targeted desktop English/light and 320px Portuguese/dark Chromium cases passed: synchronous opening without an opening timer, full long address outside the clipped rail and within viewport bounds, hover transfer, Escape, visible keyboard focus, one preview at a time, reduced motion, unread badges and actual account navigation including touch. No POST requests were issued. Captures under `/tmp/roostmail-account-capsule/captures/` were inspected. The existing badge-refresh and stable-rail regressions also passed in both projects. Earlier mobile fixture runs first waited for an inaccessible heading in the closed drawer, then failed to reopen the drawer after its existing Escape dismissal; the final fixture waits for the mounted account and reopens navigation before keyboard checks. These failed runs are not counted as passing.
- Focused ESLint, route generation/TypeScript and translation parity/ICU checks passed (669 messages per locale). The targeted UI detector returned no findings. Changed frontend files passed Prettier after formatting the test. No production build or backend/provider test was run.
- The served comparison on port 3102 passed immediate pointer-entry/replay and selected-Cápsula checks at 736px and 320px. Documentation links, fragment syntax and whitespace were checked locally.

See [account capsule verification](../engineering/testing.md#mail-account-address-capsule) for the focused command and boundary.

## Related notes

- [Product index](index.md)
- [Mail navigation](../features/mail-navigation.md)
- [Visual identity](visual-identity.md)

## Sources

The owner's supplied avatar-rail screenshot defines the comparison. The subsequent selection of Cápsula and removal of the original 500 ms delay define the implemented behavior.
