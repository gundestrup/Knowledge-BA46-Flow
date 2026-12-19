---
title: "MySQL InnoDB redo log"
summary: "Crash recovery, dirty pages and redo log capacity in InnoDB."
tags: [mysql, storage, transactions]
---

InnoDB writes committed changes to the redo log before flushing dirty pages,
so a crash replays the log forward. A too-small redo log forces frequent
checkpoints and write stalls; monitor log capacity separately from buffer pool
hit rate.

Purge threads remove old undo versions, similar to
[PostgreSQL MVCC and vacuum](postgres-mvcc.md). SQLite uses a simpler
[SQLite WAL checkpointing](sqlite-wal.md) model.
