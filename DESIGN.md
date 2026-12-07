---
name: "RoostMail monochrome setup"
description: "Monochrome visual identity applied to the workspace setup preview."
title: RoostMail Visual Reference
type: subject
status: implemented
tags: [design, frontend]
colors:
  brand-black: "#000000"
  white: "#ffffff"
  light-canvas: "#f7f7f7"
  pale-gray: "#ededed"
  light-line: "#e5e5e5"
  pale-ink: "#cccccc"
  light-muted: "#aaaaaa"
  light-control: "#949494"
  dark-control: "#818181"
  mid-gray: "#686868"
  charcoal-hover: "#3c3c3c"
  dark-line: "#363636"
  dark-selection: "#303030"
  dark-subtle: "#2b2b2b"
  charcoal: "#202020"
  dark-surface: "#1c1c1c"
  dark-canvas: "#171717"
typography:
  display: { fontFamily: "\"DM Sans Variable\", -apple-system, BlinkMacSystemFont, \"Segoe UI\", sans-serif", fontSize: "2rem", fontWeight: 600, lineHeight: "40px", letterSpacing: "-1px" }
  headline: { fontFamily: "\"DM Sans Variable\", -apple-system, BlinkMacSystemFont, \"Segoe UI\", sans-serif", fontSize: "1.5rem", fontWeight: 600, lineHeight: "32px", letterSpacing: "-.65px" }
  title: { fontFamily: "\"DM Sans Variable\", -apple-system, BlinkMacSystemFont, \"Segoe UI\", sans-serif", fontSize: "1.125rem", fontWeight: 600, lineHeight: "27px", letterSpacing: "normal" }
  body: { fontFamily: "\"DM Sans Variable\", -apple-system, BlinkMacSystemFont, \"Segoe UI\", sans-serif", fontSize: ".9375rem", fontWeight: 400, lineHeight: "27px", letterSpacing: "normal" }
  interface: { fontFamily: "\"DM Sans Variable\", -apple-system, BlinkMacSystemFont, \"Segoe UI\", sans-serif", fontSize: ".875rem", fontWeight: 400, lineHeight: "1.5", letterSpacing: "normal" }
  label: { fontFamily: "\"DM Sans Variable\", -apple-system, BlinkMacSystemFont, \"Segoe UI\", sans-serif", fontSize: ".8125rem", fontWeight: 500, lineHeight: "20px", letterSpacing: "normal" }
  supporting: { fontFamily: "\"DM Sans Variable\", -apple-system, BlinkMacSystemFont, \"Segoe UI\", sans-serif", fontSize: ".75rem", fontWeight: 400, lineHeight: "18px", letterSpacing: "normal" }
rounded: { sm: "4px", md: "6px", lg: "10px", circle: "50%" }
spacing: { space-1: "4px", space-2: "8px", space-3: "12px", space-4: "16px", space-5: "20px", space-6: "24px", space-8: "32px", space-12: "48px" }
components:
  brand-logo: { textColor: "{colors.charcoal}", width: "148px" }
  button-secondary: { backgroundColor: "{colors.white}", textColor: "{colors.charcoal}", rounded: "{rounded.md}", padding: "7px 13px", typography: "{typography.label}" }
  nav-item-selected: { backgroundColor: "{colors.pale-gray}", textColor: "{colors.charcoal}", rounded: "{rounded.md}", padding: "8px 10px", typography: "{typography.label}" }
  connection-panel: { backgroundColor: "{colors.white}", rounded: "{rounded.md}" }
  status-connected: { textColor: "{colors.charcoal}", typography: "{typography.supporting}" }
  status-unavailable: { textColor: "{colors.charcoal}", typography: "{typography.supporting}" }
  preview-label: { backgroundColor: "{colors.pale-gray}", textColor: "{colors.mid-gray}", rounded: "{rounded.sm}", padding: "2px 8px", typography: "{typography.supporting}" }
  theme-segment: { backgroundColor: "{colors.white}", textColor: "{colors.charcoal}", rounded: "{rounded.sm}", padding: "7px 10px", typography: "{typography.supporting}" }
---

# Design System: RoostMail

## Overview

The project owner requested applying the [monochrome reference](design/DESIGN.md) to the initial workspace setup screen on 2026-12-02. The setup now shares its black, white, and gray palette, DM Sans typography, restrained borders, compact controls, and light/dark themes. [RoostMail](docs/decisions/product-name.md) is applied to the setup, authentication, signed-in workspace, metadata, and standalone prototype. The owner subsequently approved the [original first perched-bird logo](docs/decisions/product-logo.md), preserving its envelope-shaped wing and outlined lettering. The tagline remains proposed.

This records the running setup surface and scoped adaptations for the application. Mail now follows the reference's account rail, folder sidebar, compact list, and full-width reader. The separate email prototype remains a design reference; its fictional messages and local email actions are not application features.

Source of truth: [global styles](frontend/src/app/globals.css), [setup component](frontend/src/features/setup/setup-workspace.tsx), [theme switcher](frontend/src/features/setup/theme-switcher.tsx), [theme initialization](frontend/src/lib/theme.ts), and [layout](frontend/src/app/layout.tsx). The [canonical logo geometry](frontend/src/components/brand/geometry.json) and [shared BrandLogo](frontend/src/components/brand/brand-logo.tsx) own the artwork. The [sidecar](.impeccable/design.json) records theme roles, brand metadata, and component specimens.

**Key Characteristics:**

- Black, white, and gray across the shared application interface in both themes; the inbox detail Overview and Connections mailbox states have scoped semantic status palettes, marked favorite stars use scoped gold, and personal inbox circles have optional scoped colors.
- Locally bundled DM Sans throughout the application interface.
- Explicit service states with text and icons.
- The approved original bird and outlined wordmark.

## Colors

Use neutral colors for the shared application interface. At the owner’s request on 2026-12-04, the inbox detail Overview uses green success, red failure and amber pending status feedback, plus blue message and purple history section headings. That Overview palette is confined to `overview.module.css`. Connections mailbox states also use scoped green success, blue progress, red failure and amber pending/delayed labels with soft matching backgrounds in `providers.module.css`, as requested on 2026-12-07. Paused and unimplemented states remain neutral. Text and distinct icons always accompany status color. CSS semantic roles use `light-dark()` and the root `color-scheme`: canvas `#f7f7f7` / `#171717`, surface `#ffffff` / `#1c1c1c`, subtle surface `#ededed` / `#2b2b2b`, text `#202020` / `#ededed`, muted `#686868` / `#aaaaaa`, borders `#e5e5e5` / `#363636`, control borders `#949494` / `#818181`, selection `#ededed` / `#303030`, and focus `#686868` / `#aaaaaa`.

Connected, checking, and unavailable states use explicit text plus check, refresh, and alert icons. Color never carries status meaning alone. Selection uses a subdued surface and stronger weight. Browser selection and scrollbars use the same neutral roles.

Brand Black is reserved for positive export artwork and the guide's positive preview. White is the reversed export color. The inline application logo follows the existing text role in both themes; these brand uses do not change interface token roles.

Received HTML email preserves sender colors inside its isolated document, including when the surrounding application uses the dark theme. The document supplies a light fallback; application theme roles do not recolor email content.

**The Neutral Palette Rule.** Shared application surfaces use black, white, and gray. The owner-approved [personal inbox bar](docs/features/inbox-navigation-preferences.md) adds eight optional light/dark circle colors, scoped to inbox initials and their editor previews; selection keeps its external outline and unread badges remain neutral. Circles are direct drag targets, without separate grip icons. Their address capsules reveal a 44px Palette action on hover/focus (hold on touch), opening labeled swatches and a native Position selector; inline changes save immediately. The inbox detail Overview and Connections mailbox states use the scoped semantic status colors above. At the owner’s request, marked favorite stars and noninteractive favorite indicators use scoped gold (`#ffbf00` in light appearance, `#ffd43b` in dark appearance) through `favorites.module.css`; unmarked stars retain the muted outline. Received email content retains sender colors within its isolated document.

**The State Meaning Rule.** Text and distinct icons carry connection meaning.

**The Logo Fidelity Rule.** Preserve the approved bird, envelope-shaped wing, outlined lettering, and proportions. Keep exports black or white; application headers use the neutral text role.

## Typography

DM Sans Variable is bundled locally and applied through the root layout and global font role. The serif heading import is removed; Newsreader remains an installed, unused package. The frontmatter preserves the reference scale; the setup uses the 32px/40px display role for its desktop page title and 28px/36px on mobile. Introductory copy is 15px/27px with a 65ch limit. Section headings are 16px/24px; controls and navigation are 13px; states and supporting text are 12px. Item headings use weight 550; page and section headings use 600. Footer times and step counters use tabular numerals.

The approved wordmark is vector lettering from the original artwork, independent of the interface font and font loading. Do not retype it in DM Sans.

Mail uses compact DM Sans rows: senders, subjects, and previews are 12px on desktop, with 11px metadata and tabular localized dates including hour/minute in the browser's time zone. Desktop split and mobile rows use 8px vertical padding and a 76px minimum height. Desktop split rows place counts and attachments on the sender line, followed by subject and preview. Unread senders and subjects use weight 650. Mobile senders become 13px. Reader subjects use 24px/1.4 (22px below 760px); plain-text bodies use 16px/1.7 across the available reader width. Isolated HTML email bodies preserve sender typography and spacing, with a 16px/1.65 system-font fallback. External web fonts are unavailable; local font fallbacks apply.

## Layout

The setup adapts the reference's visual language to its existing content. It has a 216px sidebar and a flexible main region, with a 64px top bar. Content is capped at 1200px including 48px side gutters. The connections and future steps use a 1.55fr / 1fr grid with a 40px gap. Service rows are at least 72px high and use flat dividers.

At 1100px and below, the sidebar becomes 200px, content padding becomes 32px, and the main regions stack; future steps form three columns. At 900px and below, the development badge is hidden; preview limitations remain in the main copy. At 760px and below, navigation becomes a horizontal header with Overview, themes use labeled sun/moon icon buttons, gutters become 20px, and future steps stack. Panel and page footers wrap.

The Mail adaptation fills the viewport with a 64px top row: the logo above the sidebar and the search/settings topbar above the main column. The topbar uses one preferences gear; its native hover/click/keyboard popover contains language, the selected animated theme Slider, layout and an Open settings link. Search remains available while reading. Its standard desktop navigation combines a 64px account rail and 200px folder sidebar beside the flexible conversation list. Intermediate desktop widths narrow navigation; at 1600px and above, the rail and folders expand to 68px and 216px. In the default Rows layout, opening a conversation replaces the list with a return toolbar and a reader filling the available panel width inside responsive gutters. The list stays mounted to preserve its scroll position. The optional Side by side layout uses a compact conversation sidebar (34% of the main region, minimum 280px) and the reader to its right at 1100px and above; narrower screens stack the list above the reader. Only this mode automatically opens the first conversation. Localized layout controls inside preferences use the existing neutral surface, control-border and focus roles, expose their pressed state and retain the selected reader while switching. Browser storage saves the layout preference, with a page-local fallback.

Below 760px, Mail has a 58px search/settings header, the logo at the top of its navigation drawer, stacked conversation rows, and a modal account/folder drawer (264px, capped at the available width minus 48px). The drawer contains keyboard focus, supports Escape and backdrop dismissal, restores focus on close, and makes surrounding content inert. These layout rules are scoped to [Mail styles](frontend/src/features/mail/mail.module.css), [reader styles](frontend/src/features/mail/reader.module.css), and [MailNavigation](frontend/src/features/mail/mail-navigation.tsx).

## Elevation & Depth

The workspace uses surface tones and borders. The Mail Slider thumb uses the selected mock’s neutral downward soft shadow; default segmented theme controls retain a soft `0 1px 2px rgb(0 0 0 / 8%)` shadow.

## Shapes

Controls, navigation, and the connection panel use 6px corners; badges and theme segments use 4px. Step counters are circles. Structural borders are 1px. Lucide icons retain 1.65px strokes. The [browser icon](frontend/src/app/icon.svg) uses the approved bird on transparency (64px square), black by default and white for `prefers-color-scheme: dark`. Application chrome uses no decorative content imagery or gradients. Received email content preserves permitted images and sender styling.

## Components

- **Brand identity:** [BrandLogo](frontend/src/components/brand/brand-logo.tsx) renders the horizontal lockup at a default width of 148px in setup, sign-in, invitation, password-recovery/reset, signed-in workspace, and status headers. Mail uses 124px below 760px and 104px at 420px and below. It inherits the neutral text role and includes hidden equivalent RoostMail text. The paths come from the canonical geometry; lettering does not require a font. [Eight transparent SVG exports](docs/product/logo-assets.md) cover symbol, wordmark, horizontal, and original stacked arrangements in black and white. [The deterministic asset builder](scripts/build-brand-assets.py), using Python's standard library, rebuilds the exports, ZIP kit with README, browser icon, embedded guide assets, and served guide copy. The guide is available from [the source HTML](design/visual-identity.html) and `/brand/visual-identity.html#design`; individual SVGs and the ZIP are served under `/brand/`.

- **Setup navigation:** 44px minimum targets with outline icons, subdued selection, and `aria-current`. Links lead to same-page anchors; future account steps remain informational.
- **Mail navigation and rows:** circular account initials retain full accessible names and tooltips; the active account gains an outline and inverts neutral initials; personalized circles retain their chosen color. Folders use subdued selected backgrounds and stronger weight. Flat conversation rows use thin dividers, a neutral gray read background and stronger unread text. Hover raises the whole row with a shallow theme-aware shadow without changing its read/unread/selected surface. Checkbox, unmarked star and trailing actions are gray at rest and gain stronger neutral contrast together on row hover or visible keyboard focus; marked stars retain gold. Lateral row buttons stay transparent so the relief is continuous. The workspace menu exposes administration, account, and sign-out; compact theme and language controls remain in the header. [MailWorkspace](frontend/src/features/mail/mail-workspace.tsx) and [MessageReader](frontend/src/features/mail/message-reader.tsx) preserve loading, empty, denied, error, pagination and shared inbox reading states. Reference-only operations require their own implemented features.
- **Mail message body:** the reader prefers formatted HTML without a plain-text toggle. The isolated document preserves permitted sender tables, typography, colors, and spacing, and loads permitted images by default. It expands with its content and image/layout changes so the main reader supplies scrolling. Text-only and fallback content use the application's plain-text treatment. [The HTML renderer](frontend/src/features/mail/safe-body.ts) owns this content boundary; [the reader note](docs/features/mail-reader.md) records supported formatting and resource limits. Sender styles remain confined to the message document.
- **Connection panel:** source readiness data, divided service rows, explicit checking/failure states, alert copy, and a polite overall live region. The refresh control has a 44px minimum height and is disabled/busy while checking.
- **Mail theme Slider:** the owner selected option 2 from [the animated proposals](docs/product/theme-toggle-proposals.md#selected-implementation). An 88 × 44px native switch, a 32px circular thumb and neutral Lucide sun/moon icons sit beside appearance/current-theme labels. The thumb travels 44px over 380ms with the shared decelerating ease while icons rotate/crossfade. Reduced motion removes transitions. It shares the existing preference subscription and storage behavior below; [scoped styles](frontend/src/features/setup/theme-switcher.module.css) keep other screens unchanged.
- **Default theme switcher:** Light and Dark buttons with `aria-pressed`. Desktop segments are at least 36px high; standard mobile targets are 44px square. The compact Mail header retains the 44px minimum width with a 36px minimum height. Initially follows the system; an explicit choice is stored under `roostmail-theme` and applied before paint. The previous product key is adopted once to preserve existing preferences. Without storage, switching still works in memory. Other tabs and system changes update the active segment when applicable.
- **Account forms:** [Authentication styles](frontend/src/features/auth/auth.css) and [shared fields/feedback](frontend/src/features/auth/auth-forms.tsx) reuse the semantic theme roles. Entry forms are unboxed and capped at 416px; account password forms use 440px. Fields have visible 13px labels, 16px input text, a 46px minimum height, 6px corners, and a 44px password-visibility target. Password-manager autocomplete and paste remain available. Primary actions invert the text/surface roles, keep a 44px minimum height, and show a disabled busy state. Errors combine a neutral alert icon, text, and focused feedback; success uses a check and a status announcement.
- **Account administration:** [Team, account, and login history](frontend/src/features/auth/workspace.tsx) reuse the sidebar, top bar, theme controls, and flat dividers. Below 760px, navigation wraps horizontally, invitation/copy controls stack, sign-out moves into the top bar, and 520px minimum-width tables scroll within their container. Team loading failures expose a retry; retry and member refresh show pending feedback. Product and security behavior is recorded in [authentication](docs/platform/authentication.md).
- **Focus and motion:** two-pixel neutral keyboard outlines with a three-pixel offset, a focus-revealed skip link, and hidden decorative icons. State colors transition over 160ms. Readiness icons rotate over 1.1s while loading. Reduced motion removes animation, transitions, and smooth scrolling. There is no entrance sequence.

Conversation reading now uses compact collapsed message previews and stable expansion choices. The first shared unread message or latest message opens through the authorized API selector. Expanded messages fold recognizable trailing reply history behind a localized quote control, and search/favorite anchors reveal full sanitized content. Sender metadata, attachment details and reply controls remain associated with their own message. Shared palette, fonts and reader-shell geometry are retained. See [conversation reading](docs/features/mail-reader.md#message-and-quotation-disclosures) for exact behavior and conservative detection limits.

## Verification

Verified on 2026-12-02: frontend lint, TypeScript, production build, and ten desktop/mobile Playwright cases, including system appearance, persistent selection, keyboard activation, and unavailable browser storage. Chromium render checks covered 320, 375, 390, 768, 1024, and 1440px in both themes with no horizontal page overflow or chromatic rendered colors. The checked secondary text pairs exceed 4.5:1; the lowest ratio is 5.20:1. Desktop and mobile screenshots were reviewed. No JavaScript exceptions occurred in the render checks.

The local screenshot script and captures are review evidence, not a committed test suite. Other browser engines and assistive technology were not independently verified. The authenticated workspace now includes [inbox configuration and access](docs/features/inbox-access.md) and [new sign-in email notices](docs/platform/sign-in-notifications.md). Workspace outgoing delivery was unimplemented at that verification stage; the Hostinger extension below adds it.

The inbox extension preserves these tokens and adds responsive inbox rows, settings, and member access controls. Navigation focuses the destination heading; completed access changes focus their confirmation, and removal confirmation preserves keyboard position. Inbox desktop/mobile captures in both themes and automated journeys are recorded in [testing](docs/engineering/testing.md). No design-system tokens changed.

The authentication extension was compared with the incumbent design using the setup, login, team, account, login-history, and team-unavailable desktop/mobile captures in `.impeccable/review/auth/`. These captures were refreshed during the RoostMail name application and show that stage's name treatment. Source comparison confirmed the shared DM Sans, neutral theme roles, spacing, radii, focus, and reduced-motion behavior. The task's fourteen account/status browser cases and `make check` passed; production deployment and assistive technology remain unverified. No shared design tokens changed in that extension.

The approved logo integration was checked in 24 Chromium renders across 320, 390, and 1440px in light/dark themes for identity, account, status, and workspace surfaces, without horizontal overflow or JavaScript errors. The eight downloaded SVGs and ZIP matched the shipped bytes; vector-only XML, ZIP CRC, offline operation without external requests, public response MIME types, served/offline parity, and deterministic regeneration passed. Frontend lint had zero errors and one existing unrelated inbox `aria-description` warning; typecheck, production build, and ten browser tests passed, with six guarded tests skipped. [Vector assets verification](docs/product/logo-assets.md#verification) records fidelity measurements and the local evidence. Brand Black is the sole added color token; existing palette roles, fonts, and layouts remain intact. Other browser engines, assistive technology, and audience recognition remain unverified.

The Mail adaptation was reconciled against its stylesheets, navigation, workspace, reader, compact language control, and shared theme roles on 2026-12-03. The source confirms the scoped geometry, typography, responsive logo widths, drawer behavior, and unchanged shared palette and brand assets. This documentation pass did not run browser checks; [Mail reference alignment verification](docs/engineering/testing.md#mail-reference-alignment) records the implementation's checks and visual evidence.

The formatted reader update was reconciled against `safe-body.ts`, `message-reader.tsx`, `reader.module.css`, and the reader feature note on 2026-12-03. Source inspection confirms preserved sender styles, default permitted images, removal of the text toggle, and content-driven frame height. Shared interface tokens and reader-shell geometry remain unchanged. This documenter pass did not run browser checks; [formatted reader verification](docs/engineering/testing.md#formatted-reader-verification) records the implementation's checks and remaining limits.

## Do's and Don'ts

- Use the reference's semantic roles and spacing scale for extensions.
- Preserve status text/icons, visible focus, semantic landmarks, and reduced motion.
- Keep unavailable future work clearly labeled.
- Keep chromatic feedback scoped to the owner-approved inbox Overview; retain neutral shared controls.
- Do not treat the prototype's email operations as implemented application behavior.
- Preserve the accepted [RoostMail name](docs/decisions/product-name.md) and [original perched-bird logo](docs/decisions/product-logo.md), using canonical vector outlines. The tagline remains proposed.

## Internationalization

The [implemented localization layer](docs/architecture/internationalization.md) supplies English-default and Brazilian Portuguese interface copy. Native language controls reuse the existing neutral colors, borders, focus treatment, and typography. Standard workspace headers wrap controls on narrow screens, and their authenticated navigation uses two columns at 600px and below to accommodate longer labels. Mail instead uses its compact header and modal navigation; its native language selector keeps a visible icon and an accessible label. No palette, font, or approved brand artwork changes are introduced by localization.

## Connection foundation cleanup

The 2026-12-04 cleanup retains existing monochrome tokens, DM Sans, brand assets, native controls and responsive settings layout. Connections now exposes working Resend notice credentials and honest pending mail integration; the migration/DNS/import dialog and resync/webhook controls were removed with their backend. The mail sidebar contains inbox identity and folders only; the owner subsequently requested removing stage labels and provider diagnostics. Those remain available in settings. [Current verification](docs/engineering/testing.md#connection-foundation-verification) records desktop/mobile and 320px Portuguese/dark review; no new shared token or component rule was introduced.

## Hostinger mail extension

Hostinger token setup, discovery conflicts, observed progress and receiving mode/freshness extend the existing neutral Connections rows/forms. The plain-text composer replaces the conversation area while open, uses the same fields/buttons/tokens and keeps actions accessible during scrolling. Reply controls now follow current draft authority independently of provider readiness; accepted and uncertain outcomes are separate. English/pt-BR catalogs and desktop/mobile themes remain paired. [Verification](docs/engineering/testing.md#hostinger-integration-verification) includes 320px Portuguese/dark composition, screenshot review and the mechanical detector. No shared palette, font, logo, token or motion rule changed.

## Inbox status overview

The owner-requested detail Overview replaces the misleading connection placeholder with an actual connection banner, two independent receiving/sending rows, local message totals, a folder conversation table, history/freshness and access sections. [The scoped stylesheet](frontend/src/features/inboxes/overview.module.css) defines paired light/dark success/error/warning roles and message/history heading colors. It retains DM Sans, Lucide icons, shared controls, spacing/radii and focus roles. Counts use tabular numerals; mobile stacks sections and uses a fixed-width folder table with wrapping headers. See [inbox access](docs/features/inbox-access.md#status-overview) for semantics and [verification](docs/engineering/testing.md#inbox-status-overview-verification) for executed checks.

## Connections tabs

The owner selected the **Abas** mock on 2026-12-04. Connections now uses Mailboxes, Credentials and Diagnostics tabs per Hostinger connection, with concise text and Lucide icons. Mailboxes have an opaque surface, three independent state columns on desktop, stacked status rows on mobile and an expandable detail section. After reviewing three focused card variations, the owner selected **Linha**: split local-part/domain identity and a quiet Details button on the left, three service label/value columns on the right, and one icon per state. Cards use 16px padding and thin internal separators; the inline Details region spans the card. Mobile stacks identity and status rows. Details targets are at least 32px on fine pointers and 44px on coarse pointers. The full accessible address and independent live states remain intact. Credential metadata/checks and technical diagnostics move to their named tabs; Manage opens the existing form in Credentials. Resend credentials are grouped under Sign-in notices. Scoped [provider styles](frontend/src/features/providers/providers.module.css) retain the existing neutral theme roles, DM Sans, 6px corners, shared button sizes and keyboard outlines; no shared token changes. [The selected layout](docs/product/connections-layout-proposals.md) records behavior and [verification](docs/engineering/testing.md#connections-tabs-verification) records local checks. The original three-mock fragment remains design history.

## Sender-avatar header

The owner-approved Gmail-like reader header uses a fixed 40px decorative sender circle, padded domain artwork or immediate Unicode initials, stronger sender name, muted address/date and existing favorites, authorized reply and message disclosure actions. Narrow layouts wrap metadata/actions while To recipients align with the sender. The reader omits the message-count line and Message details disclosure at the owner’s request. Logos preserve their own colors on a scoped white image backing in both themes; shared tokens, DM Sans and application brand assets are unchanged. [Sender avatars](docs/features/sender-avatars.md) records the local blob/cache boundary and fallback states; [verification](docs/engineering/testing.md#sender-avatar-verification) records executed checks.

The desktop conversation list uses the owner-selected **Lateral** placement: a 28px circle after the star, independent of the favorite target and bound to the visible sender. Wide/compact row buttons retain 44px/76px minimum heights, plus the separator. Narrow desktop split rows give sender and subject their own full text lines and place date/time beside the excerpt; narrow split panes hide only the visual count/attachment column. The split pane has a 320px minimum width. The owner selected the background-only state from the [unread-indicator alternatives](docs/product/unread-indicator-proposals.md): read rows use `#ededed` in light mode and `#303030` in dark mode; unread rows use the normal surface with existing text emphasis. The dot and its grid column are removed; the avatar has no unread outline.

## Mail sidebar identity and unread badges

The mailbox identity separates local part and domain, suppresses repeated email-based names and uses a subtle divider above folders. Account circles retain their initials and gain a small overlapping neutral unread badge, hidden at zero and capped visually at `99+`. Exact counts remain in localized accessible names. Scoped Mail styles retain the shared palette, DM Sans, rail widths and theme roles. [Navigation semantics](docs/features/mail-navigation.md#mailbox-identity-and-unread-badges) and [verification](docs/engineering/testing.md#mail-sidebar-identity-and-unread-badges) record behavior and evidence.

The owner selected the [Cápsula address preview](docs/product/mailbox-hover-proposals.md#selected-implementation) and removed its proposed 500 ms wait. Mouse entry and visible keyboard focus immediately reveal the full address from the avatar with a 220 ms horizontal clip animation. A manual native popover escapes rail clipping; viewport bounds wrap long addresses. The decorative circle retains the existing selected/unread styling. Shared theme roles and 24px capsule ends keep both themes neutral. Reduced motion skips animation; closing uses a 140 ms hover-transfer grace period. The localized accessible name retains exact unread counts, while the native delayed tooltip is removed. Touch still navigates directly; no shared tokens, catalog messages or dependencies change.

The selected [Ícone copy feedback](docs/product/mailbox-copy-animation-proposals.md#selected-implementation) places a 16px Lucide Copy/Check pair beside the mailbox name. A successful clipboard write triggers a 1.1-second fade/check/return sequence; reduced motion removes scaling. The padded hover stays aligned with folders, the full domain remains visible, and success adds no visible text or layout shift. Localized success announcements are visually hidden; clipboard failures keep explicit guidance. Shared theme roles, fonts and dependencies are unchanged.


## Attachment thumbnails

The owner selected smaller **Miniaturas** cards after reviewing three mocks. The running reader uses 180px-wide cards, an 84px contained thumbnail region and a compact filename/type/size footer; cards wrap without stretching. Neutral theme roles, DM Sans, Lucide icons, 6px corners and visible keyboard focus match the approved mock. Names truncate with a full accessible name/native tooltip; byte sizes use explicit localized binary units. Loaded cards open a viewport-centered native modal with contained image fitting, outside-click dismissal, keyboard focus containment and focus restoration. Unsupported, pending and failed/retry states retain file metadata. [Attachment previews](docs/features/attachment-previews.md) records the authorized PNG-derivative boundary, bounded background recovery and [verification](docs/engineering/testing.md#attachment-cards-and-preview-verification). Original downloads and CID body images remain unavailable. No shared visual token, font, logo or dependency changed.

## Mail list toolbar

Desktop list rows use an 8px left inset and 32px-wide checkbox/star controls for pointer input, reducing the lateral space before sender avatars. Coarse-pointer targets remain 44px wide; reader stars keep their existing size. Shared tokens and icon geometry are unchanged.

The owner-requested desktop Gmail-style toolbar places the page checkbox/selection disclosure and Refresh on the left, with the localized conversation range/total and previous/next arrows on the right. It omits the virtual keyboard. Row checkboxes remain separate from reader buttons; selected rows reuse `--accent-soft`, mixed selection uses native indeterminate state, and a count reports the selected rows. The disclosure uses the native popover top layer with keyboard dismissal. Below 760px, the Classic mobile list uses the contextual selection pattern described below. Shared monochrome roles, DM Sans, Lucide icons and layout options remain unchanged. [Navigation](docs/features/mail-navigation.md#list-toolbar-and-selection) records behavior; [verification](docs/engineering/testing.md#mail-list-toolbar-verification) records executed checks and limits.


## Mail preferences and sidebar Compose

The account-owned [Regional format selector](docs/features/mail-list-dates.md) extends the existing preferences panel with a labeled native select, format examples and localized pending/error feedback. It retains neutral roles, 44px control height and viewport scrolling. Dynamic list timestamps reuse the existing tabular numerals and metadata/action layers.

The owner subsequently selected [Destaque](docs/product/compose-button-proposals.md#selected-implementation) for Compose: existing primary fill/foreground/hover roles, 44px minimum height, folder-row width and left icon/text alignment, 13px label and 16px spacing above/below. The scoped Mail stylesheet extends the action across the identity block's inner inset; desktop and mobile share the same presentation. [Verification](docs/engineering/testing.md#sidebar-compose-destaque) records the focused checks. No shared token or typography system changes.

The owner moved language, theme and layout into a hover-open preferences gear, with an Open settings link. [The panel](frontend/src/features/auth/workspace-preferences.module.css) uses the existing opaque surface, neutral border, 6px corners and offset soft shadow. Native popover dismissal, keyboard/click access and coarse-pointer sizing supplement hover. At 320px the panel stays inside the viewport and can scroll. The desktop list begins with selection/pagination, keeping its folder heading visually hidden for semantics/focus. The mobile list uses the visible folder title and overflow menu. The authorized Compose button sits below the mailbox address, above the folder divider, using existing button roles and a Lucide compose icon; the separate compose/layout toolbar is removed. [Behavior](docs/features/mail-navigation.md#workspace-preferences) and [verification](docs/engineering/testing.md#mail-preferences-and-sidebar-compose) record the scoped change. No shared palette, typography, brand or dependency changes.

The selected [compact conversation chronology](docs/product/conversation-history-proposals.md#selected-implementation) keeps message headers in one chronological scroll surface. Earlier read entries begin collapsed; first unread/search target and latest entry begin open. Nearby header ranges mount automatically, with measured space for distant ranges and focus retention for keyboard browsing. Bodies load on expansion and quotations remain recoverable. The previous earlier/more loading buttons are removed. Existing neutral tokens, DM Sans, Lucide controls and English/Brazilian Portuguese text remain. See [reader behavior](docs/features/mail-reader.md) and [checks](docs/engineering/testing.md#compact-conversation-chronology).

## Mail folder message totals

The owner-requested folder counts align exact localized message totals to the right of Inbox, Favorites, Sent, Archive, Spam and Trash, including zero. Scoped Mail styles use 12px tabular numerals, the existing neutral text/selection roles and flexible spacing; labels can wrap while icons/counts remain visible. Accessible folder names remain stable and localized descriptions identify the message unit. Desktop and the mobile drawer share this presentation. [Navigation](docs/features/mail-navigation.md#folder-message-totals) records count semantics and [verification](docs/engineering/testing.md#folder-message-counts) records executed checks. No shared token, font, brand, motion or dependency changes.

## Original attachment downloads

Compact attachment cards retain their 180px width, neutral theme roles, DM Sans and image-only preview modal. Documents use a file icon and concise type rather than an unavailable-preview warning. A separate Download control works independently of previews, with 44px coarse-pointer targets, keyboard focus and inline preparation/retry states. [Private originals](docs/platform/attachment-storage.md) owns behavior and [verification](docs/engineering/testing.md#original-attachment-download-verification) records native downloads and desktop/Portuguese-dark mobile checks. No shared token or document viewer was added.

## Classic mobile message list

The owner selected option 1, **Clássico**, from the [mobile comparison](docs/product/mobile-message-list-proposals.md). Below 760px, rows are 100px high with 12px padding, 8px gaps, a 40px sender avatar in a 44px selection target, and separate 16px sender / 14px subject / 14px preview lines. A timestamp and independent 44px star target sit on the right. Unmarked stars remain gray; marked stars retain gold. Selection changes the avatar to a check and hides stars without shifting text. No permanent square checkbox, left star or inline row-action group is visible.

Avatar taps, a cancellable 500ms hold and the explicit Select messages menu enter selection. The contextual header replaces search while the list is visible, keeps 44px actions, reports count and reuses authorized placement/reading. Back/Escape restore focus; read completion focuses the current read action. Refresh and confirmed folder-wide mark-all-read live in the overflow; multi-page results place pagination below the list. Neutral light/dark roles, read-state backgrounds, DM Sans and desktop hover relief remain unchanged. [Behavior](docs/features/mail-navigation.md#classic-mobile-list) and [verification](docs/engineering/testing.md#classic-mobile-message-list) own details and limits.

## Shared read controls

The owner selected one inbox-wide read/unread state. The reader and desktop selected-row toolbar offer separate read/unread controls; mobile selection offers one read-state toggle; the owner first removed the right-side envelope, then restored it as part of the Gmail-like hover/keyboard row actions. A MailCheck action immediately after Refresh on desktop, or in the mobile overflow menu, marks every page of the named folder read and is hidden in search or while any conversation is selected. It opens a centered native confirmation dialog with the folder name, shared scope and all-page reach. Cancel receives initial focus; Tab stays inside, Escape dismisses and closing restores the desktop initiating button or mobile overflow-trigger focus. The compact dialog reuses neutral surface/text/border roles, a dim backdrop, 6px corners and wrapping 44px-high Cancel/Mark all as read actions. Localized labels and saving/failure feedback identify the shared scope. Successful actions update reading indicators without a success message. Existing neutral theme roles, DM Sans, keyboard focus, compact desktop controls and 44px coarse-pointer controls remain. Narrow toolbars wrap. [Shared reading](docs/features/shared-mail-reading.md) records behavior and [verification](docs/engineering/testing.md#shared-inbox-reading).

## Shared conversation archive

The reader and selected-row toolbars add Archive/Move to Inbox using existing Lucide icons, neutral toolbar buttons, visible keyboard focus and coarse-pointer target sizes. Localized pending and retry feedback stays beside the action. No shared token, font, brand, dependency or layout redesign changes. [Archive](docs/features/mail-archive.md) owns behavior and verification.

## Shared conversation Trash

Delete uses the existing neutral toolbar button and Lucide Trash2 icon beside Archive. Trash exposes the existing Inbox icon for restoration. Localized accessible action names, keyboard focus, pending/error feedback and coarse-pointer sizes follow the placement control. [Shared Trash](docs/features/mail-trash.md) owns reversible behavior and verification; no shared visual token, dependency or confirmation modal was introduced.

## Message-list row actions

At desktop widths, the trailing Delete, Archive/Move to Inbox and read/unread controls replace metadata on hover or keyboard focus. Existing Lucide icons, neutral surface roles, visible focus and 44px coarse-pointer targets remain; touch users retain selection/reader controls. The row height stays stable. [Row actions](docs/features/mail-row-actions.md) owns the behavior and verification.


## Private draft composition

[Composition stage 2](docs/features/mail-drafts.md) retains the existing pane and neutral form controls. A private Drafts navigation/list, live save status in the action bar, explicit conflict recovery and native discard dialog extend the incumbent interface; Cancel receives initial dialog focus. Fields stay readable at 320px, coarse-pointer entry uses 16px text and actions wrap. Temporary recovery copy and provider downtime have localized, actionable feedback. This persistence increment changes no shared palette, typography, token, logo or motion rule; the stage-3 window behavior is recorded below.


## Composer window

[Stage 3](docs/features/composer-window.md) turns the pane into one bottom-right desktop window, a compact minimized strip and an expanded/full-mobile native modal. The background list/reader stays mounted. A neutral header carries subject and Lucide window controls; compact flat From/recipient/subject rows lead into the plain message body. Cc/Bcc use progressive disclosure. Scrollable content and separate header/footer keep actions and save status visible. Modal focus, Escape minimization, logical focus return, 44px touch controls, 16px coarse-pointer editing, visual-viewport sizing and safe-area padding support mobile use. Sender changes explicitly confirm a private copy; replies keep their source inbox. Existing palette, tokens, fonts, logo and motion conventions remain unchanged.

### Composition stage 4

[Rich formatting](docs/features/composer-formatting.md) replaces the plain textarea with a labeled multiline editor and a flat bottom toolbar, reusing the stage-1 proof and the window's existing tokens. Bold/italic/underline/link/list controls expose pressed states and keyboard navigation; mobile controls remain 44px and body text 16px. The native link dialog preserves selection and returns focus without submitting/minimizing the composer. Pasted content and editor limits produce local feedback; Go independently validates stored documents and generates HTML/plain alternatives. This increment preserves the window geometry, palette, fonts and logo.

### Composition stage 5

[Attachments](docs/features/composer-attachments.md) extend the flat composer with a native picker, bordered document cards with wrapping filenames, extension/size metadata, explicit Remove/Retry and announced upload states with native progress bars. The body retains its intrinsic height so formatting controls cannot overlap attachment rows as content scrolls. Coarse-pointer controls remain 44px; existing focus, tokens, window/footer geometry and English/pt-BR conventions are preserved. Pending files explain why sending/closing/sender changes are temporarily unavailable; no new visual system or dependency is introduced.

### Composer submission feedback

The sending and submitted window uses a centered status presentation with a neutral loading/check/attention icon, a clear localized heading, preserved delivery semantics and a From/To/subject/attachment-count summary. The footer offers Close after submission and retains recovery for rejection. Busy feedback supports reduced motion; text wraps at 320px in Portuguese and both themes reuse existing surface, border and text roles. [Composer window](docs/features/composer-window.md#submission-feedback) owns the behavior and [verification](docs/engineering/testing.md#composer-cards-and-submission-feedback) records the checks.
