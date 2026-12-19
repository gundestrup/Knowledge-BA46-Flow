---
title: "ESM bundling and cache busting"
summary: "Content-hashed ES module bundles and long-lived cache headers."
tags: [javascript, esm, bundling]
---

An ESM bundler emits a content-hashed filename for each entry and chunk, so a
static server can send immutable cache headers for hashed assets while keeping
HTML uncached. A manifest maps source entry names to emitted files.

Keep the module graph small and avoid `eval` in generated chunks so a strict
[CSP nonces and strict-dynamic](csp-nonce.md) policy still applies. Alpine
bundle details are in [Alpine.js under strict CSP](alpine-csp.md).
