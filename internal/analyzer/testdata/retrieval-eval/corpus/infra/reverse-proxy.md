---
title: "Caddy reverse proxy headers"
summary: "Forwarded headers, TLS termination and upstream health in Caddy."
tags: [caddy, proxy, headers]
---

A Caddy reverse proxy terminates TLS and forwards `X-Forwarded-Proto` and
`X-Forwarded-For` to the upstream app. Set `trusted_proxies` so the app trusts
only the proxy chain and does not accept spoofed client addresses.

Upstream startup order still matters when the backend is a container; pair
this with [Docker HEALTHCHECK and readiness](docker-healthcheck.md) and
[Compose depends_on conditions](compose-depends.md).
