---
title: "SQLite WAL checkpointing"
summary: "How write-ahead log readers and writers share a single database file."
tags: [sqlite, storage, wal]
---

SQLite WAL mode appends committed frames to the write-ahead log so readers do
not block the writer. A checkpoint folds those frames back into the main
database file. `PRAGMA busy_timeout` gives a second writer time to finish.

See [SQLite backup and restore](backup-restore.md) for copying a live WAL
database safely, and [SQLite VACUUM](sqlite-vacuum.md) for reclaiming pages
after large deletes.
