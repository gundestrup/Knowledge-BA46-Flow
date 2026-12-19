---
title: "Metric retention policies"
summary: "Downsampling and retention windows for long-term metrics."
tags: [monitoring, storage, retention]
---

Keep raw metrics for a short window, then downsample to longer intervals for
dashboards and capacity planning. Retention should match SLO reporting needs
and storage cost; high-cardinality labels multiply series count and shorten
usable retention.

Storage costs connect to [Prometheus metric naming](prometheus-metrics.md);
alerting windows are set in [Alert fatigue and SLO burn](alert-fatigue.md).
