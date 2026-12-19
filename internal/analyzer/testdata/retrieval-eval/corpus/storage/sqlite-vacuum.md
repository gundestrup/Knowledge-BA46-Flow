---
title: "SQLite VACUUM and auto_vacuum"
summary: "Reclaiming free pages and compacting the database file."
tags: [sqlite, storage, maintenance]
---

VACUUM rebuilds the whole SQLite database file and reclaims free pages left by
large deletes. `auto_vacuum=FULL` or `INCREMENTAL` shrinks the file after
deletes without a full rewrite, at some write-amplification cost.

WAL checkpoints and VACUUM interact: prefer running VACUUM while no long
write-ahead log reader is active. This is a maintenance companion to
[SQLite WAL checkpointing](sqlite-wal.md).
