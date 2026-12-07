---
title: Tabbed Connections Layout
type: decision
status: accepted
tags: [decisions, frontend, connections]
---

# Tabbed Connections Layout

## Decision

Use the **Abas** (Tabs) layout for Connections. The owner selected it on 2026-12-04 after reviewing [three mockups](../product/connections-layout-proposals.md). Hostinger connections separate Mailboxes, Credentials and Diagnostics, with icons and concise labels.

For the mailbox card itself, use **Linha**, subsequently selected by the owner from [three focused card variations](../product/mailbox-card-proposals.md). Keep split address identity and Details on the left, three independent service columns on the right, and stacked rows on narrow screens. This replaces the rejected compact inline label/state treatment while preserving the accepted page tabs.

On 2026-12-07 the owner requested unifying inboxes and connections. The administrator’s `/settings` page now contains both lists under Inboxes; connection details retain the accepted tabs and mailbox cards. `/settings?connection=<id>` selects a connection, and the former `/settings/connections` route redirects with its query parameters. This updates page placement without replacing the selected detail layout. See [inbox access](../features/inbox-access.md#interface-and-implementation-locations).

## Rationale and consequences

The previous screen gave introductory explanations, credential metadata, service states and low-level diagnostics equal visual weight. Tabs keep essential mailbox states visible and move secondary information to its relevant section. Each connection retains its own selected tab and polling lifecycle. Resend credentials remain explicitly grouped for sign-in notices.

The choice changes presentation, not provider capabilities or authorization. Existing credential operations retain password confirmation and secret clearing. Shared neutral tokens, DM Sans, both locales and keyboard navigation remain required. The [subject note](../product/connections-layout-proposals.md#selected-application-layout) records the implemented behavior and source locations; [verification](../engineering/testing.md#connections-tabs-verification) records checks.

## Alternatives

Stacked sections and a saved-connection sidebar were reviewed and remain unselected. The original mock comparison is retained as design history.
