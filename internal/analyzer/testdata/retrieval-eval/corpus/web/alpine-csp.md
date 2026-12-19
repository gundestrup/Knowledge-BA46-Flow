---
title: "Alpine.js under strict CSP"
summary: "Running Alpine directives without unsafe-eval or inline handlers."
tags: [alpine, csp, javascript]
---

A strict Content-Security-Policy blocks Alpine's expression evaluator unless
the CSP allows it. Prefer a build-time CSP-compatible Alpine build or move
logic into a small bundled component; never add `unsafe-eval`.

Scripts need a matching nonce or hash. See
[CSP nonces and strict-dynamic](csp-nonce.md) for header construction and
[ESM bundling and cache busting](js-bundling.md) for emitting immutable assets.
