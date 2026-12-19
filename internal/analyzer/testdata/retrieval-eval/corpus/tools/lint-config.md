---
title: "Pre-commit lint configuration"
summary: "Formatting, vet and linter hooks that run before every commit."
tags: [lint, pre-commit, tooling]
---

A pre-commit hook should run fast, scoped checks: gofmt, go vet, prettier and
the project linter against staged files. Keep the full test race run for
pre-push so commits stay quick but broken formatting never lands.

Cache tool installations in CI so the hook and CI agree; see
[GitHub Actions dependency caching](ci-caching.md) and
[Semantic versioning and releases](semver-release.md).
