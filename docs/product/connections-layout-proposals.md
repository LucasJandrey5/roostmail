---
title: Connections Layout Proposals
type: subject
status: implemented
tags: [product, design, connections]
---

# Connections Layout Proposals

## Purpose

The owner requested three mockups before implementing a replacement for the text-heavy Connections page on 2026-12-04. The goal is clear sections, recognizable icons and concise copy. The owner selected **Abas** (Tabs); the [accepted decision](../decisions/connections-layout.md) records that choice. The tabbed application layout is implemented. On 2026-12-07, the owner requested a connection selector before opening those existing details.

## Alternatives

The [interactive preview fragment](../../design/connections-layouts.html) contains three complete alternatives:

| Preview name | Structure | Tradeoff |
| --- | --- | --- |
| Seções | Stacked credential and mailbox sections; expandable synchronization details. | All essential information is visible together; longer with several connections. |
| Painel lateral | Saved connections on the left and the selected connection's mailbox/status on the right; expands vertically on mobile. | Suits multiple connections; introduces another navigation level. |
| Abas | A connection header with separate mailbox, credential and diagnostic tabs. | Reduces the initial content; credentials and diagnostics require a tab change. |

All alternatives retain the neutral palette, bundled DM Sans with its font license, Lucide icons and labeled controls. Technical details are progressively disclosed. Credential validity remains distinct from history, receiving and sending status. The three lanes retain the screenshot's failed, delayed and unverified states; the observed history counts are examined messages and a provider-reported total, not completed import coverage. The screenshot's timestamp is static reference data.

Resend credentials for sign-in notices have a separate entry; the mock does not invent a saved Resend connection or imply full mail support. Preview actions only reveal local explanatory panels. Credential modification and provider selection controls are disabled inside those panels; no credentials are requested, persisted or sent.

## Selected application layout

On 2026-12-07, the owner requested a unified inbox/connection page. The selector now shares `/settings` with inbox administration under one Inboxes navigation entry; connection details keep the selected tabs below. The old `/settings/connections` route redirects with its query parameters. See [current behavior](../features/inbox-access.md#interface-and-implementation-locations).

The Connections section of `/settings` shows compact connection links containing each saved name, provider and credential status, grouped into Hostinger mail connections and Resend sign-in notices. No connection opens automatically, including when only one exists. Add connection stays on this selector, and successful creation returns to the list. Selecting a connection opens `/settings?connection=<id>` with only its existing details; Resend opens credential details rather than mail tabs. The selected heading receives focus. Back to inboxes restores focus to the corresponding selector link through a hash target. Browser back/forward and reload follow the URL selection; a missing connection shows an explanation and a way back without substituting another connection.

Each Hostinger connection opens on Mailboxes, with separate Credentials and Diagnostics tabs. Credential validity stays visible in the header. Each mailbox shows independent history, receiving and sending states with Lucide icons; pending sending reads “Not verified.” The owner selected the focused [Linha card](mailbox-card-proposals.md#selected-implementation): split address identity and Details on the left, labeled state columns on the right, with stacking on mobile. Details expands across the card through a labeled button with a 44px minimum target on coarse pointers. The Diagnostics tab presents the same observations as labeled rows. Scanned-in-this-pass and provider-reported counts stay separate and do not imply import completion or a percentage. Receiving mode, callback errors and last completed scan remain available there.

Credentials contains the provider, key fingerprint and check action. Manage opens the existing credential form inside that connection's Credentials panel. Other tabs are disabled while the form is open; cancel restores focus after controls become enabled again. Arrow keys, Home and End navigate the tabs, with unique panel associations per connection. Only the selected Hostinger connection mounts a poller. Tab changes do not remount it or interrupt its existing five-second refresh; leaving details unmounts it and local form state. The selector performs no Hostinger detail polling.

The selector's page header contains Add connection. Explanatory introductory paragraphs are removed. Credential setup help is available in a disclosure. Saved Resend credentials are grouped under Sign-in notices and the creation selector names that supported purpose explicitly. The existing password confirmation, secret clearing, API calls and backend permissions remain unchanged.

## Status and locations

The owner rejected the earlier compact mailbox card's visual grouping, reviewed [three focused alternatives](mailbox-card-proposals.md), and selected Linha. Both the page-level Tabs direction and Linha card are now selected and implemented; the other card alternatives remain design history.

The fragment is the original in-conversation visual comparison, rendered with the visualization runtime's carousel and icons. It is not a standalone application route or a complete HTML document. Its Brazilian Portuguese copy matches the supplied screen. The application uses paired English-default and Brazilian Portuguese catalogs.

The application lives in [ProviderWorkspace](../../frontend/src/features/providers/provider-workspace.tsx), [SavedConnection](../../frontend/src/features/providers/saved-connection.tsx), [HostingerConnection](../../frontend/src/features/providers/hostinger-connection.tsx), and [provider styles](../../frontend/src/features/providers/providers.module.css). It reuses the shared neutral theme roles, DM Sans and control styles. No dependency, API, backend or shared token changed.

## Verification

Local Chromium checks on 2026-12-04 covered all three designs at 1024px and 320px preview widths in both themes (12 renders), with no horizontal overflow or uncaught JavaScript errors. Checked carousel navigation, diagnostic disclosures, management/addition preview panels, disabled real-action controls and keyboard navigation between the third proposal's tabs. Desktop and mobile screenshots were visually inspected. A final confirmation checked the improved narrow-screen address wrapping and embedded font after the review corrections. The mechanical design detector returned no findings.

Temporary mock review captures and the check summary are under `/tmp/roostmail-connections-review/`; they are local evidence, not a committed test suite. Relative documentation links and fragment syntax were checked. That mock-only stage did not run application builds/tests or real provider actions.

The application implementation has [dedicated browser checks](../../frontend/e2e/connections-layout.spec.ts), plus updated provider and Hostinger regression assertions. [Connection selector verification](../engineering/testing.md#connection-selector-verification) records the current selector checks and remaining limits. [Connections tabs verification](../engineering/testing.md#connections-tabs-verification) preserves the earlier tab implementation evidence. The selector extends the existing responsive neutral controls and paired catalogs; the incumbent palette, typography, tokens, brand and component conventions still match [DESIGN.md](../../DESIGN.md) and its sidecar.

## Related notes

- [Product index](index.md)
- [Visual identity](visual-identity.md)
- [Frontend structure](../architecture/frontend.md)
- [Connection foundation](../architecture/provider-connections.md)
- [Internationalization](../architecture/internationalization.md)

## Sources

The owner's screenshot, request and explicit “Abas” selection, current provider components, and the existing design and connection notes supply the content and constraints. The other two layouts remain unselected alternatives.
