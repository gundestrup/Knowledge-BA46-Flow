---
title: "Compose secrets and env files"
summary: "Passing credentials to Compose services without baking them in images."
tags: [docker, compose, security]
---

Compose `secrets` mounts a file under `/run/secrets` and keeps it out of the
image layer; `env_file` injects variables into the container environment.
Never commit real `.env` values, and avoid passing secrets on the command line
where they appear in process listings.

Compose file structure follows
[Compose depends_on conditions](compose-depends.md) and
[Named volumes and bind mounts](docker-volumes.md) for persistent data.
