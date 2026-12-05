---
title: Internationalization Approach
type: decision
status: accepted
tags:
  - decisions
  - frontend
  - localization
---

# Internationalization Approach

## Decision

Internationalize the interface so more languages can be added as needed. English (`en`) is the default and Brazilian Portuguese (`pt-BR`) is also available; these are the initial translations, not a fixed limit. Use `next-intl` with the Next.js App Router, retain existing application/API URLs, and save an explicit language choice in a browser cookie. Do not automatically select a language from browser headers in this increment.

The owner approved the [implementation proposal](../architecture/internationalization.md) on 2026-12-02 and clarified on 2026-12-05 that other languages should be possible when needed. The subject note records implemented behavior and verification.

## Rationale and consequences

A browser preference works for setup, login, invitations, recovery, and authenticated screens without adding a database setting. Keeping paths stable preserves existing shared links and inbox query parameters. Cookie-based server rendering supplies a consistent initial language and HTML metadata; it makes application pages request-rendered.

Translate structured Go error codes in the frontend, with optional field-error metadata added to the API contract. Preserve safe English API diagnostics and existing authorization/credential behavior. English remains the language of code, documentation, comments, keys, and source copy; supported catalogs contain localized interface text.

Adding a language requires its translation catalog, locale registration, catalog loading, selector label and translation checks. Only English and Brazilian Portuguese are currently registered. Cross-device preferences, automatic browser detection and broader email-template localization remain separate decisions.

## Related notes

- [Internationalization implementation](../architecture/internationalization.md)
- [Frontend structure](../architecture/frontend.md)
- [HTTP API](../architecture/http-api.md)
