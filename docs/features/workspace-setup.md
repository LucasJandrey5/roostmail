---
title: Workspace Setup
type: subject
status: implemented
tags:
  - features
---

# Workspace Setup

## Purpose

Provide the one-time administrator setup and a separate operational screen showing whether the application foundation is reachable.

## How it works

The `/status` route displays the API, PostgreSQL, Redis, and background worker states from the Go readiness endpoint. A manual check refreshes all states. Loading, partial dependency failure, network error, and retry are implemented. No credentials or message content are collected.

The next-step sequence links to the workspace for account setup/sign-in and keeps email delivery explicitly unavailable. Invitations are managed by administrators in the authenticated workspace; the status page itself does not create accounts or invitations.

The screen uses the [monochrome identity](../product/visual-identity.md): neutral surfaces and feedback, DM Sans, compact navigation, and light/dark themes. Theme initially follows the system; the header controls save an explicit preference when storage is available. Connection states include distinct icons and text. This visual integration does not add the standalone prototype's inbox or email behavior.

## Administrator setup

The [first-access flow](../decisions/first-administrator-setup.md) at `/` asks for name, email, and password and creates the initial administrator. Go atomically enforces one-time initialization, including direct or concurrent API requests. Successful setup starts a session. Later visitors use login or invitations. [Authentication](../platform/authentication.md) owns credentials, cookies, audit, recovery, and verification.

## Implementation locations

- [Status route](../../frontend/src/app/status/page.tsx) and [account entry route](../../frontend/src/app/page.tsx)
- [Setup component](../../frontend/src/features/setup/setup-workspace.tsx)
- [Styles](../../frontend/src/app/globals.css)
- [Theme controls](../../frontend/src/features/setup/theme-switcher.tsx)
- [Theme initialization](../../frontend/src/lib/theme.ts)
- [API client](../../frontend/src/lib/api/health.ts)
- [Browser checks](../../frontend/e2e/setup.spec.ts)

## Verification

Ten browser cases exercise real healthy services, a failed dependency and recovery, an unreachable API, persistent appearance, keyboard theme activation, and unavailable storage at desktop and mobile sizes. Screenshots were inspected at 1440px and 390px in both themes; additional render checks found no horizontal overflow from 320px to 1440px. Navigation uses same-page anchors; the external Resend guide is a reference, not an implemented integration flow. Other browser engines and assistive technology remain unverified.

## Related notes

- [Service health](../platform/service-health.md)
- [Roadmap](../product/roadmap.md)
