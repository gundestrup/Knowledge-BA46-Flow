---
title: "Git hooks and staged checks"
summary: "Wiring pre-commit and pre-push checks through core.hooksPath."
tags: [git, hooks, tooling]
---

Set `core.hooksPath` to a committed hooks directory so every clone runs the
same scripts. A pre-commit hook checks only staged files for formatting and
lint; a pre-push hook runs the full test suite and build.

Keep hook logic aligned with [Pre-commit lint configuration](lint-config.md)
and cache tool versions in [GitHub Actions dependency caching](ci-caching.md).
