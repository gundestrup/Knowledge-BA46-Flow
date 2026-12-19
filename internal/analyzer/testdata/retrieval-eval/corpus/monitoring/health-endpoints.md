---
title: "Health endpoint design"
summary: "Separate liveness and readiness endpoints with shallow checks."
tags: [monitoring, health, operations]
---

A health endpoint should answer fast and separately expose liveness and
readiness. Liveness reports whether the process is wedged; readiness reports
whether it can serve traffic, including required dependency state if the
orchestrator should temporarily remove it from rotation.

Container probes consume this contract: see
[Kubernetes liveness and readiness probes](../infra/kubernetes-probes.md) and
[Docker HEALTHCHECK and readiness](../infra/docker-healthcheck.md).
