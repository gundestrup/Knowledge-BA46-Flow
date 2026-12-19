---
title: "Additive schema migrations"
summary: "Versioned SQLite migrations that preserve existing rows and stamps."
tags: [database, migrations, sqlite]
---

Additive schema migrations add columns with safe defaults and backfill derived
state separately, so existing analysis stamps and cached evidence stay valid.
Each migration bumps `PRAGMA user_version` and records its own version check.

A restore from an older backup must run the same migration chain; see
[SQLite backup and restore](backup-restore.md). Large backfills should avoid
holding a write transaction across checkpoints; compare
[SQLite VACUUM and auto_vacuum](sqlite-vacuum.md).
