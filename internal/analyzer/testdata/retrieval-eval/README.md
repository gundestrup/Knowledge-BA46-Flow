# Retrieval evaluation corpus

A small synthetic shelf of 40 notes in five topic clusters (SQLite/storage,
web/CSP, Docker/Compose, CI/release tooling and monitoring). `judgments.json`
grades, for a sample of changed notes, which candidate documents a reviewer
would want in the analysis prompt:

- `3` — canonical neighbor (the note a reviewer would expect to see first)
- `2` — strongly related
- `1` — related / useful context

The test harness in `internal/analyzer/retrieval_eval_test.go` parses these
notes, builds candidate signals with the same code paths as analysis
(similarity sketches, deterministic fixture embeddings, entity mentions and
the SQLite FTS5 lexical ranker), then scores `rankCandidates` and alternative
rankers with `internal/retrievaleval` at k = 16.

The fixture embeddings are deterministic hashed token vectors, not output from
the production embedding model. Comparisons between rankers on this corpus are
therefore about ranking behavior, not absolute production retrieval quality.
