---
title: "CSP report-only rollout"
summary: "Testing a Content-Security-Policy before enforcing it."
tags: [csp, security, monitoring]
---

A `Content-Security-Policy-Report-Only` header logs violations without
blocking scripts. Collect reports at a dedicated endpoint, reduce noise from
browser extensions, then promote the policy to enforcing once violations stop.

Start from [CSP nonces and strict-dynamic](csp-nonce.md) and the
[Alpine.js under strict CSP](alpine-csp.md) build so the enforcing policy does
not break existing scripts.
