---
title: Mailbox Card Proposals
type: subject
status: implemented
tags: [product, design, connections]
---

# Mailbox Card Proposals

## Purpose

On 2026-12-04, the owner rejected the compact mailbox card's grouping and requested three variations before further implementation. The accepted Connections tabs remain the surrounding direction. This review changes the card's information hierarchy rather than compressing its existing inline labels and status icons further.

The owner selected **Linha** after reviewing these alternatives. That card layout is now implemented within the accepted tabbed Connections page.

## Alternatives

The [interactive card comparison](../../design/mailbox-card-variants.html) contains exactly three alternatives:

| Name | Structure | Tradeoff |
| --- | --- | --- |
| Colunas | Full address and Details action in the header; three separated service columns with secondary labels above their status values. | Clear grouping while retaining a compact horizontal card. |
| Lista | Full address and Details action in the header; three aligned label/value rows. | Easiest vertical scanning, with a taller desktop card. |
| Linha | Split address identity on the left; three service columns to the right; Details beneath the identity. | Shortest desktop card, with a compact two-line address. |

All alternatives use one icon per state, instead of separate icons for both the service label and state. The full-width details footer is replaced by a quiet, labeled disclosure action. The original three independent states remain explicit: history in progress, receiving delayed and sending ready. Neutral theme roles, DM Sans and Lucide preserve the surrounding product identity. Narrow layouts stack the service rows and retain the complete address. Details controls retain a 44px target on coarse pointers.

## Status and sources

Linha is selected and implemented in the [Hostinger card](../../frontend/src/features/providers/hostinger-connection.tsx) and [provider styles](../../frontend/src/features/providers/providers.module.css). Colunas and Lista remain unselected. The comparison fragment retains the original three mocks as design history.

The latest supplied screenshot provides the address and three states. The detail preview's automatic receiving mode and 60-second interval come from the earlier supplied screenshot; they are reference content, not current API observations. All interactions are local disclosures. No credentials, provider calls, browser storage or application operations are involved. The embedded font retains its license. The mock is a visualization-runtime fragment, not a standalone route.

The explicitly requested `ui-ux-pro-max` skill was read. Targeted database queries did not produce a verified information-grouping match; the design uses the skill's general hierarchy, consistent iconography, readable typography and responsive-layout guidance as a fallback, together with the project's existing tokens and the owner's screenshots. Impeccable's focused simplification and bounded visual review guidance also apply.

## Selected implementation

The mailbox card groups its identity on the left: the local part including `@` is primary, the complete domain is secondary, and a quiet Details button appears underneath. Three independent status columns occupy the right. Secondary service labels sit above values and each value has one state icon. Thin dividers separate identity and services. At 760px and below, identity and service rows stack and vertical dividers are removed.

Details uses a native button with `aria-expanded` and a unique `aria-controls` association to an inline region spanning the card. Its open state is local to the source and survives tab changes and status polling. The complete address remains the accessible name of the heading and article. Actual status values, inaccessible-mailbox feedback and diagnostics continue to use the existing authorized summary. No backend, provider operation, credential form, dependency or shared theme token changes.

The button is labeled in both English and Brazilian Portuguese and has a 44px minimum target on coarse pointers. Card padding is 16px, with 6px corners and existing DM Sans/neutral roles. Pending sending remains explicitly unverified.

On 2026-12-07, the owner requested colored mailbox status indicators. The implemented values and icons use compact labels with soft matching backgrounds: green for ready/complete, blue for running, red for failed, amber for delayed/pending, and neutral for paused/unimplemented states. Scoped `light-dark()` roles in the provider stylesheet retain readable contrast in both themes; the card hierarchy and Details behavior remain unchanged. [Status-color verification](../engineering/testing.md#mailbox-status-colors) records the checks.

## Mock verification

Chromium checked all three variants at 736px and 320px in light and dark themes (12 renders), without horizontal page/card overflow or JavaScript exceptions. Keyboard activation opens/closes each Details section. Desktop and mobile captures were inspected. The final review adds a separator between identity and services in Linha and trims unused preview space; the confirmation verifies those changes and coarse-pointer targets.

Fragment syntax/static DOM checks pass. The mechanical detector reported four cramped-padding advisories on internal divider rows; these are aligned list/column separators rather than enclosing surfaces, and the actual card retains 16px padding. Text contrast uses the existing paired neutral roles. Temporary review evidence lives under `/tmp/roostmail-card-mock-review/`. Application builds, regression suites, real provider operations, other browsers and assistive technology were not exercised for these isolated proposals.

Final desktop/light and 320px touch/dark confirmation passed for all three variants, including Details disclosure and 44px touch targets, without overflow or JavaScript errors. Secondary-text contrast measures 5.57:1 in light and 7.34:1 in dark. All 30 relative file/heading links across the three affected notes resolve; JavaScript syntax and changed-file whitespace checks pass.

## Application verification

[The layout browser fixture](../../frontend/e2e/connections-layout.spec.ts) checks split identity while retaining the full accessible address, keyboard Details activation, expansion retention across tabs, isolated connections, polling, contextual credential editing and Portuguese dark 320px layout. [Line card verification](../engineering/testing.md#mailbox-line-card-verification) records executed application checks and remaining limits.

## Related notes

- [Connections layout](connections-layout-proposals.md)
- [Accepted tabbed direction](../decisions/connections-layout.md)
- [Visual identity](visual-identity.md)
- [Frontend structure](../architecture/frontend.md)
