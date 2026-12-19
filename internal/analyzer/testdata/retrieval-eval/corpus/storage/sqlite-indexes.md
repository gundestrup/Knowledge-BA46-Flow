---
title: "SQLite query planner indexes"
summary: "Covering indexes and ANALYZE statistics for stable query plans."
tags: [sqlite, indexes, performance]
---

SQLite chooses an index using stored statistics from `ANALYZE`; without them
the query planner may scan a table or pick the wrong index. Covering indexes
avoid table lookups for common lookups.

Use `EXPLAIN QUERY PLAN` to check join order and temporary B-trees. Table
growth changes plans; see [SQLite VACUUM and auto_vacuum](sqlite-vacuum.md)
for maintaining the file after deletions.
