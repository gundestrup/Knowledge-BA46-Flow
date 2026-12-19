---
title: "Structured log levels"
summary: "Using structured JSON logs with meaningful error and warn levels."
tags: [logging, observability, levels]
---

Structured logs carry stable keys: timestamp, level, service, request ID and
message. Reserve error for actionable failures, warn for degraded behavior and
info for significant state changes; debug output should be sampled or disabled
in production.

Log volume is bounded by [Docker log rotation](../infra/docker-logs.md) and
correlated with traces through [Distributed tracing spans](tracing-spans.md).
