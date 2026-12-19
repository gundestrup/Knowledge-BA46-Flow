---
title: "Prometheus metric naming"
summary: "Counters, gauges and histograms with stable labels."
tags: [monitoring, prometheus, metrics]
---

Prometheus metric names should describe the unit and type: `_total` for
counters, base units for gauges and `_seconds` for histograms. Keep label
values bounded; never label with user IDs, request paths or error messages.

Histogram bucket boundaries should fit the service SLO; see
[Alert fatigue and SLO burn](alert-fatigue.md) and
[Health endpoint design](health-endpoints.md).
