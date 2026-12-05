---
title: RoostMail Vector Logo Assets
type: subject
status: implemented
tags:
  - product
  - design
  - branding
---

# RoostMail Vector Logo Assets

## Purpose

Deliver reusable vector artwork for the [approved perched-bird logo](../decisions/product-logo.md) and keep its application consistent across the product.

## Assets

All SVGs have transparent backgrounds and outlined lettering. They contain paths rather than embedded bitmaps, external resources, or font dependencies.

| Artwork | Black | White |
| --- | --- | --- |
| Symbol | [SVG](../../frontend/public/brand/roostmail-symbol-black.svg) | [SVG](../../frontend/public/brand/roostmail-symbol-white.svg) |
| Wordmark | [SVG](../../frontend/public/brand/roostmail-wordmark-black.svg) | [SVG](../../frontend/public/brand/roostmail-wordmark-white.svg) |
| Horizontal | [SVG](../../frontend/public/brand/roostmail-horizontal-black.svg) | [SVG](../../frontend/public/brand/roostmail-horizontal-white.svg) |
| Stacked | [SVG](../../frontend/public/brand/roostmail-stacked-black.svg) | [SVG](../../frontend/public/brand/roostmail-stacked-white.svg) |

The [ZIP kit](../../frontend/public/brand/roostmail-brand-kit.zip) includes all eight files and a usage README. The Logo section in the [visual identity screen](../../design/visual-identity.html) provides previews and individual/kit downloads, including when opened directly from disk. The application serves the same self-contained guide at `/brand/visual-identity.html#design`, the SVGs under `/brand/`, and the kit at `/brand/roostmail-brand-kit.zip`.

## Implementation

- [Canonical outline geometry](../../frontend/src/components/brand/geometry.json): traced from the original concept at its native resolution, preserving the bird, envelope wing, and lettering. Layouts record the symbol, wordmark, horizontal, and original stacked proportions.
- [Shared BrandLogo](../../frontend/src/components/brand/brand-logo.tsx): the horizontal vector lockup used in account/setup/login/invitation/recovery headers, the signed-in workspace, and operational status. The artwork follows the neutral text theme; hidden equivalent text supplies its accessible name.
- [Browser icon](../../frontend/src/app/icon.svg): the same bird in white on a transparent background, registered through Next.js's file convention. The offline and served visual guides embed the same favicon.
- [Repository README](../../README.md): centered horizontal lockup using the black SVG as the fallback and a white SVG selected by `prefers-color-scheme: dark`. Both references reuse the canonical public assets.
- [Asset builder](../../scripts/build-brand-assets.py): run `python3 scripts/build-brand-assets.py` from the repository root. Python's standard library builds the eight SVGs, deterministic ZIP, icon, inline guide symbols/downloads/favicon, and [served guide copy](../../frontend/public/brand/visual-identity.html) from the canonical geometry. Re-run after geometry or guide changes. No image service or tracing dependency is required to rebuild.

The original raster concepts remain under `design/logo-concepts/`; runtime branding uses vector paths. The complete inbox reference still contains fictional interactions rather than real email delivery.

## Verification

On 2026-12-04, the favicon was changed from a dark tile to the owner's requested white bird on transparency. XML checks confirmed a white path with no background element; both guides embed the identical SVG and remain byte-identical. Regeneration was deterministic. Local Chromium fetched `/icon.svg` with HTTP 200 and identical source bytes; canvas inspection found 2,931 fully transparent pixels and 927 opaque white pixels at 64px, with every painted pixel white. A 16/32/64px preview was visually inspected, and the focused UI detector returned no findings. Documentation links and changed-line whitespace were checked. Other browser engines and existing browser favicon caches were not verified.

On 2026-12-03, the README reused the existing horizontal assets. A local Chromium Markdown preview selected the correct variants at 1280px and 375px in light/dark mode without horizontal page overflow; desktop light and mobile dark captures were visually inspected. GitHub-hosted rendering remains unverified because publication is deferred.

Native-size thresholded comparisons of the vector and approved raster measured silhouette overlap of 99.663% for the symbol, 99.064% for the wordmark, and 99.441% for the original stacked lockup. This measures shape fidelity, not audience recognition or a brand-clearance review.

On 2026-12-02, frontend TypeScript and the production build passed. ESLint completed with zero errors and one unrelated inbox `aria-description` warning. `make test-browser` passed ten status/theme cases; six account/inbox cases were skipped by their isolation guards. Backend code and authorization behavior did not change.

Chromium checks covered the guide, account header, status, and a mocked signed-in workspace at 320, 390, and 1440px in both themes: 24 renders without page overflow or JavaScript exceptions. Twenty desktop/mobile captures were reviewed. All eight SVG downloads and the ZIP matched their generated files. Direct disk opening downloaded the symbol and kit without external requests. The public SVG and kit URLs returned HTTP 200 with correct MIME types and identical content. XML checks confirmed transparent path-only vectors without external dependencies; ZIP integrity, served/offline guide parity, and deterministic regeneration passed.

The one UI detector run found no application-file findings. The prototype retained its previously documented metadata, padding, shadow, and hierarchy advisories; the new pure-black brand color is intentional approved artwork. Local review scripts and captures are evidence rather than a new committed regression suite. Mocked workspace renders do not establish authentication correctness. Other browser engines, assistive technology, and audience recognition remain independently unverified.

The focused finish review matched the approved artwork, vector files, download shelf, and application integration without requesting UI changes. Its sole material request was completion of the durable brand records. PRODUCT.md, both DESIGN.md files, and their token-bearing sidecars now record the accepted identity and Brand Black token; the reviewer scored that persistence fix resolved and returned `ship` for that fix. This is a scoped branding review, not a broader application audit.

## Related notes

- [Visual identity reference](visual-identity.md)
- [Logo concept history](logo-concepts.md)
- [Frontend structure](../architecture/frontend.md)
