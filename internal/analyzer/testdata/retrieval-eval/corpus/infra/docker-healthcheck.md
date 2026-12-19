---
title: "Docker HEALTHCHECK and readiness"
summary: "Using container health checks to gate restarts and dependents."
tags: [docker, healthcheck, containers]
---

A Docker HEALTHCHECK runs a small probe inside the container and records
healthy or unhealthy state. Orchestrators use readiness probes to stop routing
traffic; restart policies use liveness probes to replace wedged processes.

Make probes cheap, deterministic and independent of external services. Compose
can wait for this state with
[Compose depends_on conditions](compose-depends.md).
