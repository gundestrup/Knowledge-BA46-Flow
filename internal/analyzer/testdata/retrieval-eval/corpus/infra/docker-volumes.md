---
title: "Named volumes and bind mounts"
summary: "Choosing persistent Docker volumes versus host bind mounts."
tags: [docker, volumes, storage]
---

Named volumes are managed by Docker and survive container recreation; bind
mounts map a host path directly and depend on host permissions. Back up a
named volume with a temporary container that mounts both volume and backup
directory.

State needed across upgrades belongs in a volume, not in the writable layer.
Related startup ordering is in
[Compose depends_on conditions](compose-depends.md).
