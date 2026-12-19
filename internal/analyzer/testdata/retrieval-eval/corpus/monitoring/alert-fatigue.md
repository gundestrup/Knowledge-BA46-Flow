---
title: "Alert fatigue and SLO burn"
summary: "Multi-window burn-rate alerts that page only on real budget loss."
tags: [monitoring, alerts, reliability]
---

Alert on symptoms (SLO burn rate, error ratio, latency) rather than causes
like high CPU. Multi-window burn-rate alerts page when the error budget is
being consumed fast and use a slower window to avoid flapping.

Keep dashboards focused on the same signals; see
[Dashboard layout for on-call](dashboard-layout.md) and
[Prometheus metric naming](prometheus-metrics.md).
