---
title: Visual Identity Reference
type: subject
status: implemented
tags:
  - product
  - design
  - frontend
---

# Visual Identity Reference

## Purpose

Provide a self-contained HTML reference for the email workspace and its reusable visual language. At the project owner's request on 2026-12-02, the monochrome visual language is also applied to the initial Next.js setup screen. The standalone prototype remains the visual reference; the owner subsequently requested applying its inbox structure to the running workspace. The product is now named [RoostMail](../decisions/product-name.md); its [perched-bird logo](../decisions/product-logo.md) is accepted, and the tagline remains open. The [logo studies](logo-concepts.md) include four initial concepts and three perched-bird variations; the original first concept is selected.

## Direction

The project owner requested a minimal, clean interface, initially limited to black, white, and gray. Their supplied webmail reference establishes a narrow mailbox rail, a second sidebar for folders, and a compact message list. Opening a message replaces the list in the main area; a back action restores the list. The subsequent accent customization request adds optional color to actions and selected details while preserving neutral surfaces. On 2026-12-04, the owner also requested colored status icons and organized sections in the inbox detail Overview. That implemented surface uses green success, red failure, amber pending, blue message headings and purple history headings in both themes, with text/icon cues; shared application colors remain unchanged. See [the overview behavior](../features/inbox-access.md#status-overview) and [design roles](../../DESIGN.md#inbox-status-overview).

The Design system tab demonstrates typography, color roles, buttons and their variants, badges, avatars, form fields, spacing, corner radii, icons, and feedback states. Both tabs share the same light and dark theme tokens.

## Accent customization

The standalone HTML includes six presets: Neutral (the default), Blue, Violet, Green, Amber, and Rose. The header's Color menu and the Design system's Colors section update the same choice immediately. Each preset defines separate light and dark values for primary action, hover, selected background, selected text, foreground on primary, and keyboard focus. The choice affects primary buttons, active navigation, selected rows, stars, checkboxes, links, focus, and small accents. Semantic feedback keeps its explicit labels and neutral roles.

The validated preset ID is stored under `roostmail-visual-accent`, independently of the existing theme preference. Unknown stored IDs fall back to Neutral. Unavailable storage still permits switching within the current page. Presets are implemented by `accentPresets`, `applyAccent`, and `setAccent` in the [standalone HTML](../../design/visual-identity.html). The native disclosure supports keyboard activation, Escape with focus restoration, and dismissal outside the menu.

Accent selection is implemented in the standalone reference. The Next.js application continues to use the neutral baseline; its color-preference integration has not been implemented by this change.

## Logo assets

The Design system tab starts with a Logo section showing the approved original perched bird in positive and reversed applications. It offers eight outlined SVGs (symbol, wordmark, horizontal, and stacked in black/white) and a ZIP kit. Downloads and previews are embedded, so direct disk opening remains self-contained. The same guide is served by Next.js at `/brand/visual-identity.html#design`. [Vector logo assets](logo-assets.md) records source geometry, regeneration, usage, and verification. Interface accents do not recolor the mark.

## Inbox adaptation

The running [Mail workspace](../features/mail-navigation.md) now follows the reference's narrow circular account rail, folder sidebar, compact horizontal rows, and list-to-reader replacement. The reader centers content within 780px. The optional [Side by side layout](../features/mail-navigation.md#navigation-and-layout) keeps a compact conversation sidebar alongside the reader on wide screens, stacks both below 1100px and automatically selects the first conversation only in that mode. Rows retains its original click-to-open and return behavior. Mobile navigation uses a focus-contained drawer. Existing local messages, individual reading, permissions, synchronization controls, themes, and localization remain connected to the application. Prototype-only compose/search/stars/bulk moves and downloads remain outside this layout delivery. The application uses the neutral preset with optional [per-user inbox-circle colors](../features/inbox-navigation-preferences.md) scoped to the rail and its personalization preview. [Testing](../engineering/testing.md#mail-reference-alignment) records the visual comparison and regression checks.

## Setup adaptation

The setup screen adopts the neutral palette, DM Sans throughout, compact navigation and controls, small corner radii, thin dividers, and light/dark themes. Its existing service status and future-step content remain the purpose of the screen; mailbox navigation and fictional email content are not introduced. Status wording is paired with distinct check, refresh, and alert icons so neutral feedback remains clear.

## Implementation status and locations

- [Standalone HTML](../../design/visual-identity.html): inline CSS, JavaScript, SVG icons, and an embedded DM Sans variable font with its license. Open this file directly in a browser; no install or build is required.
- [Scoped design reference](../../design/DESIGN.md) and [component specimens](../../design/.impeccable/design.json): extracted tokens and reusable patterns for the inbox prototype.
- The prototype includes fictional inboxes and conversations, search, filters, stars, selection, bulk moves, archive/trash with undo, message reading, composing, drafts, reply/forward previews, and a sample text attachment.
- Email changes exist only in memory and reset on reload. Theme and accent preferences use browser storage when available. Theme initially follows the system preference; accent initially uses Neutral.
- Compose and reply actions add local previews to Sent. They do not send email, connect to Resend, authenticate users, or implement inbox permissions.
- RoostMail is applied to the prototype wordmark, page title and description, accessible home label, design guide, and fictional sample attachment, as well as the running setup and authentication/workspace headers. The [approved vector logo](logo-assets.md) replaces the provisional inbox symbol in the reference, account headers, workspace, status, and browser icon. The tagline remains open.
- [Next.js setup screen](../../frontend/src/features/setup/setup-workspace.tsx), [global theme](../../frontend/src/app/globals.css), and [application design snapshot](../../DESIGN.md): the integrated setup surface. It keeps its existing layout responsibilities and readiness API behavior.
- [Theme switcher](../../frontend/src/features/setup/theme-switcher.tsx) and [initialization](../../frontend/src/lib/theme.ts): the initial theme follows the system; an explicit choice is saved under `roostmail-theme` and applied before paint. Initialization adopts the previous product key once when no new preference exists. The prototype similarly uses `roostmail-visual-theme` and adopts its previous key. Storage failure leaves in-memory switching available. Theme roles use CSS `light-dark()` with root `color-scheme`.

## Verification

Verified in local Chromium on 2026-12-02:

- Direct `file://` opening and local HTTP preview; embedded assets required no external requests.
- Message opening and return, search and empty results, archive/undo, bulk trash/undo, compose/save/reopen/send preview, and mobile inbox navigation.
- Light and dark themes, with screenshots of the inbox, open email, and component reference.
- No horizontal page overflow at 375, 390, 768, 1024, and 1440 CSS pixels.
- The checked normal-text pairs exceed 4.5:1 in both themes; the lowest measured pair is secondary text on the light canvas at 5.20:1.
- Typography sample sizes and line heights match their displayed annotations, verified through computed browser styles.
- Inline JavaScript syntax and browser execution passed without JavaScript exceptions.

The temporary browser verification script and captures are local review evidence, not an application test suite. Backend authorization, real email operations, other browser engines, and assistive-technology behavior were not validated by this prototype work.

Accent customization was verified in Chromium on 2026-12-02 across all six presets in both themes. Checked primary/default and hover text, selected text, links, and focus pairs passed their respective 4.5:1 text and 3:1 non-text thresholds; the lowest measured text pair was 4.92:1. Checks covered both selectors, theme independence, reload persistence, invalid stored IDs, unavailable storage, Escape/focus restoration, selected rows, and email navigation, without JavaScript exceptions. Both views and the open picker fit widths of 320, 375, 390, 768, 1024, and 1440px. Light/dark desktop and mobile captures were inspected. The design detector reported compact inherited metadata and hierarchy advisories plus the existing floating-surface border/shadow pattern; these were reviewed in context rather than treated as an application test suite. Other browser engines remain unverified.

The setup integration was also verified on 2026-12-02: frontend ESLint, TypeScript, production build, and ten desktop/mobile Playwright cases passed. Chromium render checks covered both themes at 320, 375, 390, 768, 1024, and 1440px without horizontal overflow, chromatic rendered colors, or JavaScript exceptions. Checked secondary text contrast is at least 5.20:1. Desktop and mobile screenshots, keyboard skip navigation, readiness failure feedback, theme persistence, system appearance changes, keyboard theme activation, and unavailable storage were checked. Other browser engines and assistive technology remain unverified.

The RoostMail name application was checked at 1440px and 390px in light/dark themes for setup/login, status, and the standalone prototype, with the new wordmark/title and no horizontal overflow. Authenticated workspace captures were also reviewed. Preference adoption and new-name preference priority passed in the application and prototype. [Name application verification](../decisions/product-name.md#name-application-verification) records automated checks and the prototype's existing detector findings.

The approved logo integration and downloads were checked in Chromium at desktop and mobile sizes in both themes, including direct offline downloads. Frontend types, production build, and ten status/theme browser cases passed. [Vector logo assets](logo-assets.md) records the full verification, source fidelity, and remaining limits.

## Related notes

- [Product scope](scope.md)
- [Inbox access](../features/inbox-access.md)
- [Frontend structure](../architecture/frontend.md)
