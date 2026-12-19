---
title: "SQLite backup and restore"
summary: "Copying a live SQLite database safely with the online backup API."
tags: [sqlite, backup, operations]
---

The SQLite online backup API copies a consistent snapshot while the source is
being written. Copying `state.db` with a plain file copy can miss committed
WAL frames or capture a torn page.

For WAL databases, checkpoint and copy `state.db`, `state.db-wal` and
`state.db-shm` together or use `.backup`. See
[SQLite WAL checkpointing](sqlite-wal.md) before scripting a backup job and
[Additive schema migrations](migrations.md) before restoring an older schema.
