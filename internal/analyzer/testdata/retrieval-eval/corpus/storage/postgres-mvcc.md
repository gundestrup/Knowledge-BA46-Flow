---
title: "PostgreSQL MVCC and vacuum"
summary: "Multiversion concurrency keeps readers from blocking writers."
tags: [postgresql, storage, transactions]
---

PostgreSQL MVCC keeps old row versions visible to open snapshots while newer
transactions update the current tuple. VACUUM removes dead versions after no
snapshot can see them; wraparound protection forces freezes.

Unlike SQLite WAL, MVCC bloat accumulates in the main heap until autovacuum
catches up. Compare [SQLite WAL checkpointing](sqlite-wal.md) for a
single-writer storage engine.
