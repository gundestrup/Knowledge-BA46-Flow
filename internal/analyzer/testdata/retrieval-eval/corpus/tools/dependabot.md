---
title: "Dependabot update groups"
summary: "Grouping dependency bumps and controlling open pull requests."
tags: [ci, dependencies, dependabot]
---

Dependabot configuration groups related package updates into one pull request,
limits open update PRs per ecosystem and sets a review schedule. Grouping
reduces CI churn but keep security updates ungrouped or prioritized so urgent
patches are not blocked behind routine bumps.

CI verification runs through [GitHub Actions dependency caching](ci-caching.md);
version bumps follow [Semantic versioning and releases](semver-release.md).
