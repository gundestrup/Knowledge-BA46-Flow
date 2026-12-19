---
title: "Caddy static file caching"
summary: "Serving hashed assets with immutable cache headers."
tags: [caddy, caching, headers]
---

Caddy can set `Cache-Control: public, max-age=31536000, immutable` for
content-hashed files while keeping HTML uncached. Use `file` matchers or a
dedicated assets route so a stale hashed name never collides with new bytes.

Hashing comes from [ESM bundling and cache busting](../web/js-bundling.md);
proxy forwarding is described in [Caddy reverse proxy headers](reverse-proxy.md).
