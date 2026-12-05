---
title: Mailbox Copy Animation Proposals
type: subject
status: implemented
tags: [product, design, mail, motion]
---

# Mailbox Copy Animation Proposals

## Purpose

Compare three owner-requested animation mocks for the Mail sidebar's copy-address action. The [interactive comparison](../../design/mailbox-copy-animations.html) preserves the neutral palette, DM Sans, padded identity hover and folder alignment. The owner selected **Ícone**, now implemented in the application; the other two alternatives remain unselected.

## Alternatives

| Name | Feedback |
| --- | --- |
| Ícone | A small copy icon beside the mailbox name fades into a check, then returns. The address stays visible. |
| Traço | A thin line draws beneath the address, holds briefly and fades. Identity text stays visible throughout. |
| Selo | A centered check briefly covers the identity inside the existing button, then reveals the address again. |

Clicking or activating the identity with Enter/Space replays the selected animation. Each sequence lasts 1.1 seconds by default, and repeated activation cancels the earlier sequence before restarting. Optional host design controls adjust duration from 0.7 to 1.6 seconds. There is no visible success text or autonomous playback. Reduced motion replaces scaling/translation/drawing with opacity-based feedback.

The fragment simulates feedback locally and does not write to the clipboard or call an API. It remains comparison history, separate from the selected application implementation.

## Selected implementation

[InboxFolders](../../frontend/src/features/mail/mail-workspace.tsx) implements Ícone with Lucide Copy/Check icons and a 1.1-second Web Animations sequence. The copy icon fades out as the check appears, holds briefly and returns to its original state. The address stays visible, success adds no visible text or layout movement, and a localized visually hidden status announces success to assistive technology. [Scoped styles](../../frontend/src/features/mail/mail.module.css) reserve room beside the mailbox name without reducing the domain line's width.

Animation starts only after `navigator.clipboard.writeText` resolves successfully. New activations cancel previous animations; request sequencing ignores older completions. Address changes and unmounting invalidate pending feedback and cancel running animations. Clipboard failures retain retry/manual-copy guidance and show no success check. Reduced motion removes scaling while retaining the opacity feedback. The existing padded hover and keyboard focus remain intact. No dependency or backend contract changes are introduced.

## Verification

Selected implementation verification on 2026-12-04:

- Focused Chromium journeys passed on desktop English/light and 320px Brazilian Portuguese/dark: real clipboard contents, check timing and return, Enter/Space, repeated activation, denied clipboard/retry, reduced-motion keyframes, stable button geometry and stale completion after mailbox switching. Captures under `/tmp/roostmail-copy-icon-implemented/` were inspected. The first mobile attempt opened navigation before mailbox loading settled; waiting for loaded identity before opening the drawer made the complete mobile journey pass.
- ESLint, Next.js route generation/TypeScript and catalog parity/ICU passed (659 messages per locale at execution). The focused UI detector returned no findings. Host Node 24.18.0 retains the declared-minimum 24.22.1 engine warning. No production build was run.
- The existing long-mailbox desktop/mobile sidebar tests failed before reaching identity assertions because `openPreferences` could not open the concurrently changing Preferences panel. This run is not recorded as passing. The address selector now selects the address span independently of the added decorative icon span; complete suite validation remains pending the Preferences fixture correction.

The fragment's JavaScript syntax and literal markup checks passed. The focused mechanical UI detector returned no findings. Chromium checks exercised all three variants at 736px and 320px, including pointer/Enter/Space activation, repeated activation with at most two active animations, no horizontal overflow, and opacity-based reduced motion. No runtime errors occurred. Light desktop and dark mobile captures were inspected under `/tmp/roostmail-copy-animation-review/`. These checks simulate animation feedback; they do not verify a real clipboard write. Other browsers, physical devices and full screen-reader behavior remain unverified. No backend, provider or production-build checks were run for these unselected visual proposals.

## Related notes

- [Product index](index.md)
- [Mail navigation](../features/mail-navigation.md)
- [Visual identity](visual-identity.md)

## Sources

The owner's request for three animations, current Mail identity styles and the existing clipboard behavior define this focused comparison.
