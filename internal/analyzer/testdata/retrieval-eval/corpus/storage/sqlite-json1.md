---
title: "SQLite JSON1 functions"
summary: "Querying and updating JSON columns with json_extract and json_each."
tags: [sqlite, json, queries]
---

SQLite's JSON1 extension evaluates `json_extract`, `json_each` and JSON paths
inside ordinary SQL statements. Generated columns and expression indexes can
index a hot JSON field, but malformed JSON must be checked with `json_valid`
first.

For schema changes that introduce JSON columns, follow
[Additive schema migrations](migrations.md) and keep bulk updates batched so
[SQLite WAL checkpointing](sqlite-wal.md) stays responsive.
