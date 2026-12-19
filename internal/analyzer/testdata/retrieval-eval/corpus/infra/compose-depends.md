---
title: "Compose depends_on conditions"
summary: "Waiting for healthy services before starting dependent containers."
tags: [docker, compose, startup]
---

Compose `depends_on` starts services in dependency order, but only the
long-syntax condition waits for readiness:

```yaml
depends_on:
  db:
    condition: service_healthy
```

Use a healthcheck on the dependency instead of a fixed sleep. See
[Docker HEALTHCHECK and readiness](docker-healthcheck.md) for probe design and
[Named volumes and bind mounts](docker-volumes.md) for persistent state.
