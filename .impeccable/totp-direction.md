---
title: TOTP Extension Direction
type: subject
status: accepted
tags: [design, authentication]
---

# TOTP Extension Direction

Extend the existing Operate account forms and settings. The owner requested TOTP with administrator-controlled mandatory use. Keep the approved RoostMail branding, monochrome DM Sans system, shared fields, feedback, responsive shell, theme and language controls. No new visual identity or concept selection is needed for this local feature.

- Add the authenticator lifecycle under Your account and the team-wide requirement under an administrator-only subsection.
- Reuse the narrow entry frame for a pending authenticator challenge or mandatory enrollment. Clearly distinguish password acceptance from completed access.
- Enrollment explains scan/manual key, confirms the first code, then shows recovery codes once with download and acknowledgment. Keep QR data local to the browser.
- Use one labeled code input, preserve leading zeros and paste, support recovery codes, and provide focused errors and confirmation. Include pending, retry, expiry/restart, sign-out, and policy-conflict states.
- All added interface copy belongs to English and Brazilian Portuguese catalogs. Language switching retains in-progress secrets and inputs in memory.
- Preserve the existing token system. A black/white QR square has a white quiet zone for machine readability in both themes. Review desktop 1440px and mobile 390px, both themes/locales, plus the challenge, enrollment, recovery, and policy states.

Code-led extension; no raster assets, identity replacement, or new design tokens.

## Account-settings hierarchy refinement

On 2026-12-03 the owner rejected the dense settings screenshots: section boundaries and action intent were difficult to recognize. Preserve the incumbent visual world, authentication rules, and entry/enrollment behavior. This is an Operate layout and copy refinement.

- Reading order: password, personal two-step verification, then administrator-only team policy. Use clearly titled neutral section surfaces, meaningful spacing, and explicit current-state text.
- Within personal verification, separate recovery-code management from disabling the authenticator. Keep credentials hidden until the user chooses the relevant action; show its specific consequence before confirmation.
- Team policy uses labeled native radio choices with short descriptions. Reveal proof only after reviewing an actual change. Keep the stored policy distinguishable from an unsaved choice.
- Preserve current-password plus fresh-factor backend requirements, localized focused feedback, pending protection, cancel/focus restoration, and the shared monochrome tokens.
- Review the overview, recovery confirmation, disabling, and policy confirmation in both themes/locales at desktop/mobile widths, including keyboard use and localized wrapping.
- The targeted UX search returned unrelated typography guidance twice; use the Impeccable Operate/layout/clarify references as the verified guidance for this refinement.

The owner then explicitly requested removing excessive explanatory copy, naming the repeated fresh-code hint as visual noise. This supersedes the per-choice-description preference above. Keep field labels, state/counts, one policy-scope statement, concise destructive/policy consequences, and essential setup/storage guidance. Remove repeated code hints, identity-confirmation instructions that restate the fields, and explanatory paragraphs that repeat headings or badges. Keep the compact native policy choices and existing authentication behavior.
