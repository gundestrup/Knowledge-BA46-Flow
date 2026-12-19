---
title: "Docker log rotation"
summary: "Bounding JSON-file container logs with max-size and max-file."
tags: [docker, logging, operations]
---

Docker's default JSON-file log driver grows without limit unless configured
with `max-size` and `max-file`. Prefer stdout logging from the app and a log
driver that ships or rotates files; mounting a shared host log directory
couples containers to host paths.

Shipping logs belongs with [Structured log levels](../monitoring/log-levels.md)
and [Docker HEALTHCHECK and readiness](docker-healthcheck.md) covers container
state.
