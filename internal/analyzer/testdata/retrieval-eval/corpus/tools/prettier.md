---
title: "Prettier markdown and JS formatting"
summary: "Pinned Prettier version with deterministic formatting checks."
tags: [formatting, prettier, tooling]
---

A pinned Prettier version formats Markdown, JSON, JavaScript and CSS the same
way locally and in CI. Run `prettier --check` in the pre-commit hook and use
`--write` only on staged files to keep diffs focused.

Prettier is one hook among gofmt and vet; see
[Pre-commit lint configuration](lint-config.md) and
[Git hooks and staged checks](git-hooks.md).
