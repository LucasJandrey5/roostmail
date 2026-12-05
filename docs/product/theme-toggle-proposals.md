---
title: Animated Theme Toggle Proposals
type: subject
status: implemented
tags: [product, design, theme, motion]
---

# Animated Theme Toggle Proposals

## Purpose and status

Compare three owner-requested animated replacements for the light/dark buttons inside Mail preferences. The owner asked for online animation references and three interactive mocks before choosing. [The comparison](../../design/theme-toggle-proposals.html) is a local preview. On 2026-12-04 the owner selected option 2, Slider; it is implemented in Mail preferences. Orbit and Horizon remain comparison alternatives.

The mocks retain the current neutral colors, DM Sans, menu geometry, language/layout context and settings row. Only the theme-control design and motion differ. Interaction changes the preview’s own light/dark appearance; it does not write application preferences or invoke mail/provider operations. Surrounding menu rows are context, not a full settings implementation.

## Alternatives

| Name | Interaction and motion | Default duration | Design intent |
| --- | --- | --- | --- |
| Orbit | One compact circular button. Sun and moon rotate, shrink/grow and crossfade with a brief bounded blur. | 300 ms | Minimal space and a recognizable icon interaction. |
| Slider | A pill switch moves its thumb horizontally; the sun/moon inside the thumb rotate and crossfade. | 380 ms | Explicit on/off geometry and a clear dark-mode state. |
| Horizon | The entire appearance row is clickable. The sun drops behind a clipped horizon as the moon and small stars rise. | 520 ms | A more expressive day/night transition while retaining the neutral palette. |

Each is a native button with `role="switch"`, a stable Dark mode label, `aria-checked` and a visible current-mode label. Pointer, Enter and Space toggle the local state. New activations reverse declarative transitions from their current position. Nothing plays automatically on load or carousel navigation. All variants have the same stage height and retain independent state when switching designs.

System reduced motion removes spatial transitions and delay while keeping the final state readable. Optional host design controls adjust duration (150–800 ms) and simulate reduced motion independently for each mock. Controls are about 44px or larger, labels remain visible and the menu fits narrow screens. Icons use the host-provided Lucide library.

## Selected implementation

Option 2, Slider, replaces the two appearance buttons inside the Mail gear. [ThemeSwitcher](../../frontend/src/features/setup/theme-switcher.tsx) exposes a `slider` variant with [scoped styles](../../frontend/src/features/setup/theme-switcher.module.css). The thumb travels 44px over 380ms while its sun/moon rotate and crossfade, using the existing neutral theme roles. The switch is 88 × 44px and shows the localized appearance/current-theme labels beside it.

The native button exposes `role="switch"`, a stable localized Dark theme name and `aria-checked`; pointer, Enter and Space toggle the existing shared theme preference. System appearance, saved selection, cross-tab updates and blocked-storage fallback reuse the existing subscription. Reduced motion removes transitions while preserving the checked state, icon and visible label. Other screens retain the default segmented variant. No dependency, API or provider behavior changes.

## Research and interpretation

These are original adaptations of interaction ideas, not imports of the source components or dependency selections:

- [Building a theme switch component, web.dev](https://web.dev/articles/building/a-theme-switch-component): compact sun/moon feedback, masked transformation and reduced-motion-aware state changes. Orbit uses a rotation/crossfade interpretation with the existing icon system.
- [Classic, Toggles.dev](https://toggles.dev/toggles/classic) and [Within, Toggles.dev](https://toggles.dev/toggles/within): small single-control sun/moon transitions, used as additional motion references.
- [Switch, Radix Primitives](https://www.radix-ui.com/primitives/docs/components/switch): switch/thumb composition and keyboard/checked-state semantics, adapted into Slider without adding Radix.
- [Horizon, Toggles.dev](https://toggles.dev/toggles/horizon): horizon-inspired animated theme feedback, reinterpreted as a bounded scene on a complete preference row.

The original reference implementations may use different SVG geometry, colors, frameworks or packages. No reference library was installed; the selected implementation uses React, Lucide and CSS already present in the application.

## Implementation locations

- [Interactive fragment](../../design/theme-toggle-proposals.html).
- Current [preferences panel](../../frontend/src/features/auth/workspace-preferences.tsx), [scoped panel styles](../../frontend/src/features/auth/workspace-preferences.module.css) and [theme control](../../frontend/src/features/setup/theme-switcher.tsx), inspected as incumbent context.
- [Mail preferences behavior](../features/mail-navigation.md#workspace-preferences) and [design conventions](../../DESIGN.md#mail-preferences-and-sidebar-compose).

## Verification

### Local preview

The comparison is available at `http://localhost:3103/` while the local preview process is running. Serve the fragment with the visualization renderer (outside the application runtime):

```sh
python3 "$HOME/.codex/plugins/cache/openai-curated-remote/visualize/1.0.89/skills/visualize/scripts/render.py" design/theme-toggle-proposals.html --serve --port 3103
```

The server binds to loopback and serves only the comparison. HTTP access and all three interactive variants were verified in Chromium through this address.

### Interaction checks

The fragment is under 15 KiB, has literal markup, no remote API calls, one unique root and exactly three named variants. The focused mechanical detector returned no findings. A standalone wrapper was generated with the visualization renderer for Chromium inspection.

Six Chromium combinations (three variants at desktop 900px and narrow 360px widths) passed pointer/Space toggling in both directions, checked-state updates and menu containment, with no runtime errors. All three icon transitions compute to zero duration under emulated reduced motion. Initial light desktop/narrow captures were inspected under `/tmp/roostmail-theme-*`. A final 360px Chromium pass used the real carousel controls to reveal each variant, confirmed active CSS animations (six for Orbit, five for Slider and six for Horizon), interrupted/reversed each sequence and finished with the correct dark label/checked state. All animations settled, switching back retained independent local state and no runtime errors occurred. Dark Slider/Horizon captures were visually inspected in the bounded confirmation pass.

These original checks cover the comparison preview. Selected-implementation checks are recorded below; backend/provider tests, physical devices, other browser engines and complete assistive-technology behavior remain outside this frontend-only task.

### Selected Slider verification

The 12 desktop/mobile preferences cases passed after integration, covering the selected switch, keyboard, system appearance, saved choices after reload, reduced motion, blocked storage, locale/layout continuity and menu dismissal. TypeScript/route generation, full ESLint, translation parity/ICU checks (669 messages per locale), the production build and focused mechanical detection passed. Fourteen additional desktop/mobile layout/navigation/reader/search/sidebar cases passed (26 total). A separate Chromium probe confirmed active/reversible motion, final 44px thumb travel and external preference updates. Light and Portuguese dark captures at 1440px and 320px were visually inspected with no horizontal overflow. [Testing](../engineering/testing.md#mail-theme-slider) records the complete focused verification and remaining limits.

## Related notes

- [Product index](index.md)
- [Visual identity](visual-identity.md)
- [Mail navigation](../features/mail-navigation.md)

All 60 relative file links in the affected proposal/index/navigation notes resolved. Changed-file whitespace and fragment JavaScript syntax checks passed.
