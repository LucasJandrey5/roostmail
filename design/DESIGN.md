---
name: "RoostMail monochrome reference"
description: "Compact neutral email reference with optional accent presets; its neutral baseline is also applied to workspace setup."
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
  display: { fontFamily: "\"DM Sans\", -apple-system, BlinkMacSystemFont, \"Segoe UI\", sans-serif", fontSize: "2rem", fontWeight: 600, lineHeight: "40px", letterSpacing: "-1px" }
  headline: { fontFamily: "\"DM Sans\", -apple-system, BlinkMacSystemFont, \"Segoe UI\", sans-serif", fontSize: "1.5rem", fontWeight: 600, lineHeight: "32px", letterSpacing: "-.65px" }
  title: { fontFamily: "\"DM Sans\", -apple-system, BlinkMacSystemFont, \"Segoe UI\", sans-serif", fontSize: "1.125rem", fontWeight: 600, lineHeight: "27px", letterSpacing: "normal" }
  body: { fontFamily: "\"DM Sans\", -apple-system, BlinkMacSystemFont, \"Segoe UI\", sans-serif", fontSize: ".9375rem", fontWeight: 400, lineHeight: "27px", letterSpacing: "normal" }
  interface: { fontFamily: "\"DM Sans\", -apple-system, BlinkMacSystemFont, \"Segoe UI\", sans-serif", fontSize: ".875rem", fontWeight: 400, lineHeight: "1.5", letterSpacing: "normal" }
  label: { fontFamily: "\"DM Sans\", -apple-system, BlinkMacSystemFont, \"Segoe UI\", sans-serif", fontSize: ".8125rem", fontWeight: 500, lineHeight: "20px", letterSpacing: "normal" }
  supporting: { fontFamily: "\"DM Sans\", -apple-system, BlinkMacSystemFont, \"Segoe UI\", sans-serif", fontSize: ".75rem", fontWeight: 400, lineHeight: "18px", letterSpacing: "normal" }
rounded: { sm: "4px", md: "6px", lg: "10px", circle: "50%" }
spacing: { space-1: "4px", space-2: "8px", space-3: "12px", space-4: "16px", space-5: "20px", space-6: "24px", space-8: "32px", space-12: "48px" }
components:
  brand-logo: { textColor: "{colors.charcoal}", width: "148px" }
  button-primary: { backgroundColor: "{colors.charcoal}", textColor: "{colors.white}", rounded: "{rounded.md}", padding: "7px 13px", typography: "{typography.label}" }
  button-secondary: { backgroundColor: "{colors.white}", textColor: "{colors.charcoal}", rounded: "{rounded.md}", padding: "7px 13px", typography: "{typography.label}" }
  button-ghost: { backgroundColor: "transparent", textColor: "{colors.mid-gray}", rounded: "{rounded.md}", padding: "7px 13px", typography: "{typography.label}" }
  button-destructive: { backgroundColor: "{colors.light-line}", textColor: "{colors.charcoal}", rounded: "{rounded.md}", padding: "7px 13px", typography: "{typography.label}" }
  input-field: { backgroundColor: "{colors.white}", textColor: "{colors.charcoal}", rounded: "{rounded.md}", padding: "9px 11px", typography: "{typography.label}" }
  folder-selected: { backgroundColor: "{colors.pale-gray}", textColor: "{colors.charcoal}", rounded: "{rounded.md}", padding: "8px 10px", typography: "{typography.label}" }
  badge: { backgroundColor: "{colors.pale-gray}", textColor: "{colors.mid-gray}", rounded: "{rounded.sm}", padding: "2px 8px", typography: "{typography.supporting}" }
  attachment: { backgroundColor: "{colors.white}", textColor: "{colors.charcoal}", rounded: "{rounded.md}", padding: "12px", width: "min(100%, 300px)" }
---

# Design System: RoostMail Monochrome Reference

## Overview

**Creative North Star: "Monochrome compact mail workspace"**

A compact mail workspace follows the supplied webmail reference: a narrow mailbox rail, folder navigation, full-width message rows, and a quiet reading area. Hierarchy comes from neutral surfaces, weight, spacing, explicit labels, and an optional user-selected accent.

This record describes the implemented [standalone HTML](visual-identity.html) reference. At the project owner's request, its monochrome palette, typography, and component language are also applied to the Next.js setup screen. The complete email prototype remains separate. The owner approved the [original first perched-bird logo](../docs/decisions/product-logo.md), preserving its envelope-shaped wing and outlined RoostMail lettering; the tagline remains proposed. The [subject note](../docs/product/visual-identity.md) owns behavior, limitations, and browser verification; the [root DESIGN.md](../DESIGN.md) records the application adaptation.

**Key Characteristics:**

- Neutral surfaces in both themes, with six accent presets.
- Compact navigation and flat message rows.
- Shared primitives for the inbox and component reference.
- The approved original bird and outlined wordmark, shared with the application.

## Colors

The frontmatter records the neutral default; the sidecar maps those light and dark semantic roles to primitives. Its `extensions.accentPresets` records the implemented optional overrides extracted from the HTML. The runtime preset definitions remain the source for the selector.

### Primary

With Neutral selected, the primary action uses charcoal over white in light mode and pale gray over charcoal in dark mode. Blue, Violet, Green, Amber, and Rose supply dedicated action, hover, selection, selected-text, foreground, and focus values for each theme. The mailbox rail, primary buttons, selected folder and rows, form controls, stars, and focus follow these roles. Canvas, surfaces, body text, and semantic feedback retain their neutral roles.

The header Color menu and Colors section control the same preference. The default is Neutral; the validated ID persists under `roostmail-visual-accent`. This preference currently applies to the standalone reference; the integrated Next.js setup retains its neutral baseline.

### Neutral

Canvas and surface establish the workspace; subtle surfaces support hover, unread, selected, and feedback states. Text and muted roles carry content hierarchy. Structural borders remain lighter than the control borders used for fields. The four semantic feedback names deliberately share neutral tones; labels and icons distinguish them.

Brand Black supplies the positive logo exports and preview on White; the reversed artwork uses White on Charcoal. Header artwork follows the neutral text role in either theme. These brand roles remain independent of accent selection.

**The Accent Boundary Rule.** Keep surfaces and feedback neutral; use the selected preset for actions, focus, selection, and supporting details.

**The State Meaning Rule.** Pair status and selection with labels, icons, weight, or shape; tone alone does not carry meaning.

**The Logo Fidelity Rule.** Preserve the approved bird, envelope-shaped wing, outlined lettering, and proportions. Keep exports black or white; application headers use the neutral text role.

## Typography

DM Sans is embedded in the HTML. System sans-serif faces provide fallbacks; technical measurements use the native monospace stack. The frontmatter captures the six final reference samples and the default interface role. Message text uses the body role with a maximum line length of 70ch. Message subjects use the headline size with line-height 1.35; desktop folder headings are compact (16px). Buttons and selected navigation use intermediate weight 550; unread sender and subject weight is 650. Supporting desktop metadata is 11px, an observed density choice rather than the default body size.

The approved RoostMail wordmark is outlined artwork from the original concept, independent of DM Sans or any installed font. Preserve those paths instead of setting replacement lettering.

## Layout

The desktop workspace is a three-column grid: mailbox rail (64px), folders (200px), and flexible content. Message rows are flat and full width (minimum 43px); opening an email replaces the list. The reader centers content within 780px. The application header is 64px high. Spacing follows the recorded 4px foundation, with deliberate small optical adjustments on controls.

At widths up to 1230px, desktop columns become 64px / 180px; up to 1050px, 60px / 170px. At 1600px and above, they become 68px / 216px. At 760px and below, the header becomes 58px, mail rows stack (minimum 82px), and both navigation columns move into a 64px / 200px drawer. The design reference navigation becomes horizontal, and form/state grids collapse to one column. The mobile menu sits at the start of its heading.

The header lockup is 148px wide, becomes 124px at 760px and below, and 104px at 420px and below. The Logo guide pairs positive and reversed previews in two columns and stacks them at 760px; individual and kit download controls have a 44px minimum height.

## Elevation & Depth

Borders and surface tones define the main workspace. The floating composer and toast use a soft shadow with theme-specific opacity; the selected theme segment has a small shadow. The mobile drawer uses a neutral translucent backdrop. Exact shadow and overlay values live in the sidecar.

**The Quiet Depth Rule.** Use surface tone and hairlines for the workspace; retain the observed soft shadows for floating UI and the selected theme control.

## Shapes

Small corners identify badges, filters, and compact details; medium corners identify buttons, fields, folder items, and attachments. The floating composer uses the larger corner. Avatars and mailbox marks are circles. Message rows keep square outer edges and one-pixel dividers. Inline SVG icons use round caps and joins, normally at 18px with a 1.65 stroke.

The logo uses filled vector outlines. The shared browser icon places the same white bird on a charcoal tile (64px square, 14px corners).

## Components

- **Brand identity:** the original [perched-bird concept](logo-concepts/01-perch.png) is the approved source. [Canonical geometry](../frontend/src/components/brand/geometry.json) defines the bird, outlined wordmark, and symbol/wordmark/horizontal/stacked proportions. The header uses the horizontal lockup with hidden equivalent RoostMail text. A leading Logo section and navigation item show the original stacked mark in black and the horizontal mark in white. Eight transparent, path-only SVGs and the ZIP kit with README are embedded for offline downloads. The [Python standard-library builder](../scripts/build-brand-assets.py) regenerates the assets under `frontend/public/brand/`, the [browser icon](../frontend/src/app/icon.svg), embedded previews/downloads, and the identical [served guide](../frontend/public/brand/visual-identity.html). The served route is `/brand/visual-identity.html#design`; the [shared application component](../frontend/src/components/brand/brand-logo.tsx) uses the same geometry. [Vector asset documentation](../docs/product/logo-assets.md) owns the file inventory and verification.

- **Buttons:** primary, secondary, ghost, and destructive variants share medium corners and a 36px minimum height. Compact and large sizes are 28px and 44px. Primary hover changes tone; secondary and ghost hover use the subtle surface. Disabled buttons reduce opacity to .45. Keyboard focus is a two-pixel outline with a three-pixel offset.
- **Fields:** persistent labels sit above controls with control-border outlines. Fields have a 38px minimum height; focus uses a two-pixel ring with a two-pixel offset. Invalid fields add explicit error copy and the neutral danger border.
- **Navigation:** folder rows are 38px high with icon, label, and count. The active row gains a subdued background and weight. A selected mailbox is an inverted circular mark with an offset outline; the unread marker remains a separate shape.
- **Badges and feedback:** small corners, compact text, and explicit labels. Status icons provide meaning while all semantic palettes remain neutral.
- **Attachments:** a bounded, bordered container with a file symbol, filename, metadata, and download icon. Hover strengthens the boundary and changes surface tone.
- **Accent selector:** a native disclosure opens six labeled, checkmarked choices in a three-column menu. The guide shows the same choices in six columns on desktop and three on mobile. Pressed state exposes selection; Escape restores focus to the trigger. Invalid stored values fall back to Neutral; storage failure preserves in-page switching. Each theme also updates the option swatches.
- **Motion:** state colors transition over 160ms using CSS's default ease. The custom curve is used for switch movement and toast translation. Skeleton examples pulse over 1.8s. Reduced motion removes transitions and animation and disables smooth scrolling. No entrance sequence is used.

The sidecar contains nine self-contained specimens with resolved SVG paths and CSS variable fallbacks, including the approved horizontal identity. Frontmatter component colors describe the light default; sidecar theme roles describe both modes. These are renderable reference specimens, not production components. [Brand verification](../docs/product/logo-assets.md#verification) records the 24 Chromium renders, vector fidelity, offline/download parity, and build results; other browser engines, assistive technology, and audience recognition remain unverified.

## Do's and Don'ts

### Do:

- Do use the same theme roles in the inbox and the component reference.
- Do preserve visible keyboard focus and persistent field labels.
- Do keep long email text in the bounded reading area.
- Do honor reduced motion for transitions, scrolling, and loading examples.
- Do use the canonical logo outlines and preserve space around the mark.

### Don't:

- Don't spread the accent over workspace surfaces or reinterpret semantic feedback through the personal accent.
- Don't present prototype actions as real email delivery or backend permissions.
- Don't recolor the approved mark with the selected accent or substitute font-based lettering.
- Don't present the proposed tagline as an accepted brand decision.
