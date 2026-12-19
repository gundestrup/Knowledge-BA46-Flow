---
title: "Distributed tracing spans"
summary: "Propagating trace context and naming spans after operations."
tags: [tracing, observability, spans]
---

A span records one unit of work with a name, duration, status and attributes.
Propagate W3C `traceparent` context across HTTP and message boundaries, and
name spans after the operation rather than the library call.

Join traces with [Structured log levels](log-levels.md) by request ID and use
[Synthetic browser checks](synthetic-checks.md) to verify end-to-end traces.
