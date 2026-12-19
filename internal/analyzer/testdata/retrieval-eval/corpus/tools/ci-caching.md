---
title: "GitHub Actions dependency caching"
summary: "Cache keys derived from lockfile hashes and restore-key fallbacks."
tags: [ci, caching, github-actions]
---

GitHub Actions caches are keyed by OS, tool version and a hash of the lockfile.
A restore-key fallback can reuse a slightly older cache while still saving a
fresh entry after install. Cache only package downloads, never build outputs
that depend on secrets.

Pre-commit hooks can share the same cache in CI; see
[Pre-commit lint configuration](lint-config.md). Release tagging is covered by
[Semantic versioning and releases](semver-release.md).
