---
title: "Synthetic browser checks"
summary: "Scheduled Playwright probes for critical user journeys."
tags: [monitoring, testing, synthetic]
---

Synthetic checks run a small browser script on a schedule from outside the
network, covering login, checkout or search paths that unit tests cannot see.
Assert on visible readiness and collect console/network errors; avoid brittle
CSS selectors by using accessible labels.

Trace slow journeys with [Distributed tracing spans](tracing-spans.md) and
report failures through [Alert fatigue and SLO burn](alert-fatigue.md).
