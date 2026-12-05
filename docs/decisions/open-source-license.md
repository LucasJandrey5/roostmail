---
title: Open Source License — Apache 2.0
type: decision
status: accepted
tags:
  - decisions
  - licensing
---

# Open Source License — Apache 2.0

## Decision

On 2026-12-03, the project owner selected the Apache License, Version 2.0, for RoostMail. The SPDX identifier is `Apache-2.0`. The complete, unmodified license text is included in the root [LICENSE](../../LICENSE).

## Rationale

Apache 2.0 permits use, modification, redistribution, and commercial adoption, including proprietary derivatives, subject to its conditions. It also includes an explicit contributor patent grant. The owner selected it after reviewing permissive and copyleft alternatives.

## Consequences

- The [README](../../README.md) declares the license and project copyright notice; [frontend/package.json](../../frontend/package.json) records the SPDX identifier.
- [CONTRIBUTING.md](../../CONTRIBUTING.md) states the default contribution terms from section 5 of the license. No separate contributor agreement is introduced by this decision.
- Redistributed copies must comply with the license's notice, attribution, and modified-file requirements. Apache 2.0 does not require modified source to be published.
- Third-party code, fonts, and other dependencies retain their respective licenses and notices. This choice does not relicense them or establish a dependency-license audit.
- The license does not grant general trademark rights. This decision does not establish a separate brand policy.
- GitHub publication remains deferred at the owner's request. License application and public publication are separate actions.

## Implementation and verification

The license was downloaded from the Apache Software Foundation's official plain-text URL. Local validation compares the root file byte-for-byte with that source, checks the package identifier and documentation links, and checks whitespace. No runtime behavior or dependencies changed; application builds and integration suites are unnecessary for this update. [Publication preparation](../engineering/open-source.md) records verification evidence and the deferred publication state.

## Sources

- The project owner's explicit selection of Apache 2.0 on 2026-12-03.
- [Official Apache 2.0 text](https://www.apache.org/licenses/LICENSE-2.0.txt)
- [Apache guidance for applying the license](https://www.apache.org/foundation/license-faq.html#Apply-My-Software)
