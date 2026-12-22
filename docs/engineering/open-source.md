---
title: Open Source Publication
type: subject
status: active
tags:
  - engineering
  - community
---

# Open Source Publication

## Purpose

Prepare RoostMail for a public GitHub repository and outside contributions. Public source visibility and a software license are separate decisions.

## Current state

The owner requested preparation for a public project open to contributions on 2026-12-03, selected [Apache 2.0](../decisions/open-source-license.md), and initially deferred publication. On 2026-12-05 the owner authorized uploading the complete project to [LucasJandrey5/roostmail](https://github.com/LucasJandrey5/roostmail). The repository was created as private for the initial upload because visibility was not specified in that request. A visibility check on 2026-12-22 confirmed the repository is now public. Versioned release publication and server upgrades remain separate operations. The root [LICENSE](../../LICENSE), README declaration, contribution terms, and frontend package metadata apply the license selection.

The [README](../../README.md) introduces the product, its current capabilities, local setup, architecture, and contribution entry point. It uses the approved horizontal SVG logo with a white variant for dark themes and a black fallback. [CONTRIBUTING.md](../../CONTRIBUTING.md) documents the contributor workflow and relevant checks. GitHub [bug](../../.github/ISSUE_TEMPLATE/bug_report.md), [feature](../../.github/ISSUE_TEMPLATE/feature_request.md), and [pull request](../../.github/pull_request_template.md) templates provide structured reports without requiring additional tooling.

## License selection

After comparing MIT, Apache 2.0, MPL 2.0, GPLv3, and AGPLv3, the owner accepted Apache 2.0. The [decision record](../decisions/open-source-license.md) owns the rationale and consequences. The official license text remains unmodified, including its instructional appendix; the project copyright notice appears in the README. A license declaration does not replace third-party dependency licenses.

## Publication and release

Public repository publication is separate from the [first self-hosted release](../product/roadmap.md). The development Compose configuration is not a production deployment. Version 0.1.0 adds separate [production packaging](production-deployment.md) and [release management](releases.md). The [README](../../README.md) summarizes current mail capabilities. Complete live delivery validation remains pending; the production packaging and coordinated backup/restore workflow have their own verification records.

## Verification

On 2026-12-03, the README capability summary was reconciled with [mail navigation](../features/mail-navigation.md), [history import](../platform/history-import.md), the mail workspace component, Make targets, and frontend package requirements. The prior README and overview notes described the workspace UI as entirely planned; inspection confirmed the implemented navigation and reserved reader. The README, scope, documentation home, and repository layout distinguished those states. Stage 5 subsequently implemented [the message reader](../features/mail-reader.md); the README and product scope now reflect that delivery.

Checks passed for 136 relative links and asset references across the 12 affected Markdown files, documented Make targets, and whitespace, including `git diff --check`. A local Markdown rendering in Chromium loaded the correct black/white logo at 1280px and 375px in light/dark mode without page overflow. Desktop light and mobile dark captures were visually inspected. This is a local GitHub-style preview, not verification of GitHub's hosted renderer or issue-template UI.

No application code changed during that preparation, so application builds and integration suites were not rerun. The subsequent Apache 2.0 selection updated legal files, package metadata, and documentation only. At that stage publication remained deferred; no remote repository, commit, or push was created during preparation or license application.

License validation on 2026-12-03 passed: the 11,358-byte root LICENSE matches the downloaded official Apache text byte-for-byte (SHA-256 `cfc7749b96f63bd31c3c42b5c471bf756814053e847c10f3eb003417bc523d30`); the frontend manifest parses with `Apache-2.0`; 168 local links and asset references across 11 affected Markdown files resolve; whitespace checks and `git diff --check` pass. A documentation search found no remaining statements that the project license is undecided or awaiting selection. This validates license application, not third-party license compatibility or a release distribution.

Initial-upload preparation on 2026-12-05 checked the file inventory, common credential-token/private-key patterns, README commands and documentation links. The ignore rules exclude generated Impeccable reviews, critiques, mocks and local configuration at every directory depth, matching the existing testing notes and keeping nested frontend screenshots and personal paths local. They also exclude private keys, local credential directories, runtime mail/key volumes, database dumps, mail exports and diagnostic captures. Existing files already in Git's index require explicit removal from the index; ignore rules alone do not remove them.

The focused privacy review found a real mailbox/company identity in static prototypes and browser fixtures. These examples now use reserved example domains and fictional Sales labels, retaining the long-address test's character count. Related avatar investigation notes omit the installation domain while preserving the observed results; the preview command uses `$HOME` instead of a personal absolute path. No common credential-token/private-key signature was found in the 497 staged files. The three high-entropy literal candidates were inspected and identified as two synthetic PNG fixtures and the Base32 alphabet, not credentials. All 19 private/generated-path ignore checks passed; example environment files and SQL migration source remain eligible for version control. All 339 relative links/assets across the eight reviewed Markdown files resolved, fixture label/address consistency checks passed, and staged whitespace checks passed.

This is a bounded source/packaging check, not a guarantee that every possible secret format was recognized. Runtime application code was not changed or retested for this upload; earlier test records remain historical evidence, not a new verification run. No production deployment or versioned release is part of this upload.

## Sources and related notes

- [GitHub repository licensing](https://docs.github.com/en/repositories/managing-your-repositorys-settings-and-features/customizing-your-repository/licensing-a-repository)
- [MIT](https://choosealicense.com/licenses/mit/), [Apache 2.0](https://www.apache.org/licenses/LICENSE-2.0), [MPL 2.0 FAQ](https://www.mozilla.org/en-US/MPL/2.0/FAQ/), [GPLv3](https://choosealicense.com/licenses/gpl-3.0/), and [AGPLv3](https://choosealicense.com/licenses/agpl-3.0/)
- [Open questions](../decisions/open-questions.md)
- [Logo assets](../product/logo-assets.md)
- [Local development](local-development.md) and [testing](testing.md)
