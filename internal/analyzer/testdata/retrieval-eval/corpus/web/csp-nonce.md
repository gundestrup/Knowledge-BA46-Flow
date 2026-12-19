---
title: "CSP nonces and strict-dynamic"
summary: "Per-response script nonces combined with strict-dynamic trust."
tags: [csp, security, headers]
---

A per-response CSP nonce identifies the scripts the server authored.
`strict-dynamic` lets a trusted nonce-loaded script append further scripts
without enumerating every host in `script-src`.

Nonces must be unpredictable and change on every response. Combine them with
`object-src 'none'` and `base-uri 'none'`. The Alpine case is covered in
[Alpine.js under strict CSP](alpine-csp.md).
