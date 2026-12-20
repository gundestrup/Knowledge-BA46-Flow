# Smarter evidence dependents — v2: why the queue showed 336 documents

Date: 2026-12-19 (post-review revision; implementation landed 2026-12-19).
Reviewed against the production `engineering-memory` corpus, the completed job
169, and the scan/analyze/apply paths in KBM-flow plus the
knowledge-base-mcp-server v0.4.0 hashing/refresh behavior.

## Short answer

The 336-document queue was a **real evidence-convergence wave**, not a new
oscillation. Job 169 analyzed 334 of 336 documents; a dry-run on a backup taken
after it completed reports **2 direct items and 0 dependents**. Those two are
malformed-frontmatter notes.

However, the whole-program review found three concrete defects in the post-apply
restamp that can make accepted frontmatter-only edits look unfinished on later
runs:

1. `MarkAppliedCurrent` compares incompatible raw and semantic body hashes. On
   notes whose body contains internal Markdown links or inline code, an
   accepted title/tag-only edit can stay pending after `apply`.
2. `MarkAppliedCurrent` updates lineage stamps but never sets
   `documents.status` back to `analyzed`. Even a successful frontmatter-only
   restamp leaves the row displayed as `pending` until a later analysis.
3. The stored evidence record is not rebuilt after a frontmatter-only apply.
   If the accepted edit changes the document's own validation context — for
   example removing an invalid `related` target — the next sweep requeues the
   applied note as a dependent with `validation context changed`.

Fix these first, before changing the broader invalidation policy.

## Review verdict

- **Confirmed correct:** the queue was a genuine convergence wave, not a
  phantom re-analysis loop; the MCP-server compatibility analysis is accurate;
  the raw-vs-semantic body hash defect in `MarkAppliedCurrent` is real; and the
  proposed raw-to-raw comparison is the right minimal fix without a schema
  migration.
- **Missing from the first version of this document (now added):**
  - `documents.status` is never restored to `analyzed` after a successful
    frontmatter-only restamp;
  - the stored evidence record is not rebuilt, so an accepted edit that changes
    the document's own validation context can requeue the applied note itself;
  - `seen_fm_sha256` has the same raw-vs-semantic inconsistency as
    `seen_body_sha256`;
  - the existing `TestApplyRestampsFrontmatterChange` is too weak to catch any
    of this (no internal body link, no status assertion, and no configured
    extensions in its fixture);
  - accepted title/summary edits are written to the file but not refreshed into
    `documents.title`/`documents.summary`, leaving dashboard metadata stale.
- **Revised fix order:** complete the post-apply restamp first — consistent raw
  hashes, `status='analyzed'`, rebuilt evidence, and a metadata refresh. Only
  after that, re-measure whether annotation-only candidate invalidation still
  needs a policy change.

## Evidence from production

### Queue history

| Job | When (UTC) | Queue at start                             | Outcome / note                             |
| --- | ---------- | ------------------------------------------ | ------------------------------------------ |
| 161 | 2026-12-04 | 32 direct + 328 dependents                 | 357 analyzed; 3 failed                     |
| 162 | 2026-12-18 | 62 direct + 320 dependents; 54 new/changed | 379 analyzed; 2 failed                     |
| 163 | 2026-12-18 | 7 direct + 148 dependents                  | 153 analyzed; 2 failed                     |
| 164 | 2026-12-18 | 74 direct + 348 dependents                 | 141 analyzed; **280 failed** (cloud model) |
| 165 | 2026-12-18 | 49 direct + 344 dependents                 | 390 analyzed; 2 failed                     |
| 166 | 2026-12-18 | 26 direct + 235 dependents                 | 259 analyzed; 2 failed                     |
| 169 | 2026-12-19 | **17 direct + 319 dependents = 336**       | **334 analyzed; 2 failed; completed**      |

Job 169's dependent breakdown: **269 consumed evidence changed**, 23 entity
source changed, 19 embedding neighbor changed, 7 inbound graph edges changed,
1 new inbound reference. The bounded embedding/entity arms are not the main
cause; exact recorded candidate evidence is.

### Post-job-169 verification

A read-only `analyze --dry-run` against an SQLite backup taken after job 169
completed reports:

```text
analyze: 2 queued directly (semantic changes 2, prompt/policy changes 0, model drift 0, unstamped 2)
         +0 unchanged via changed evidence -> 2 total
```

The two direct items are:

- `lessons-learned/go-build-vcs-stamping-ci-containers.md`
- `lessons-learned/activerecord-searchable-ascii-only-sanitizer.md`

There are also 9 documents whose stored `last_error` records earlier
DNS/HTTP-502 failures against `ollama.com`, but their analysis stamps are
current and they are not part of the dry-run queue. Job 164's 280 cloud
failures and the quota/DNS errors explain why earlier runs did not fully
converge.

### The corpus did change

The working tree has 137 files differing from HEAD. A semantic-hash comparison
against HEAD found **54 semantic frontmatter changes and 0 body changes**. The
field breakdown is overwhelmingly metadata:

- `tags`: 52 files
- `related`: 29 files (graph-only; excluded from semantic content)
- `document_id`: 7 files (identity; excluded from semantic content)
- `title`: 4 files
- `kbm`: 49 files (operational metadata; excluded from semantic content)

Examples include tag additions on `frameworks/README.md`, `cms/hugo.md` and
`patterns/npm-supply-chain-hardening.md`. Small tag/title edits are still
semantic to KBM-flow because title/summary/tags participate in the semantic
fingerprint and candidate retrieval.

One measurement caveat: `analyze --dry-run` deliberately uses the latest scan
snapshot and does not scan. A dry-run taken before the late-2026-12-18 edits
were scanned cannot see those edits; the real `run` scans first.

## Whole-program interaction with knowledge-base-mcp-server

The operating loop is:

```text
scan → analyze/tasks → review → apply → MCP reindex
```

- **Scan** computes the strict canonical hash, raw frontmatter/body hashes,
  semantic frontmatter/body hashes, a similarity sketch and task fingerprints.
  It may insert a missing `document_id`; that write is hash-neutral. Internal
  links are indexed locally. No model or MCP index call runs.
- **Analyze/tasks** read current files after the preflight scan, rank at most
  16 candidates using entity mentions, semantic embeddings, shingle overlap and
  FTS5, and record evidence v3 for consumed context. Unchanged notes are queued
  only when recorded/projected evidence changes. Failed model calls do not stamp
  the current lineage, so they remain work for the next run.
- **Review** stores suggestions; nothing is written to notes.
- **Apply** is the normal file-mutation path. It revalidates the strict source
  hash and proposal guards, writes accepted edits, records applied graph-edge
  provenance, restamps frontmatter-only writes, and touches
  `.reindex-trigger` once after a successful batch. `check-links` and
  `freshness` additionally write the tool-owned `kbm` block; those writes do
  not touch the trigger and are excluded from KBM-flow hashes.
- **MCP server refresh** is per file. On the aligned v0.4.0 server,
  `document_id`, `summary`, `related`, `links` and nested `kbm` are free for the
  index; `title`, `tags`, lifecycle/privacy fields, `contradicted_by` and body
  text re-embed the edited file. The server does not own KBM-flow's link graph
  or evidence state, and KBM-flow does not use `find_related` for invalidation.

The important consequence: a fix that only changes SQLite lineage/evidence
stamps creates no MCP re-embed work for unchanged consumers. Only files that
`apply` actually rewrote can cost the server a re-embed.

## Root cause and fix priorities

### 1. Fix first: the post-apply restamp is incomplete

`SaveAnalysis` stores:

```text
seen_fm_sha256   = doc.FmSHA256       (raw canonical frontmatter)
seen_body_sha256 = doc.BodySHA256     (raw canonical body)
```

`MarkAppliedCurrent` currently does the equivalent of:

```sql
UPDATE documents SET seen_fm_sha256=semantic_frontmatter_sha256 WHERE path=?;

UPDATE documents SET analyzed_sha256=analysis_input_sha256,
    analyzed_semantic_sha256=semantic_sha256, seen_body_sha256=semantic_body_sha256
WHERE path=? AND seen_body_sha256=semantic_body_sha256;
```

The second update compares a **raw body hash** to a **semantic body hash**.
`links.SemanticBody` replaces internal Markdown links with their labels (and
masks inline code), so the two differ on ordinary link-bearing notes. When that
happens, an accepted frontmatter-only apply fails to restamp the analysis
lineage, and the note remains pending on the next scan. The same code also
writes `seen_fm_sha256` from the semantic frontmatter while normal analysis
stores the raw frontmatter hash; those should use one consistent representation
as well. Finally, neither update restores `status='analyzed'`, so even a
successful restamp leaves the document row displayed as `pending`.

**Reproduced on the current code:** after a real scan of `note.md` whose body
contains `[Other](other.md)`, an accepted tags-only `expand` followed by
`apply` and `scan` leaves `note.md` in `db.Pending`. Its hashes show the
problem: raw `body_sha256` = `1d1cd6c9…`, semantic body = `c77122f0…`, and
`seen_body_sha256` = `1d1cd6c9…`. With a plain, link-free body the lineage
restamp succeeds, but the row still ends with `status="pending"` while
`analyzed_sha256 == analysis_input_sha256`.

The evidence defect is also reproducible: start with
`related: [missing.md]`, store a v3 evidence record whose
`validation_context` names that unresolved target, accept an edit that removes
the invalid edge, and run `apply` + `scan`. `EstimateAnalysis` then reports
`pending=0`, `dependents=1`, with `note.md` queued as
`validation context changed` — the applied note itself.

Production shows both defects:

- 526 of 661 scanned documents have `body_sha256 <> semantic_body_sha256`, so
  the raw-vs-semantic guard can fail on most ordinary notes.
- 657 of 661 have `fm_sha256 <> semantic_frontmatter_sha256`, so the semantic
  `seen_fm` write is inconsistent with the raw frontmatter representation used
  elsewhere.
- 18 of the 54 worktree files with semantic frontmatter changes also have
  differing raw/semantic body hashes; if those changes came from accepted
  applies, they could have re-pended under the current guard.
- The post-job-169 database already has two rows with
  `status='pending'` but `analysis_input_sha256 == analyzed_sha256` — exactly
  the status defect's signature.

The existing `TestApplyRestampsFrontmatterChange` does not catch these defects:
its body has no internal Markdown link, so raw and semantic body hashes
coincide, and it only checks `db.Pending` — not `documents.status` or the
evidence sweep. Its hand-built fixture also leaves `extensions` unset, so a
subsequent scan can mark the note missing instead of proving that it stays
analyzed. The body-changing test is more realistic and correctly sets `.md`
extensions.

**Minimal fix (no schema migration):** compare like with like. Keep the existing
raw `seen_*` representation and change the apply guard to compare the current
raw body hash against the recorded raw body hash, e.g. `seen_body_sha256 =
body_sha256` in the `WHERE` clause (and store the raw body hash when updating).
Use `fm_sha256` for the frontmatter seen stamp as well. In the same successful
restamp update, set `status='analyzed'`. Rebuild the deterministic evidence
record for frontmatter-only applies — candidate paths, typed inbound edges,
siblings and validation context — and persist it through the existing evidence
restamp path; an exported analyzer helper called from `Apply` after
`RestampApplied` avoids an import cycle. Keep the hash, status and evidence
updates in one restamp step — the current two independent SQL updates can
leave `seen_fm` current while the analysis lineage is not. A raw body change —
including a body-link destination edit — remains conservative and stays
pending. Do not switch existing stored hashes to semantic values without a
migration.

### Additional consistency gap (not queue-critical)

`Apply` writes an accepted title/summary change to the file, but
`documents.title` and `documents.summary` are not refreshed from the applied
frontmatter; they only change when a later analysis or enrichment saves
metadata. The dashboard reads `documents.title`, so an accepted title edit can
leave the document table showing the old title. Consider refreshing stored
title/summary from the applied frontmatter in the same restamp step. This does
not affect the analysis queue, but it is part of making the post-apply state
internally consistent.

### 2. Only then consider annotation-only dependent policy

The large dependent count also reflects real exact evidence invalidation:
semantic frontmatter edits on highly-consumed notes/indexes make those notes
changed seeds, and consumers whose recorded candidate evidence contains them
are queued. This is why metadata edits can fan out to hundreds of notes.

If repeat queues remain expensive **after** the post-apply restamp fixes,
consider a separate, measured policy change:

- classify changed sources as annotation-only only when the body and all
  body-derived/merge evidence are unchanged and only title/summary/tags changed;
- rebuild deterministic candidate ranking and restamp those consumers instead
  of calling the full analysis model;
- keep body, lifecycle/privacy, `contradicted_by`, removal, graph-kind and
  merge-body changes on full analysis;
- document that candidate annotations/scores are retrieval hints, not fresh
  facts about the unchanged consumer.

Do not implement this policy first: the post-apply restamp defects are
correctness problems and cheaper, unambiguous fixes. Measure again after they
land.

### 3. Clear the direct backlog separately

Repair the two malformed YAML notes. They cannot be restamped safely because
frontmatter parsing fails. For cloud failures, use the configured local model
for large convergence runs or wait for quota/DNS health instead of repeating
failed cloud runs.

## Verification plan

Status: code fixes and tests for items 1–6 are implemented in
`internal/database/evidence_state.go`, `internal/scanner/scanner.go`,
`internal/analyzer/evidence.go`, `internal/review/review.go`, and
`internal/analyzer/apply_restamp_test.go` / `internal/review/apply_regression_test.go`.
Items 7–8 were verified on a disposable production copy and on production
respectively.

1. ✅ Add a real-scan regression test for an accepted tags-only edit on a note
   whose body contains an internal Markdown link. After `apply` + `scan`, the
   note must not be pending, its analysis/evidence lineage must be current, and
   `documents.status` must be `analyzed`.
2. ✅ Add the same status assertion for a link-free frontmatter-only apply; the
   lineage may already restamp there, but the row must not remain
   `status='pending'`.
3. ✅ Add a regression test for an accepted edit that removes an invalid
   `related` target: after `apply` + `scan`, `EstimateAnalysis` must report
   zero direct items and zero dependents for that note, and its rebuilt
   evidence's `validation_context` must match the current frontmatter.
4. ✅ Keep the body-changing apply test: a real body edit must remain pending,
   including in `documents.status`.
5. ✅ Add a graph/frontmatter test with `related`, `document_id` and `kbm` present
   so `seen_fm_sha256` is checked for the same raw/semantic consistency.
6. ✅ Fix the existing fm-only apply test to use `.md` extensions and a real scan,
   then add the link-bearing case so the test cannot pass by marking the note
   missing.
7. ✅ Production-copy check after the fix: on a disposable copy of the
   production repo/DB, an accepted tags-only apply to link-bearing
   `frameworks/README.md` produced **0 direct + 0 dependents**, left status
   `analyzed`, restored raw `seen_body=body` and `seen_fm=fm`, and refreshed
   metadata. A direct body edit to the same index note then queued **1 direct +
   176 consumed-evidence dependents**, confirming body changes remain
   conservative.
8. ✅ Repair the two malformed notes and run analysis successfully. Fixed the
   quoted title in `go-build-vcs-stamping-ci-containers.md` and the escaped
   backslash title in `activerecord-searchable-ascii-only-sanitizer.md`, scanned
   and analyzed with local `gemma3:12b`. The production dry-run now reports
   **0 direct + 0 dependents**.

## Compatibility with knowledge-base-mcp-server

- The hash fix changes only SQLite lineage/evidence stamps. It writes no
  additional Markdown files and no extra reindex trigger, so unchanged
  consumers cost the MCP server nothing.
- The existing apply-time `server_impact` classification remains valid:
  title/tag edits re-embed the edited file; `related`/`links`/`kbm` and
  `document_id` remain free on server v0.4.0.
- The fix does not change the MCP transport, `reindex_status` panel,
  `reindex_trigger_path`, ingest filters, `.kb-policy.json` enforcement or the
  server-owned FAISS index.
- Do not replace KBM-flow's document-reference/evidence tracking with the MCP
  server's `find_related`; that is a retrieval API, not the maintenance graph.
