---
title: "Semantic versioning and releases"
summary: "Version bumps, changelog entries and annotated release tags."
tags: [release, semver, changelog]
---

Semantic versioning bumps major for breaking changes, minor for new features
and patch for fixes. Keep the changelog grouped under Added, Changed and Fixed,
and move unreleased notes into the new version heading when tagging.

CI should validate that the tag matches VERSION and the changelog heading; see
[GitHub Actions dependency caching](ci-caching.md) for speeding up that job.
