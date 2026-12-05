---
title: Authentication Surface Direction
type: subject
status: accepted
tags: [design, authentication]
---

# Authentication Surface Direction

Extend the existing monochrome application in Operate mode. Product choices come from the accepted authentication decisions; the user requested implementation after refining those choices. Preserve DM Sans, the neutral light/dark roles, existing spacing, Lucide icons, theme controls, and English interface copy.

- Entry: a narrow, unboxed form with one page title, short explanation, visible labels, name/email/password for first setup, and email/password for later login. Use the first-access form rather than an installation code or a server bootstrap command.
- Invitation and recovery: identify the action and invited address, hold the link token in memory, and put credentials only in request bodies. Show useful unavailable-link feedback.
- Authenticated workspace: reuse the established sidebar and top bar. Provide account settings, administrator-only members/invitations, and login history. Show the current lack of inbox content honestly; inbox features may be developed independently.
- Every form needs password-manager support, a visibility toggle, keyboard focus, loading, validation, unavailable-service feedback, and a clear recovery action. Distinguish states with text and icons.
- Audit uses a readable table and bounded pagination. Mobile tables may scroll within their own container; the page must not overflow. Navigation and sign-out remain reachable at mobile widths.
- Keep TOTP out of the initial interface. Preserve the accepted later administrator-controlled requirement in documentation.

Build in code. No raster assets, identity change, or alternate visual concepts are needed for this specified extension. Review the completed screens at 1440px and 390px in light and dark appearances. Runtime authorization and session verification remain in Go.
