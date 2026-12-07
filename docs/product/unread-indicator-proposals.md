---
title: Unread Indicator Proposals
type: subject
status: implemented
tags: [product, design, mail, reading]
---

# Unread Indicator Proposals

## Purpose

After selecting the lateral sender avatar, the owner rejected the separate unread dot beside it and requested new mockups on 2026-12-04. The [comparison](../../design/unread-indicator-proposals.html) retains the 28px lateral avatar, selection, stars, sender, subject, excerpt and timestamps. It uses synthetic mail and the existing public Hostinger artwork; it does not access or mutate actual mail.

## Alternatives

| Name | Unread signal | Tradeoff |
| --- | --- | --- |
| Tipografia | Stronger sender, subject and timestamp, without a separate marker or changed row background. | Quietest option and no extra width; depends on recognizing text-weight differences. |
| Fundo | Text emphasis plus a stronger neutral row background. | Easy to scan across the whole row; competes more with hover/selection backgrounds. |
| Contorno | Text emphasis plus a neutral outline around the avatar, outside its unchanged slot. | Uses existing identity space; can resemble an avatar selection state. |
| Envelope | Text emphasis plus a closed envelope before the timestamp; read rows use an open envelope. | Explicit shape distinction; consumes metadata width, particularly on phones. |

All four remove the old dot and its grid column. No meaning depends on color alone. The historical comparison opens on Tipografia. The owner first selected Fundo + Contorno, then requested removing the outline; the final selected and implemented option is Fundo only. Existing read-state controls are outside this proposal's scope. Optional host controls switch unread sample rows to read without storing mail state.

## Selected implementation

On 2026-12-07, the owner reversed the background assignment: read message rows use the neutral gray background (`#ededed` in light mode and `#303030` in dark mode), while unread rows use the normal surface and retain stronger sender/subject emphasis. The separate dot and its grid column are removed in wide, mobile and split layouts. Avatars retain their 28px slot without an unread outline. Hover, checkbox selection and read-state controls retain their existing behavior.

Implementation is in [MailWorkspace](../../frontend/src/features/mail/mail-workspace.tsx) and its [stylesheet](../../frontend/src/features/mail/mail.module.css). No backend, API, catalog or provider behavior changes. The application remains on [port 3100](http://localhost:3100/); the original four-option mock is retained as design history.

## Preview and verification

The comparison is served at [http://localhost:3116/](http://localhost:3116/) by the temporary loopback-only visualization renderer, replacing the earlier avatar-placement preview at that port. The original [avatar comparison](message-list-avatar-proposals.md) remains a separate source fragment.

On 2026-12-04, all 16 Chromium renders passed: four alternatives at 736px/320px in light/dark themes. Checks covered carousel navigation, image decoding, absence of the old dot, viewport containment, 44px coarse-pointer targets, local select-all/reset and keyboard stars. Wide/compact sample rows retained 44px/76px heights. Typography/outline desktop and envelope mobile captures were visually inspected. Evidence is under the ignored `.cache/unread-indicator-preview/` directory. The layout detector returned no findings; HTTP 200 on port 3116 and all 473 relative links across the affected notes were verified. The temporary preview server runs independently of the verification command.

The original 16 renders cover the design preview. Application verification is recorded in [testing](../engineering/testing.md#background-only-unread-indicator), with the later reversal verified in [read-message gray backgrounds](../engineering/testing.md#read-message-gray-backgrounds). Actual sender identity and assistive-technology behavior remain outside these synthetic checks.

## Related notes and sources

- [Product index](index.md)
- [Lateral sender-avatar selection](message-list-avatar-proposals.md)
- [Mail navigation](../features/mail-navigation.md)
- [Sender avatars](../features/sender-avatars.md)
- [Design reference](../../DESIGN.md)

The owner's screenshot/request and incumbent Mail components supply the layout context. Fundo with gray read rows is the current accepted and implemented choice; the other alternatives remain design history.
