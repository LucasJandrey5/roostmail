---
title: RoostMail Logo Concepts
type: subject
status: proposed
tags:
  - product
  - design
  - branding
---

# RoostMail Logo Concepts

## Purpose

Explore logo directions requested by the product owner on 2026-12-02. The [RoostMail name](../decisions/product-name.md) is accepted. After reviewing the four initial directions, the owner favored the perched bird and requested more options in the same line. The owner subsequently approved the original first concept as the [product logo](../decisions/product-logo.md). The other concepts and variations remain exploration history.

The studies follow the [existing monochrome identity](visual-identity.md): black and white, simple geometry, and a sans-serif wordmark. Each presentation includes a primary lockup and a smaller reversed lockup. The requested typographic reference was DM Sans; generated lettering is a visual study rather than an exact font specification.

## Initial directions

| Option | Concept presentation | Intended connection |
| --- | --- | --- |
| 1 | [Perch](../../design/logo-concepts/01-perch.png) | A resting bird on a short perch, with a folded wing suggesting an envelope. The most direct connection to the meaning of roost. |
| 2 | [Nest](../../design/logo-concepts/02-nest.png) | Nested paper-like bands suggest messages gathered in one shared space. |
| 3 | [Home](../../design/logo-concepts/03-home.png) | Shared roof and envelope geometry connect a familiar home with team email. |
| 4 | [Monogram](../../design/logo-concepts/04-monogram.png) | A compact RM symbol explores a typographic direction with an envelope-fold angle. |

## Perch variations

These three studies use [the original perched bird](../../design/logo-concepts/01-perch.png) as their visual reference. They preserve the resting pose, short straight perch, envelope-like wing, monochrome presentation, and RoostMail spelling while exploring different silhouettes. Letters A–C identify this second round separately from initial options 1–4.

| Option | Concept presentation | Intended difference |
| --- | --- | --- |
| A | [Rounded perch](../../design/logo-concepts/05-perch-rounded.png) | A plumper body, softer contours, and a shorter tucked tail explore a warmer character. |
| B | [Folded perch](../../design/logo-concepts/06-perch-folded.png) | More angular body and wing geometry explore the connection to folded paper. |
| C | [Minimal perch](../../design/logo-concepts/07-perch-minimal.png) | A compact upright silhouette and fewer details explore a simpler mark. |

## Artifacts and status

The PNG concept presentations above, [initial generation prompts](../../design/logo-concepts/prompts.json), and [perch variation prompts](../../design/logo-concepts/perch-variants-prompts.json) are stored in `design/logo-concepts/`. These PNGs document the exploration. The original first concept is approved; [outlined vector assets, guide downloads, and product integration](logo-assets.md) are now implemented from that source. The RoostMail name is already applied across the project.

The generation workflow uses the built-in `image_gen` tool. No external design destination or application integration is part of these studies.

## Verification

On 2026-12-02, all four generated PNGs were visually reviewed for concept, the exact RoostMail spelling, monochrome presentation, and the reversed lockup. Each file was decoded and its image integrity checked. The prompt JSON and relative links in the changed product notes were also checked.

The three subsequent perch variations were also visually reviewed on 2026-12-02 against the source bird, their requested silhouette differences, RoostMail spelling, and reversed lockups. PNG checksums and compressed pixel data, the three complete reference-based prompts, and local links were checked. The original concept files were retained. This follow-up changes only design artifacts and documentation; no application tests were run.

The [product-name decision](../decisions/product-name.md) now records RoostMail in the setup wordmark, page metadata, and other project surfaces. The logo study itself made no runtime changes; application verification for the name change is recorded separately in that decision. Subsequent vector, browser-icon, and integration checks are recorded in [vector logo assets](logo-assets.md). Audience recognition remains unverified.

## Related notes

- [Product name](../decisions/product-name.md)
- [Visual identity reference](visual-identity.md)
