---
title: "Vendoring npm assets"
summary: "Committing pinned frontend libraries with recorded provenance."
tags: [npm, supply-chain, vendoring]
---

Vendor frontend assets by downloading a pinned version, checking its hash and
recording the license notice. Do not fetch moving tags during builds; update
through a reviewed script that refreshes third-party notices.

CI pins and dependency updates connect through
[Dependabot update groups](dependabot.md) and
[GitHub Actions dependency caching](ci-caching.md).
