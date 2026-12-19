---
title: "Kubernetes liveness and readiness probes"
summary: "Avoiding restart loops and premature traffic with distinct probes."
tags: [kubernetes, healthcheck, containers]
---

A Kubernetes readiness probe controls Service endpoints; a liveness probe
restarts a wedged container. Point them at separate endpoints: liveness must
not depend on external services or a transient outage triggers restarts,
while readiness may fail while dependencies recover.

See [Health endpoint design](../monitoring/health-endpoints.md) and compare
[Docker HEALTHCHECK and readiness](docker-healthcheck.md).
