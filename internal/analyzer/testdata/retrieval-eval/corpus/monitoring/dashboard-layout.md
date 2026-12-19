---
title: "Dashboard layout for on-call"
summary: "Placing SLO health, error budget and recent changes first."
tags: [monitoring, dashboards, on-call]
---

An on-call dashboard opens with service health, SLO burn and recent deploys,
then drills into latency, error ratio and saturation. Keep one question per
row and avoid duplicating alert thresholds that already page.

Signal choices follow [Alert fatigue and SLO burn](alert-fatigue.md); metric
names follow [Prometheus metric naming](prometheus-metrics.md).
