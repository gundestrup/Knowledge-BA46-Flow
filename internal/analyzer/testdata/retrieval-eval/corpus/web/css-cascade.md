---
title: "CSS cascade layers"
summary: "Ordering stylesheet rules with @layer instead of specificity wars."
tags: [css, cascade, styling]
---

CSS cascade layers group rules under `@layer base, components, utilities` so
later layers win regardless of selector specificity. Unlayered rules outrank
all layers, so keep resets and third-party CSS in named layers.

Layers compose cleanly with utility classes and reduce `!important` usage.
For script-driven UI see [Alpine.js under strict CSP](alpine-csp.md); for asset
fingerprints see [ESM bundling and cache busting](js-bundling.md).
