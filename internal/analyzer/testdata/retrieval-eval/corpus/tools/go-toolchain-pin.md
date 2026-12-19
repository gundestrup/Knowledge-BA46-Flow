---
title: "Pinning the Go toolchain"
summary: "Matching go.mod toolchain versions across local and CI builds."
tags: [go, toolchain, ci]
---

Pin the Go version in `go.mod` and keep CI images and local tooling aligned.
A newer toolchain in CI can change vet output or standard library behavior; a
newer local toolchain can rewrite go.mod unexpectedly. Use `GOTOOLCHAIN=local`
in reproducible environments to catch mismatches early.

See [GitHub Actions dependency caching](ci-caching.md) for caching the toolchain
download and [Pre-commit lint configuration](lint-config.md) for local checks.
