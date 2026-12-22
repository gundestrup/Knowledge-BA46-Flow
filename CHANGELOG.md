# Changelog

Notable changes to Knowledge-BA46-Flow are documented here. Versions follow
Semantic Versioning; unreleased work stays under `Unreleased` until a release
tag is prepared.

<!-- markdownlint-disable MD024 -->
<!-- Added/Changed/Security headings intentionally repeat for each version. -->

## [Unreleased]

## [0.9.1] - 2026-12-22

### Fixed

- "Open work" in the sidebar has an icon, like the other pages.

## [0.9.0] - 2026-12-22

### Added

- Open-work page at `/report/todos`: an overview per registered repository of
  todo files (`TODO.md`, `NAME.todo.md`, `NAME.todo.PART.md`) and code comments
  tagged TODO, FIXME, HACK or BUG, with file and line. NOTE and WARNING are
  collected too and shown on request. The repository table on `/report` links
  each repository to its entries. The scan runs with the local report checks,
  uses no model, and writes nothing to the repositories. See `docs/REPORT.md`.
- `GET /api/report` returns `todos` per repository and `todo_files`,
  `todo_open` and `todo_markers` in the summary (snapshot schema version 5).
  Run a report once to fill them for an existing database.

### Changed

- The UI pages share their head, sidebar, navigation bar and dialog through Go
  templates in `internal/server/static/partials/` instead of a copy per page.
- The report page renders its tiles, total cards, table headers and package
  cards from lists instead of repeated markup, and the Ruby gem and Node/npm
  sections share one implementation. The content is unchanged.
- The CLI and the HTTP server run LLM passes through one package,
  `internal/taskrun`, so the consent rules for cloud and remote models are
  defined once. When a pass of `tasks` (`all`) fails, both now name it in the
  error and keep the finished passes in the job detail.
- `KBM_DEV_STATIC` must point at a directory that also holds the `partials/`
  the pages use; pages are rendered from it on each request.

### Fixed

- The reject dialog now always puts the cursor in its text field. It often
  did not, because the field was still hidden when the page focused it.
- Pressing Enter after typing a reject reason no longer opens the dialog a
  second time.

### Removed

- The unused 2.2 MB `favicon.svg` in the embedded web assets, a compiled e2e
  helper binary in the repository, and functions nothing called.

### Tests

- The browser e2e suite uses every control on the pages and fails when a page
  has one it never used. New scenarios cover remote-model consent against a
  local fake Ollama, leaving dialogs without acting, withdrawing and retiring
  suggestions, paging, the language menu and the mobile menu.
- The e2e check that a dead Ollama makes analysis fail now requires a failed
  document; it previously matched "failed 0".
- `npm run check` runs every `scripts/test-*.mjs` file, including the proposal
  diff tests, which were never connected.
- Development tools: Biome 2.6.11 and Prettier 3.10.3.

## [0.8.1] - 2026-12-21

### Changed

- The apply notice and `apply` output describe the MCP server impact of a
  metadata-only edit as expected under the server's default settings
  ("should be metadata-only", "(default server settings)") instead of stating
  it as fact: `FRONTMATTER_EXTRAS_WIRE_VISIBLE=true` makes those edits re-embed
  and KBM-flow cannot observe that setting.
- `analyze --dry-run` ends with "No analysis, generation or embedding was run
  and nothing was written." rather than "No models were called": model
  selection validation may still read Ollama model metadata when `--model` or
  `--embed-model` is given.
- `docker-compose.yml` pins the MCP server build context to the full commit id
  of v0.4.0 (`301fa2e…`) instead of the movable `v0.4.0` tag.
  `TestMCPServerPinAgreesAcrossDocs` now requires a 40-character commit id and
  checks it against the tag named in the compose comment.

### Fixed

- Dependents whose stored evidence is unparseable or legacy no longer display
  a misleading `[evidence v0]` label in the dashboard or `analyze --dry-run`.
- `retrievaleval` counts a path repeated in a ranking once, so duplicates can
  no longer push Recall@k or nDCG@k above 1, and a `k` below 1 now selects
  nothing consistently for every metric (nDCG previously scored 0 while Recall
  and MRR used the whole list).
- The `ui.kb.estimate_dependent_reasons` Danish translation is present again,
  and the Biome schema version and two CSS specificity warnings are cleared.

### Tests

- The browser e2e suite renders the "Why unchanged notes are queued" list from
  a non-empty estimate and asserts the MCP-server impact in the apply notice,
  so a template the Alpine CSP build cannot parse fails the suite even when the
  fixture has no dependents.

## [0.8.0] - 2026-12-20

### Added

- `dependent_details` in the dry-run estimate and dashboard API now includes
  `triggers` with per-trigger rank, mentions, cosine and overlap scores for
  entity-source and embedding-neighbor dependents.
- Opt-in MCP server index status in the dashboard: set `mcp_url` (or
  `KBM_MCP_URL`) and `MCP_AUTH_TOKEN` in the environment/`.env`, and the
  dashboard shows the server's read-only `reindex_status` output (write lock,
  mutation refresh, last update) via `GET /api/mcp/reindex-status`. The new
  `internal/mcpclient` performs the streamable-HTTP initialize/tools-call/close
  handshake. Disabled by default when `mcp_url` is empty; `config.docker.json`
  enables it for the compose stack.
- The analyzer test suite includes a 40-note labeled retrieval corpus and
  harnesses for candidate ranking and entity/embedding projection precision.
- Markdown parsing now uses the goldmark CommonMark AST through a shared
  `internal/markdown` package, replacing hand-rolled fence, inline-code and
  link scanners in `internal/links` and entity prose scanning. Reference links,
  nested labels, four-backtick fences, indented code and multi-backtick code
  are handled consistently; production semantic hashes were verified unchanged.

### Changed

- Dependent invalidation now classifies body-unchanged annotation edits
  (title/summary/tags only, with protected frontmatter, graph edges and semantic
  body unchanged) as annotation-only. Consumers whose recorded candidate
  evidence cites that source are deterministically restamped instead of
  receiving a full model analysis; body, lifecycle/privacy, `contradicted_by`,
  removal, graph-kind and merge-body changes, and legacy evidence without the
  saved own projections, remain conservative full-analysis triggers.

### Fixed

- Applied frontmatter-only suggestions now restamp with matching raw body and
  frontmatter hashes, restore `documents.status='analyzed'`, refresh applied
  title/summary metadata, and rebuild deterministic evidence so the applied
  note is not requeued as a dependent. Previously link-bearing notes could
  re-pend after apply, leave a stale `pending` status, or requeue themselves on
  a validation-context change.

## [0.7.0] - 2026-12-17

### Added

- The analyze dry-run estimate now explains each unchanged dependent
  individually through `dependent_details`: primary cause, the trigger path or
  inbound edge delta, recorded evidence version, and secondary seed-driven
  causes. The dashboard lists them under "Estimate work". Read-only; no
  invalidation behavior changed.
- `analyze --dry-run` prints the same queue preview from the CLI: direct queue,
  dependents with their triggers and a cause tally. It does not scan, claim a
  job, call a model or write.
- Applied suggestions report `server_impact` (`free` or `reembed`) in the
  `apply` output, `/api/apply` and the dashboard notice, so a batch shows how
  many files the MCP server will re-embed. Advisory only; the reindex trigger
  still fires after every successful batch.
- `docs/MCP_SERVER.md` records the MCP server release KBM-flow is aligned with
  (v0.4.0), what was verified, which edits cost the server a re-embed, and the
  server settings KBM-flow cannot read. A drift test keeps the pinned tag in
  compose, the README, `docs/INSTALLATION.md` and that page in agreement.
- `internal/retrievaleval` provides Recall@k, graded nDCG@k, MRR@k, a
  Reciprocal Rank Fusion helper (c=60, as in the server) and a judgments loader
  for comparing candidate rankers on a labeled local corpus. It is a
  measurement toolkit only; no ranking behavior changed.

### Changed

- `docker-compose.yml` now builds the MCP server from the upstream
  `jeanibarz/knowledge-base-mcp-server` `v0.4.0` tag instead of
  `gundestrup/...#v0.2.1`. The fork publishes no tags, so the old ref did not
  resolve, and v0.2.1 predates the semantic content hash that makes KBM-flow's
  `document_id`/`summary`/`related`/`kbm` stamps free for the server's index.
- npm dev-deps: `prettier` 3.9.10 → 3.10.1, `@biomejs/biome` 2.6.6 →
  2.6.9, `chart.js` 4.6.1 → 4.6.2, `actions/setup-go` → 7.1.0,
  `sonarqube-scan-action` → 8.5.1, `modernc.org/sqlite` → 1.63.0,
  distroless/static-debian13 digest refresh (dependabot).
- Added `nosemgrep` annotations on two audited false positives:
  literal-only `RegExp` serialization across the `page.callFunction`
  boundary in the e2e screencast scripts, and the `io.WriteString`
  sitemap write in `server.go` (sibling-rule variant of the existing
  suppression).

### Fixed

- Skipped documents (stubs, `no_llm_context` privacy docs) no longer requeue
  on every scan+analysis: the skip path stamped them while carrying their
  stale recorded evidence, so a once-drifted v2/pre-v3 record requeued the
  document forever. The skip stamp now rebuilds the deterministic evidence
  record — no model call — and the empty-evidence fallback writes v3.
- CI: Go/Node job images and the Dockerfile build stage now pull the same
  digest-pinned official images through the AWS public mirror, and the
  Semgrep job installs the pinned release through `pipx`, avoiding anonymous
  Docker Hub auth/rate-limit failures.

### Security

- Build toolchain bumped to Go 1.27.5 (`go.mod`, CI container images,
  Dockerfile) and `golang.org/x/net` bumped to 0.64.0 for the December
  `net/http`, HTTP/2, and `encoding/json` advisories (GO-2026-7052,
  GO-2026-7051, GO-2026-7049, GO-2026-7038).
- E2E screencast scripts no longer interpolate values into `page.eval`
  expression strings: `browser.mjs` gains `callFunction(fn, ...args)`
  backed by CDP `Runtime.callFunctionOn`, and `clickText`/`scrollToEl`/
  `clickAll` now pass selectors, regex parts, and numbers as structured
  arguments — removes the `js/bad-code-sanitization` code-injection
  surface flagged by CodeQL.

## [0.6.0] - 2026-11-14

### Changed

- Static dashboard assets now carry a version-scoped `ETag`, so post-TTL
  browser cache checks return cheap 304 revalidations instead of full
  refetches; `/favicon.ico` and `/site.webmanifest` are also served at the
  site root for conventional browser/crawler lookups.
- Inbound-link evidence now counts only frontmatter graph edges
  (`related`, `contradicted_by`) on both the indexed and the fallback
  query path. Body links are still indexed for link repair, but adding a
  catalog/README table row no longer requeues its link targets for
  analysis — index edits no longer fan out into per-target re-analysis.
- Analysis evidence v3 records inbound frontmatter graph edges with their
  exact kind. Changing `related` to/from `contradicted_by`, removing a graph
  edge, or adding an unproven edge triggers full analysis; a `related` addition
  with valid applied provenance is restamped. Contradiction edges are labeled
  in the prompt. Body links remain indexed for link repair but do not invalidate
  inbound analysis evidence. Ambiguous path-only v2 removals are analyzed
  conservatively rather than being inferred as body-only from current links;
  unchanged legacy context is restamped without model calls.
- High body-link-degree pages (15+ indexed Markdown body links) are treated as
  navigation catalogs for merge-body selection, but remain in relation
  candidate annotations. Catalog bodies are not injected as merge context;
  their body-derived candidate-score evidence is tracked separately and
  catalog-only drift can restamp without re-analysis. Graph-edge degree alone
  does not classify a substantive authority page as a catalog.
- Applied `related` edge provenance is exact-kind and source-version scoped.
  Schema v19 adds `applied_edges.source_sha256` additively, preserving existing
  analysis state; scanning a removed edge retires its marker, so later manual
  re-additions cannot reuse stale provenance. Expand writes record the source;
  merge writes record the target. Applied `contradicted_by` additions still
  require analysis.
- Run summaries and the read-only dry-run API now expose dependent-cause
  counts through `dependent_reasons`; the dashboard displays those causes.
- Entity-source projection is bounded to the 16 highest-ranked
  prompt-visible consumers per changed source. Ranking uses mention count,
  embedding similarity, then lexical overlap; lower-ranked speculative
  consumers are not forced through full analysis.
- SQLite FTS5 adds a scan-maintained BM25 candidate signal after strong
  embedding and shingle matches. The v19→v20 migration creates the derived
  virtual table additively; scanning backfills it without changing analysis
  lineage or recalculating documents. Builds without FTS5 fall back to the
  existing hybrid ranking.

### Fixed

- One document that fails to read or parse (e.g. malformed frontmatter)
  no longer poisons the corpus-wide reverse-index readiness check: it
  still records a `reference_versions` marker with zero edges instead of
  forcing every inbound lookup onto the frontmatter-only fallback. This
  removes the oscillation where recorded inbound evidence flipped between
  frontmatter-only and frontmatter+body sets depending on index health.

### Changed

- Dependency updates: `modernc.org/sqlite` 1.62.0, `spf13/pflag` 1.1.0,
  `golang.org/x/sync` 0.25.0, `golang.org/x/text` 0.44.0,
  `@biomejs/biome` 2.6.4 (with matching `$schema` pointer), and the Node
  development pin to 26.13.0.

## [0.5.1] - 2026-11-10

### Added

- `make ready` runs the complete local pre-push gate in one command:
  `check`, `frontend-check`, `e2e`, `deps-check` (advisory update list),
  `semgrep`, and `vuln-check`.
- `docs/assets/demo/` animations: `review-flow` and `report-flow` are
  recorded from the real `/knowledge` and `/report` UIs by
  `scripts/e2e/screencast-review.mjs` and `screencast-report-flow.mjs`
  (fixture corpus, headless Chrome, `mpdecimate`-deduped loop); `cli-flow`
  is a stepped mock rendered by `docs/assets/demo.html`.
  `scripts/docs-demo.sh` regenerates all of them (poster PNG, mp4 for the
  real-UI takes, plus APNG/WebP/AVIF/SVG) — both loop WebPs are embedded in
  the README.

### Changed

- The release procedure now requires `make e2e` before tagging.
- Project status moved from **ALPHA** to **BETA**; the README notice and
  the release docs reflect that release tags `v0.1.0`–`v0.5.0` exist and
  GHCR image publishing stays gated on completed beta testing.

## [0.5.0] - 2026-11-07

### Added

- `GET /api/documents/page` returns a bounded path-ordered document-table
  projection with a total count; the full `/api/documents` API is unchanged.
- `/robots.txt` and `/sitemap.xml` are served at the root: robots allows the
  pages while disallowing `/api/`, and the sitemap lists the three workspaces
  under the validated request host.
- Pinned Biome now lints embedded HTML and accessibility alongside JavaScript
  and CSS. Browser e2e records initial CLS/LCP before navigation, checks one
  initial data request per page and detects page-level mobile overflow.

### Fixed

- Alpine page components no longer call `init()` twice. Knowledge renders 20
  document rows at a time; report renders eight repository rows at a time and
  creates detail markup only when expanded.
- Initial shell labels reserve their layout before Alpine hydration; hidden
  report history/help content no longer flashes while async data arrives.
  Flag images reserve intrinsic space, card controls wrap at narrow widths,
  and the mobile report table stays inside its scroll container.
- Pages no longer request the oversized SVG favicon. Manifest icon paths now
  point to the assets actually served under `/static/`.
- The sidebar logo uses a 128px AVIF (~8 KB) derived from the supplied
  `docs/assets/logo_org.avif`; the existing PNG remains a browser fallback.

### Security

- Unsafe cross-origin browser requests and non-loopback Host headers on the
  loopback listener are rejected before mutating endpoints or private data
  handlers run; local CLI requests without browser origin headers still work.

### Changed

- Text responses negotiate gzip with `Vary: Accept-Encoding`; API/HTML are
  `no-store`, and unversioned static assets revalidate after one hour.
- Active report runs poll only job status; the full snapshot and trend history
  are refreshed once when a run completes, rather than every 1.5 seconds.

### Internal

- `biome.json` `$schema` pointer bumped to 2.6.3 to match the pinned CLI.
- The `mod-tidy` check gate was removed after CI: `go mod tidy` output
  legitimately diverges between platforms (go.sum content hashes for
  OS-gated `modernc`/`x-sys` deps) and the gate produced three false
  failures with zero real findings. `deps-check` stays as the
  pre-release dependency review.
- Marked the last unannotated dynamic-SQL site (`Documents` column
  list) `NOSONAR` — the fragment is a compile-time constant, matching
  the other three annotated queries.

## [0.4.0] - 2026-11-03

### Added

- `restamp-evidence`: rebuilds recorded v2 prompt evidence for rows analyzed
  before evidence recording existed — deterministic reconstruction of
  candidates, inbound links, siblings, entity paths and validation context,
  no model calls. Legacy rows stop taking the conservative heuristic sweep
  immediately instead of after a re-analysis pass. The dependents sweep now
  does this inline: an unrecorded analyzed document gets its evidence
  reconstructed and stamped at evaluation time — the conservative heuristic
  fallback is only a last resort when reconstruction fails, so migration
  pays down per-document with no separate command and no LLM calls.

### Fixed

- Accepted frontmatter changes no longer re-queue the document. `apply`
  never restamped, so every accepted title/tags/link edit re-pended the
  doc as `changedFm` and seeded its mention/link dependents — the
  pipeline's own output treated as foreign change. Applied
  frontmatter-level writes now re-fingerprint in place: `seen_fm` always
  follows the applied write, and `analyzed`/`seen_body` catch up only when
  the semantic body is unchanged — so an fm-only `expand` restamps while a
  genuine body edit (`expand`, `merge`, `move`, `delete`) still leaves the
  doc pending for real new content.
- An applied `merge` now records the absorbed path as a rename: inbound
  links retarget to the merged document deterministically (the recorded-
  rename link repair), recorded evidence rewrites src→target via
  `RetargetEvidence`, and the source row tombstones — related notes point
  at the merged note without an LLM pass to redraw edges.

- Dashboard/report progress bars no longer crash on a zero-total job detail
  (`N/0`): `jobPercent` now guards the denominator the way `jobPhase`
  already did — Alpine threw `non-finite value` binding `Infinity` to the
  `<progress>` element; `scripts/test-progress-helpers.mjs` now pins the
  edge cases for both components.

### Changed

### Internal

- CodeFactor maintainability pass: shared `serveAndBrowse` for the
  screencast drivers, builtin shadowing removed (`max`/`print`/`cap`/
  `close`/`min`/`copy`), else-after-return flattened.
- testify `require` adopted for test assertions; `mustOpen` is the
  exemplar setup helper for collapsing `if err != nil` scaffolding.
- `.codefactor.yml` scopes ratings to production code (vendored assets
  and the example corpus excluded); `make deps-check` lists outdated
  modules; `mod-tidy` gates `make check` so go.mod/go.sum cannot drift.
- `pre-commit` handles filenames containing spaces (null-delimited
  xargs) — the `5 layer.docx` "Invalid scanning root" failure.
- Dependency bumps: testify 1.12.1, modernc.org/sqlite 1.61.1,
  yaml.v2 2.4.0, urfave/cli and go-md2man patches.

- Dependents now report _why_ they queue: each evidence-dependent emits a
  `dependent` progress event naming the firing arm and the triggering
  document — `consumed evidence changed: x.md`, `inbound links changed
(+a.md -b.md)`, `entity evidence changed: y.md`, `content overlap: z.md`,
  and so on. Job progress is now self-explanatory per document instead of
  only in aggregate counts.
- Displayed candidates no longer count as dependencies. The `fm` evidence
  set (ranked candidate annotations) invalidates only on structural loss —
  a deleted or removed candidate — not on a candidate's frontmatter drift.
  A title-only edit to a popular note no longer re-analyzes every document
  that had it in its candidate list. Relied-upon evidence (`full`: consumed
  bodies, entity mentions, similarity-scored candidates) still invalidates
  on content drift; link topology, sibling removal, new inbound references
  and the semantic arms are unchanged.
- Adding a file to a directory no longer re-analyzes every v2-stamped
  neighbor. Recorded sibling evidence now invalidates only when a rendered
  sibling disappears (deletion, rename); additions are merely candidates the
  prompt might newly cite, so they are projected through the semantic arms —
  entity mentions, signature overlap, embedding neighbors — which refresh
  only the bounded set of genuinely related notes instead of the whole
  directory. A new unrelated file queues only itself.

## [0.3.0] - 2026-11-02

### Changed

- Evidence-dependent refresh is now exact: each analysis records the
  evidence its prompt actually consumed (schema v17) — ranked candidate
  annotations, body-derived scores and excerpts, merge bodies, plus separate
  exact sets for inbound paths and unmentioned siblings. Validation/link
  context is fingerprinted as rendered, so a frontmatter title edit to an
  inbound source does not fire when the path list itself is unchanged, while
  adding/removing a real relationship refreshes only its affected targets.
  Local and external lanes keep separate evidence records. Legacy rows retain
  a conservative heuristic fallback until stamped. Catalog/index edits no
  longer fan out solely because of link topology — a `Catalog:` backlink
  does not count as entity-body evidence; refresh is limited to changed
  inbound sets, recorded prompt evidence and bounded semantic projection.
  Embedding/signature projection remains bounded for candidates the prompt
  might newly cite, and never-analyzed seeds retain heuristic propagation.
- Filename-word entity aliases are gated by corpus document frequency:
  a stem word present in more than ~2% of documents carries no naming
  signal and no longer seeds dependents or prompt entity evidence. Adding
  a note like `db-migration-runbook.md` no longer re-analyzes every note
  that merely says "migration"; rare names still propagate normally.
- Job summaries now decompose the analyze count into pending work and
  evidence-dependents (`Analyzed N; queue X direct + Y evidence dependents`), so
  a large queue is self-explanatory. Scanning also drops the dead reference
  rows of documents that went missing, and a detected rename retargets the
  moved document's own outbound reference rows instead of leaving them on
  the old path.
- External analysis keeps its own `seen_external_*` evidence stamps so
  external-lane drift is measured against the last external run, not the
  last local one. Deletion and reference-topology changes share a monotonic
  evidence generation acknowledged independently by each lane; refresh is
  idempotent, retryable after a failed run, and not tied to wall-clock
  ordering. Missing-source references are cleaned up, and rename operations
  retarget the moved document's own reference rows.
- Regression coverage for the evidence model's upgrade paths: pre-versioned
  (flattened) evidence records still recover newly added inbound linkers
  and deletion consumers conservatively, and a re-analyzed legacy row is
  restamped with the exact v2 record — verified end to end including a
  stable no-op follow-up run. Unrecorded rows fall back to the entity and
  signature heuristic arms, while unrelated unrecorded documents stay out
  of the queue. The reference index is exercised on its ready path
  (path- and document_id-matched inbound lookups), its ambiguous-identity
  fail-closed branch, and its incomplete-index frontmatter fallback.
- Structural cleanup of the shared change-detection machinery: one canonical
  `frontmatter.GraphLinkKeys`/`GraphLinkTargets` replaces seven hand-rolled
  related/contradicted_by readers across scanner, database, proposal and
  analyzer; one `isLanePending` predicate is shared by the queue, the sweep
  and the estimate; `PendingExternal` reuses the parameterized `pending`
  builder; inbound-link visibility filtering is a single helper with a
  memoized live check; and the dependents sweep threads its seed sets
  through one `sweepSeeds` bundle instead of 9-12 parameter lists. The
  evidence machinery moved to `internal/analyzer/evidence.go`, and the
  schema migration, evidence-generation and reference-table code to
  `migrate.go`, `evidence_state.go` and `references.go` under
  `internal/database`. No behavior change.

### Fixed

- `forgejoAuth`'s `git credential fill` subprocess could block on an
  interactive credential prompt (terminal or GUI askpass) when no credential
  is stored — hanging both test runs and headless report jobs. The subprocess
  now runs with `GIT_TERMINAL_PROMPT=0` and `GCM_INTERACTIVE=never`, so a
  missing credential is an empty result, never a question.

## [0.2.0] - 2026-10-31

### Added

- Screencast tooling under `scripts/e2e/`: `screencast-knowlege.mjs` and
  `screencast-report.mjs` record chaptered mp4 tours of the two pages in
  headless Chrome (lossless PNG `Page.startScreencast` frames, durable
  `data/screencast-frames/` source), and `screencast-convert.mjs` derives
  APNG/WebP/AVIF/SVG animated assets into `docs/assets/screencasts/`
  (see `docs/TESTING.md` "Screencast recording").
- Fuzz targets on the remaining fail-closed boundaries:
  `FuzzAssertMutationAllowed` (`.kb-policy.json` rejections always wrap
  `ErrDenied`), `FuzzValidateRewrite`/`FuzzValidateMove` (proposal guards
  are deterministic; a byte-identical non-blank original is always valid),
  and taxonomy `FuzzParse` (a nil error always yields a usable vocabulary).

### Changed

- Task input fingerprints now hash a per-document taxonomy scope
  (`Vocabulary.ScopeDigest`: prompt tags, current-tag verdict, and
  validation-rule membership for tags the document may preserve or propose)
  instead of the whole `taxonomy.yaml` hash. Analysis and apply now enforce
  the same path-specific tag scope. A malformed taxonomy file fails closed
  with the old whole-file digest. Existing lineages are re-stamped only when
  the stored input, lane stamp, and old-recipe recomputation all match; if
  the taxonomy itself changed before the recipe migration, unprovable rows
  remain queued rather than being marked current unsafely.
- Generation fingerprints now use the resolved per-document stub status
  rather than the raw `stub_max_body_lines` setting, and expansion template
  hashes apply only to actual stubs. Freshness verification has a separate
  opt-in prompt stamp; changing `freshness-verify.md` rechecks saved flags
  without rerunning the base freshness model; freshness suggestions preserve
  tags and only update the body. Missing core prompts now fail scanning before
  partial fingerprints are persisted; unavailable optional task prompts stay
  isolated to their task. Schema v15 adds the verifier-prompt lineage stamp.
- `TestRunHeartbeatTicksUntilStopped` now runs inside a
  `testing/synctest` bubble — the ticker-driven heartbeat is exercised on
  the fake clock instead of a 2s real-time poll, making it deterministic
  under `-race`.
- Pure-function tests in `internal/similarity`, `internal/links` and
  `internal/taxonomy` run with `t.Parallel()`; `BenchmarkSketch` uses the
  Go 1.24+ `for b.Loop()` form.
- Dependencies: `modernc.org/sqlite` v1.60.1 → v1.61.0,
  `golang.org/x/net` v0.60.0 → v0.62.0 (closes GO-2026-6866 and
  GO-2026-6860, both unreachable but now patched),
  `github.com/nicksnyder/go-i18n/v2` v2.6.1 → v2.7.0, and vendored
  Chart.js v4.5.1 → v4.6.1.

## [0.1.0] - 2026-10-28

### Added

- In-context help: `?` buttons on run options and "Revalidate queue" open
  fragments of `internal/server/static/usage.md` (also reachable as
  `docs/USAGE.md`) — one fragment at a time, rendered without `x-html`.
- "Background work" cards on both pages show running jobs from either
  lane (`/api/ops` + `/api/report/jobs`) with an accumulated-total bar
  (global `k/T` counter) plus a current-phase bar, stage markers and
  per-check labels (`remote 3/12: repo — sonar`).
- `make quality` local gate (check + frontend-check + semgrep +
  vuln-check + coverage-ci + sonar) and `make sonar` for SonarCloud
  uploads via the local CLI when `SONAR_TOKEN` is exported.
- `make install-hooks` + committed `hooks/` git hooks: staged-scope
  `pre-commit` (gofmt, vet, prettier, semgrep) and CI-parity `pre-push`.
- `.codefactor.yml` exclusions mirroring `.semgrepignore` scope — vendored
  assets, fixture corpora, `data/`, `node_modules` and `coverage/` stay
  out of style analysis.

### Changed

- `go` directive pinned to 1.27.2 (aligned with the CI/Docker golang
  images) and `golang.org/x/net` to v0.60.0 — covers the fresh stdlib
  advisories GO-2026-6809 (crypto/x509) and GO-2026-6617/6613/6612
  (net/http) that govulncheck gates on.
- `.node-version` / npm `engines` floor raised to 26.12.1 for
  CVE-2026-111497; vendored `@alpinejs/csp` 3.17.5 and `chart.js` 4.5.1.

### Fixed

- Review decisions no longer re-fetch the documents payload and chart —
  cards splice out optimistically with a queue-scoped reconcile.
- Op-started flash notices now clear on the busy→idle transition with
  a final refresh; report started-notices clear the same way.
- `clientlog.js` fire-and-forget `fetch` gains `.catch` — no more
  unhandled rejection when `/api/client-log` is unreachable.
- SonarCloud project binding corrected to
  `gundestrup_Knowledge-BA46-Flow` + org/host URL; static-dir exclusion
  glob anchored (`**/internal/server/static/**`) so AutoScan and the CI
  scan agree.

- Restrictive `write_scope` policy (`metadata-links` by default; explicit
  `content`/`all` opt-ins) enforced during generation, acceptance and apply,
  including legacy acceptances. Permission-blocked rows retain their decision.
- Dry-run `reconcile` / `/api/reconcile` with current-preview confirmation,
  atomic machine retirement reasons and durable `review_events`; valid,
  conflicting, blocked and validation-unavailable proposals remain preserved.
- Freshness pass-1 emits one implicit version-tracking flag for notes about
  a released technology even without a version pin; `--web-verify` then
  searches "`<tech>` latest release" and judges release IMPACT on the note's
  substance, not just literal claim truth.
- Task fingerprints include the static prompt files, task policy inputs and
  applicable `STUB.md` template; the freshness verifier also records whether
  web verification ran and which verifier model was used. The one-time schema
  upgrade seeds current non-freshness lineage where the old full source hash
  proves it current, and schedules freshness once under its revised prompt.
- Note-grouped review with change-type/origin facets and visible alternatives;
  `withdraw` returns an acceptance to pending without losing its audit.
- Stable `document_id` UUIDs, assigned in place by scans when a document lacks
  one (hash-neutral like `kbm`, so pending proposals keep their lineage).
  `identify` previews identity state and `identify --prepare` migrates
  pre-assignment databases through reviewed proposals. Unique IDs support
  observed rename-plus-edit tracking and versioned reverse references;
  repairs recheck live UUIDs and duplicates fail closed. Proposals never
  author or alter `document_id` — the live ID is preserved automatically.
- Opt-in offline production snapshot replay through `KBM_REPLAY_CONFIG`:
  read-only SQLite online backup (including WAL), private repository copies,
  preserved mutation policies, separate pending/historical validation results,
  and sandbox-only application of one valid expansion per document.
- `--allow-remote` / `allow_remote: true` remote-consent flag: permits
  cloud/remote execution for whatever models a run resolves — configured task
  defaults or explicit overrides — on every lane WITHOUT switching to the
  external lane model or its `external_*` stamps. The knowledge dashboard
  shows a contextual "Allow cloud/remote" checkbox beside the operation
  buttons whenever a resolved lane needs consent.
- "Inspect proposed content" on expand/merge suggestions now opens a line
  diff against the current file — added, removed, and unchanged lines are
  highlighted so the reviewer's eye lands on what changed, with a
  Diff/Full text toggle for the raw proposal. `GET /api/suggestions/{id}`
  returns `current_content` (os.Root-confined, capped) to feed the view.
- Dark mode for the web UI using Bulma 1.x built-in theming: a header toggle
  on all three pages cycles auto → light → dark and persists the choice in
  `localStorage`. "Auto" drops `data-theme` so Bulma's `prefers-color-scheme`
  rules follow the OS; explicit values force the palette. The custom
  `--kbm-*` tokens gain a dark palette, vendored lucide icons are inverted on
  the dark scheme, and Chart.js tick/legend/grid colors re-read the CSS vars
  on every draw so charts re-theme live.
- Semgrep findings now record the collection failure (`semgrep_findings.error`)
  on `cloud-ci` repos when the platform API is unreachable — e.g. a CLI login
  token without Web API scope — and surface it in the Problems column and chip
  tooltip instead of silently showing the generic tool link.
- The report's "Full report" column is gone; each row now has an Expand button
  next to Refresh that reveals the detail links and full report text in a row
  below (one repo expanded at a time, `aria-expanded` on the button).
- Dependabot joins the Checks column as a scanner chip: detected from
  `.github/dependabot.yml`/`.yaml` locally, or merged in when the GitHub remote
  reports an alert count (settings-enabled without a config file). With open
  alerts the chip links to the repo's `/pulls` page, otherwise `/security`.
- Report check chips link to the project-specific page when one exists:
  Semgrep findings URL, Sonar dashboard (existing), and CI runs at
  `{web_url}/actions` for GitHub Actions / Forgejo Actions. Tools without a
  per-project page (lefthook, overcommit) keep the tool homepage.
- Repository report: the "Open repository" link is now a Bulma
  `button is-small is-light` carrying a `data-tooltip` (vendored
  `@creativebulma/bulma-tooltip` — CSS-only, CSP-safe) that shows the
  repo path on hover; provider icons (GitHub/Forgejo) moved inline into
  the repo-name row; cards inside Bulma columns now share row height
  (`height: 100%`).
- Icons now theme-true: `.kbm-icon` is a mask-image silhouette colored by
  `currentColor` instead of a filtered `<img>`, so `color:` (and the
  Bulma/kbm vars) applies like a font glyph — card-header icons take the
  steel accent, tile badges use `--bulma-primary-invert`, status icons
  carry real `--bulma-success`/`--bulma-danger`, buttons inherit their
  label color, and dark mode needs no filter overrides. Every file under
  `icons/` has an `.icon-*` class (mask URL registry); dynamic icon
  pickers (`actionIcon`, `scannerIcon`, `sortIcon`, theme toggle) now
  return/swap classes. Header artwork also moved to line-style Lucide
  marks (`gem`, `package`, `file-clock`, `folder-git-2`, `git-branch`)
  so decorative chrome matches the lucide scheme; brand marks remain
  only where they name the product (scanner/provider cells and tiles).
- Unified accent palette inspired by Bulmaswatch Spacelab: a single
  steel-blue accent (`#446e9b`) replaces the former moss/orange pair for
  links, hovers, focus outlines, eyebrows, stat-tile badges, and card
  borders. `--kbm-steel` channels feed both the custom accents and Bulma's
  `--bulma-primary`/`--bulma-link` overrides, so `is-primary` buttons and
  default anchors take the same color — the primary CTAs now use Bulma's
  `is-primary` instead of a custom accent class. Semantic status colors
  (success/danger/warning tags, ok/danger icon tints) are unchanged, and
  the paper/ink/line background tokens are untouched.
- Admin One-inspired application shell for the web UI: all three pages now
  share a dark left sidebar with workspace navigation, a slim top navbar
  (burger menu on narrow screens), a breadcrumb title bar, and a flat hero
  bar carrying the page title and primary actions. Content panels use a
  consistent `card` + `card-header` frame, and stat readouts are flat tiles
  with an icon badge. No new dependencies — plain CSS over Bulma 1.x.
- `KBM_DEV_STATIC=<dir>` dev mode for `serve`: the three UI pages and all
  `/static/` assets are then read from that directory on every request, so
  frontend edits show on a browser refresh without rebuilding the binary.
  Unset or non-directory values fall back to the embedded assets.
- Styled dialog modal for the knowledge page: the suggestion-rejection note,
  apply confirmation, and server-stop confirmation now use a shared Bulma
  `modal` driven by `common.js` instead of native `window.prompt`/
  `window.confirm` — the native dialogs blocked headless browser automation
  and did not match the UI. The dialog is fully keyboard-accessible:
  `role="dialog"`/`aria-modal`, focus moves into the dialog on open, Tab is
  trapped inside it, and focus returns to the triggering element on close.
  All three pages share the markup so future workflows reuse it.
- `freshness --web-verify` (also `tasks --web-verify` and
  `"web_verify": true` in `/api/ops` for `freshness`/`all`): each flagged
  claim is queried against Ollama's hosted web search API and a second model
  pass (`prompts/freshness-verify.md`) re-judges it `stale`, `current` or
  `unverifiable` with evidence and source recorded in `kbm.freshness`.
  The verification pass is its own task lane: `ollama_task_models.verify`
  sets the model that re-judges evidence independently of the model that
  flagged (external lane → `ollama_model` fallback), and its choice is
  recorded as `verify_model`. Evidence-backed corrections arrive as normal
  reviewable suggestions; a
  search or verdict failure degrades to the unverified first-pass result.
  Requires `OLLAMA_API_KEY` — claim text, never the whole document, leaves
  the machine and `no_llm_context` documents are skipped as usual.
- A `.env` file next to the JSON config is now read for env-style values the
  real environment does not carry (real env always wins) — the compose-style
  file that already shared `OLLAMA_BASE_URL`/`KBM_*` between KBM-flow and the
  MCP server, and the place `OLLAMA_API_KEY` belongs, since the key is
  deliberately not a `config.json` field.
- i18n plumbing (`internal/i18n`, go-i18n + `golang.org/x/text` negotiation):
  all web-UI chrome strings on `/`, `/knowledge` and `/report` now resolve
  through a `t()` helper fed by `GET /api/i18n` (`Accept-Language`
  negotiation, `Vary` set), and CLI `Short`/flag-usage text goes through the
  same catalog via `i18n.T` after env-locale resolution
  (`KBM_LANG` → `LC_ALL` → `LC_MESSAGES` → `LANG`). Catalogs live in
  `internal/i18n/locales/active.<tag>.yaml` (`en` + a complete `da`
  translation); a new file localizes both surfaces without code changes.
  On the web pages the language is chosen by a flag dropdown in the header
  (flag-icons `gb`/`dk`, persisted in `localStorage`) or negotiated from the
  browser's `Accept-Language` when left on automatic; the picker overrides
  via `GET /api/i18n?lang=<tag>` so a Danish browser can still run the UI in
  English. Scope boundary: server data values (statuses, job details,
  reasons), diagnostic detail blocks (`repoDetails`, fleet health dumps),
  runtime log/error output and `errors.New` text stay English.
  `scripts/check-i18n.mjs` (wired into `npm run check:js`) fails on ids with
  no catalog entry, dead catalog keys, secondary-catalog keys unknown to
  English, and plural/string shape mismatches.

- Reviewer feedback loop: rejecting a suggestion may carry a short reason —
  `reject ID --note "why"`, `POST /api/suggestions/{id}/decide` `{"note": ...}`,
  or the dashboard's reject prompt. The note is stored on the row
  (`decision_note`, schema v9) and quoted back to the model on later analysis,
  expand and freshness runs for that document only, and a re-proposal matching
  a rejected suggestion (same action+target, normalized reason, or proposed
  content) is suppressed instead of queued again.
- Pre-flight work estimate: `POST /api/ops` accepts `dry_run`, reporting the
  documents each stage would queue, the unchanged dependents the evidence
  sweep would add, and warnings when a selection differs from the recorded
  model lineage. The dashboard gains an "Estimate work" preview, and the
  model selectors mark which model produced the latest pass (`stamps` and
  `external_default` in `/api/models`), warning on generation- or
  embedding-model switches — including an unset override that resolves to a
  different configured default.
- Drift tests that keep the three option surfaces honest in both directions:
  every `/api/ops` op maps to a CLI command and vice versa, every CLI flag
  and `/api/ops` request field appears in the docs, every `config.json` key
  (including `report.*`/`validate.*`) is documented, and flags/fields the
  docs mention must exist in the tree. `report --remote` and
  `prune --trash-days` are now documented too.
- Independent generation and embedding selection: `analyze`, `run` and
  `tasks` accept `--model` plus `--embed-model`, `/api/ops` accepts
  `embed_model`, and the dashboard has separate role-specific selectors.
  Explicit installed models may be used without saving configuration.
- Opt-in **Refresh from Ollama** model discovery through `/api/tags` and
  `/api/show`: bounded, metadata-only queries populate generation/embedding
  choices by advertised capabilities and show local/cloud/unverified status.
  Discovery never downloads models or sends note content.
- Embedding model changes refresh incompatible vectors automatically,
  including analysis runs with no pending generation. Atomic vector/hash/model
  persistence and model-filtered ranking prevent mixed embedding spaces after
  interrupted refreshes; managed `kbm` writes remain hash-neutral.
- Split frontmatter/body hashing: alongside the canonical `sha256`, scan now
  stores `fm_sha256` (frontmatter minus `kbm`) and `body_sha256` per document,
  plus `seen_fm_sha256`/`seen_body_sha256` stamped at the last analysis —
  schema v7, additive migration. A frontmatter-only edit is now
  distinguishable from a body edit at hash speed, the dashboard labels
  documents "metadata changed" vs "content changed", and the freshness task
  keys its lineage on the body hash so metadata churn never re-dates content.
- Optional per-task LLM passes with their own lineage, CLI commands,
  `/api/ops` ops and dashboard pickers: `enrich` (standalone fast-model
  metadata pass), `embed` (explicit embedding backfill), `expand` and
  `freshness`, plus `tasks`/`all` to run every configured LLM task in one
  job — cheapest first, skipping tasks without a configured model. Each task
  stamps `<task>_sha256`/`<task>_model` per document, so runs stay
  incremental and `--reanalyze` model drift works per task.
- `expand` task: grows stub documents into reviewable `expand` suggestions
  using the nearest ancestor `STUB.md` as the category skeleton — a stub
  with no applicable template is refused, not improvised into generic prose.
  `STUB.md` files are excluded from scanning and validation. Proposals pass
  the same additive-edit/frontmatter/link guards as analysis.
- `freshness` task: heuristic currentness review — the model flags dated
  claims it cannot verify (version pins, "latest release", ageing dates)
  using the note, its modification date and `kbm.link_check` as context. The
  verdict, timestamp and flags are recorded in the note's `kbm.freshness`
  block — the same tool-owned, hash-immune carve-out as `kbm.link_check` —
  and concrete corrections arrive as ordinary `freshness` suggestions.
- Per-task model routing via `ollama_task_models` (JSON config): each task
  (`enrich`, `analyze`, `expand`, `freshness`, `embed`) takes a default plus
  alternatives; resolution order is per-run `--model`/`"model"` override →
  `--external` on lane-capable tasks → task default → lane fallback.
  `expand`/`freshness` prefer `ollama_model_external` when configured. A new
  `GET /api/models` endpoint reports the routing to the dashboard, which
  gained a task picker, a per-run model picker, and per-document
  link-check/freshness/change-kind badges.
- Browser e2e suite (`make e2e` / `npm run e2e`): `scripts/e2e/run.mjs` drives
  the real UI in system Chrome via the DevTools Protocol over Node's built-in
  WebSocket — no automation dependency. It builds the binary, seeds a
  throwaway fixture (`scripts/e2e/seed` writes deterministic suggestions into
  a scanned `state.db`; two `git init` repos feed the report), and presses
  every button on all three pages: filters, proposal inspection,
  decide/apply (asserting the file actually changes), all operation buttons
  with their POST payloads, dead-Ollama graceful failure, report
  refresh/sort/filter/details/per-repo/local-only/force runs, graceful
  shutdown, and a zero page-error budget per navigation. Skips cleanly
  without a browser; `KBM_E2E_CHROME` selects the binary.
- Report table filters: a **working tree** select (all/dirty/clean) and a
  **checks** select (all/has/none, matching the Checks column's count) join
  the existing signal select, which now also filters by Dependabot alerts,
  GitHub code-scanning alerts, and CodeFactor grades below B− — the same
  threshold `codeFactorNeedsAttention` uses for findings.
- `gems.hold` and `npm.hold` policy maps: name a package plus a reason to
  move it out of the outdated list into `gem_held`/`package_held`, rendered
  as `Held name — reason` in the report. Holds complement the automatic
  `constrained` severity (which only fires when a lockfile dependency edge
  records the blocker) by documenting deliberate pins such as
  `liquid: "stay on 4.x — jekyll does not support liquid 5 yet"`.
- Brand icons in the report's Checks column: scanner chips (`semgrep`,
  `sonar`, `forgejo`, `gh-actions`, `lefthook`), always-visible
  CodeFactor/Codecov lines for GitHub repos, the forge link, and the
  working-tree tag now show Simple Icons/Semgrep marks from the embedded
  `/static/icons/` set. Scanner chips link to the tool's site (sonar to the
  detected project dashboard) with a hover tooltip; the Semgrep license tier
  folds into the chip (`semgrep CE`) instead of a duplicate line. Findings
  get a red/green Lucide status icon plus a count, and action buttons and
  sort indicators use Lucide icons.
- Codecov coverage collection: remote report runs fetch `totals.coverage`
  for each GitHub repository's default branch (new `default_branch` field)
  via the public Codecov v2 API — `CODECOV_TOKEN` covers private repos.
  The percentage shows in each repository's detail view, a "Codecov below
  target" signal filter compares it against `checks.min_coverage`
  (80% when unset), and that optional policy key turns below-floor coverage
  into a `codecov coverage …` finding. Lookup failures keep the last-known
  value flagged stale; "not reported" is never treated as zero coverage.
- Progress-over-time charts: Chart.js v4.4.9 is vendored into the embedded
  assets and both dashboards chart real history. `/report` keeps a durable
  `repo_report_history` table (schema v8) — every report run appends its
  summary, capped at the 365 most recent runs — and the "Durable history"
  section renders problems/dirty/open-PRs/findings trends via
  `GET /api/report/history`. `/knowledge` renders a cumulative pipeline chart
  (notes, analyzed, suggestions, handled, applied, review backlog) from
  `GET /api/progress`, which aggregates the immutable timestamps on
  documents and suggestions per day. Buttons and suggestion-action tags on
  `/knowledge` now use the local Lucide icon set.
- Structured logging: `log_file` appends every log line to a file in
  addition to stderr (relative paths resolve against the config dir), and
  `log_level: "debug"` adds per-request HTTP lines (method, path, status,
  duration — `/static/` excluded) plus job start/finish detail. Both are
  overridable via `KBM_LOG_FILE`/`KBM_LOG_LEVEL`. The web UI relays
  uncaught exceptions and unhandled rejections to `POST /api/client-log`
  (new `static/clientlog.js`), so browser-side failures land in the same
  log with their stack instead of staying invisible to the Go process.
- A `Knowledge` button in the `/report` header, mirroring the report link
  on `/knowledge`.
- `example-configs/config.example-data.json` now lists every config option,
  and drift tests enforce it: `TestExampleConfigCoversAllFields` walks the
  `Config` JSON tags against the example, and
  `TestShippedYAMLExamplesCoverAllSchemaKeys` walks the `repos.yml`/
  `policy.yml` schema tags against the example files — new fields and
  schema keys can no longer ship undocumented.
- The e2e suite now budgets the server log as well as the browser console:
  after all UI checks it fails on any `panic:`/`WARNING:`/relayed
  `client error` line (the deliberate error-relay probe excluded).
- Test-hygiene gates: `TestConfigFieldsHaveBehavioralTests` requires every
  config field to be referenced by a test (it caught untested
  `ollama_think`/`ollama_keep_alive` — now covered by wire-level and
  validation tests), and `make test-logs` audits `go test -json` output for
  errors inside otherwise-passing tests (panics, WARNINGs, relayed client
  errors) — the CI coverage job audits the `test-report.json` stream it
  already produces. The audit caught a real job/teardown race in
  `TestOpsAcceptsTaskAndAll` (background `FinishJob` hitting a closed DB);
  the test now waits on `waitForJob` before teardown.
- Report version policy, generalized: `versions.*` gains `python`, `go`,
  `bundler`, and `rubygems` alongside `ruby`/`node`, all evaluated with range
  semantics (`"3.4.x"` family prefixes, `">=3.4"` floors, `||`/`-` ranges —
  exact pins unchanged). Values may also be channels resolved upstream on
  remote runs: `stable`, `lts` (Node), and `eol-floor` via endoflife.date,
  `stable` via RubyGems for bundler/rubygems. The resolved version is stamped
  into `policy_versions` (`node lts → 24.22.0`), cached 24h, carried stale on
  local-only runs, and unresolved channels explain themselves instead of
  flagging every repo. New pin detection: `.python-version`, `.go-version`,
  `go.mod` (`go`/`toolchain` directives), `Gemfile.lock` `BUNDLED WITH`,
  `.tool-versions` (all products incl. `nodejs`), and `rubygems:` CI-workflow
  keys — mismatches surface as `toolchain_issues` per repo and in the
  report's policy header. `versions.php` adds PHP (`composer.json`
  `require.php` checked as a constraint like `engines.node`, plus
  `config.platform.php`), and `versions.custom` is a generic adapter: any
  product name gets identical expression/channel semantics (endoflife slug =
  the key) against `.tool-versions` and `.<name>-version` pins — TypeScript
  stays out of scope since it runs on the repo's Node version and its
  package version is already npm dependency data.
- DeepWiki integration: the official `deepwiki.com/badge.svg` README badge
  (which also opts the repo into periodic wiki refresh), a `.devin/wiki.json`
  steering file shaping the generated wiki's page tree and repo notes, and
  `.devin/mcp_config.json` giving agents the DeepWiki MCP server for
  `ask_question`/`read_wiki` over the repo wiki. Indexing starts once the
  repo is pushed and public — or on first visit to its deepwiki.com page.
- Link checking, two layers. **Internal** (mandatory, every `scan`): markdown
  body links `](...)` — fenced/inline code excluded — resolve against the
  scanned document set (`.md`/`.markdown` targets) or the repository
  filesystem (asset targets); unresolved targets are stored in the new
  `link_issues` column, shown in the dashboard and surfaced to the analysis
  prompt as "Link check:" lines. **External** (opt-in): `KBM-flow
check-links`, `{"op":"link-check"}` in `/api/ops`, or the dashboard's
  _Check external links_ button probes every `http(s)://` URL in document
  bodies (HEAD with GET fallback, 20s timeout, 8 workers, per-URL dedup) and
  writes the verdict into each note's `kbm.link_check` frontmatter block —
  `at`, `dead` (only 404/410), `unverified` (auth walls, 5xx, timeouts).
- Canonical content hashing: `sha256` now covers the document with the
  tool-owned `kbm` frontmatter block excised byte-for-byte, so check
  bookkeeping never marks a document changed, never requeues analysis and
  never invalidates accepted suggestions (`apply` verifies the same
  canonical hash). Documents without `kbm` hash identically to before — no
  migration churn. `frontmatter.SetManaged`/`Canonical` own the block;
  `Validate` requires it to be a mapping, prompts forbid models from
  touching it, and `EditableField` keeps it out of every model patch.
  Writing `kbm` is the single documented file mutation outside `apply`.
- Three-lane model configuration: `ollama_model` (normal local analysis),
  `ollama_model_fast` (optional local enrichment) and the new optional
  `ollama_model_external` for explicitly requested enhanced runs (e.g. a
  `-cloud`-tagged model proxied through a signed-in local Ollama). An
  external run is opt-in via `--external` on `analyze`/`run`,
  `external: true` in `/api/ops`, or a dashboard checkbox; it fails fast
  when no external model is configured and never triggers accidentally.
  External results stamp new per-document `external_sha256`/`external_model`
  columns (schema v5, additive migration) instead of `analyzed_*`, so the
  local lineage is untouched and a following normal run does not treat the
  corpus as new or model-drifted. Each lane is incremental against its own
  markers — `--reanalyze`/`--reanalyze-all` apply per lane — while
  enrichment stays the shared local stage and suggestions continue to land
  in the one review queue (external passes supersede pending `analysis`
  suggestions; accepted/rejected history is kept). An external model
  receives document content, so the lane is documented as a privacy
  boundary; `no_llm_context` and stub documents stay excluded in every
  lane.
- `stub` semantics for placeholder notes. A document tagged `stub` — or one
  with at most `stub_max_body_lines` non-empty body lines (new config field,
  default 5, negative disables) — is scanned, embedded, ranked as a candidate
  and accepted as a `related`/`contradicted_by` target — its whole job is to
  exist for other notes to link to — but every generation stage (local
  enrichment, fast enrichment, full analysis) skips it. The skip is stamped
  like a policy skip so the document does not stay pending, and the
  deterministic unresolved-link repair still runs so a stub's links stay
  honest. The tag is human-owned; models are instructed never to add or
  remove it, and `taxonomy.yaml` gates whether a model may propose it at all.
  Run summaries report stub skips separately from MCP-policy skips.
- `KBM-flow validate`: a read-only structural gate for the repository. It
  enforces the shelf's documented conventions — frontmatter `tags` on every
  in-scope note, tags constrained by `taxonomy.yaml`, exactly one kind tag,
  `requires-language` on entity notes (index `README.md` files are exempt),
  index back-links and index completeness (nearest-ancestor shadowing),
  language↔catalog edges (`languages/x.md` ↔ `libraries/x/` /
  `frameworks/x/`), and the rule that non-Markdown snippets inside a note
  tree are referenced by name from a note. Meta/scratch paths opt out via
  `validate.exempt` patterns; exits non-zero listing every violation.
- Local-first metadata enrichment: clear missing title/tags can be derived
  from H1/path evidence even without a fast model; valid frontmatter is
  preserved. A root `taxonomy.yaml` supplies approved path-derived tags and
  constrains new tag proposals during analysis and apply. When a distinct fast
  model is configured, ambiguous notes still use it. The deterministic proposal
  is folded into a compatible full-analysis metadata/body proposal to avoid
  duplicate review actions; a move, merge or delete takes precedence.
  Enrichment-only retries still produce a deterministic suggestion. Candidate
  ranking uses exact document names and explicit Markdown/catalog links as
  evidence hints, without treating a mention as an automatic link.
- Local Ollama fixture runs strictly parse loopback URL authorities, reject
  credentials, paths and invalid ports, and the Ollama HTTP client blocks
  cross-origin redirects so prompts cannot be forwarded by a redirect.
- Curated `example-knowledge/basic`, `intermediate`, and `e2e` shelves with
  2/7/12 hand-picked Markdown documents and per-shelf golden manifests. Fast
  scanner/analyzer integration tests use deterministic fake models; an
  explicit `make example-ollama TIER=...` target opts into loopback-only live
  runs with isolated databases, logs, and source-hash audits. Test shelves
  deny writes; the live runner never accepts or applies suggestions, and the
  e2e test accepts one isolated temporary-copy suggestion only to verify the
  deny policy.
- Optional real-content LLM evaluation uses a SHA-pinned allowlist and rubric
  under `example-knowledge/llm-eval`; the runner copies only those notes and
  the pinned taxonomy sidecar from a local Engineering Memory shelf into an
  ignored per-run corpus, fails closed on hash drift, private-policy notes or
  credential-like strings, and keeps the source repository outside KBM-flow's
  writable/read root.
- Scanner exclusion controls. `exclude` accepts repository-root-anchored
  literal paths and glob patterns (`*`, `?`, `[...]` within a path segment,
  `**` as a whole segment for any depth — e.g. `docs/tmp`, `drafts/**`,
  `**/*.draft.md`); a matching directory prunes its whole subtree.
  `exclude_extensions` removes file types from the `extensions` allowlist
  (case-insensitive, leading dot required). Both are validated at load time,
  excluded entries are hidden from analysis sibling-file context, and
  `exclude_directories` keeps its unchanged name-at-any-depth matching.
- Per-attempt `stage_results` audit records (schema v4): parsed model metadata
  and patches, missing/empty/unchanged/derived/suggested/rejected patch outcomes,
  locally derived fields, rejection reasons, latency and durable model errors.
  Successful records commit with the pass; later analysis cannot overwrite
  enrichment evidence. Existing databases retain their documents, embeddings
  and review decisions; historical replies are not fabricated.
- Two-stage LLM pipeline for `analyze`/`run`. An optional cheaper model
  (`ollama_model_fast`) now handles a fast enrichment pass — title, summary,
  tags and a `frontmatter_patch` merged locally into an `expand` suggestion —
  before the configured `ollama_model` runs the full analysis. Enrichment is
  tracked per document (`enriched_sha256`/`enriched_model`) so enabling or
  changing the fast model does not force a full re-analysis; without it the
  pipeline behaves exactly as before.
- Deterministic frontmatter fixes with no LLM involvement: unresolved or
  invalid `related`/`contradicted_by` targets are removed and offered as
  ordinary pending `expand` suggestions (`origin: deterministic`), including
  for `no_llm_context` documents where they never reach a model.
- Optional semantic candidate ranking via `ollama_embed_model` (e.g.
  `embeddinggemma:300m`). When configured, LLM-visible documents get a stored
  embedding vector (schema v3, backfilled lazily at analysis time —
  `no_llm_context` docs are never embedded) and analysis candidates rank by
  cosine relatedness instead of text overlap alone. Measured on the real
  corpus: `languages/jekyll.md` ↔ `frameworks/jekyll/README.md` went from
  0% (shingles) to ~70% (embeddings) — same-topic docs with different
  vocabulary now surface as link candidates. The shingle sketch still drives
  the ≥50% duplicate flag, which embeddings are blunter at.
- `ollama_keep_alive` request option: `"0"` unloads each model immediately
  after a call — relevant when large models alternate on memory-constrained
  hosts (Ollama otherwise keeps every used model resident for ~5 minutes).
- Content-similarity retrieval for the analysis prompt: `scan` now computes a
  bottom-k minwise signature over word 3-shingles per document (stored as a
  `sig` blob, DB-agnostic — no FTS dependency), candidates are ranked by
  estimated overlap and injected annotated with title, tags and similarity,
  and pairs above ~50% are flagged as probable duplicates. Merge/link
  decisions now rest on measured text overlap rather than filenames.
- Suggestions record which stage produced them (`origin`: `analysis`,
  `enrich`, `deterministic`); the review UI shows non-analysis origins as a
  tag, and re-running a stage supersedes only the pending suggestions it
  regenerates.
- Shared proposal validation before review and again at apply, including
  older accepted suggestions: body edits must retain existing text in order
  and preserve code verbatim; merge edits must retain both documents;
  provenance/lifecycle/privacy/custom metadata is read-only; invalid
  frontmatter and unresolved graph targets are rejected rather than annotated.
  Moves must preserve the document extension and cannot overwrite or contain
  proposed content. Unsafe edits are counted with per-document diagnostics.
- Full analysis can now return a locally rendered `frontmatter_patch` for
  title/tags/related/contradicted_by without regenerating the document body.
  Enrichment is restricted to title/tags. Prompt contracts explicitly separate
  the current note from the copy/install paths described inside it.
- `docs/MODELS.md` and an optional `config.m2-24gb.json` example document
  the stopped Phi corpus test, Gemma/Phi role split, a smaller Qwen2.5
  comparison candidate and a review-first qualification checklist.
- Go fuzz tests over the untrusted parsers (`FuzzParse`,
  `FuzzCanonicalParts`, `FuzzSetManaged`, `FuzzExternalURLs`,
  `FuzzInternalTargets`) asserting real invariants — canonical
  split-integrity, `kbm` hash-immunity, no invented link targets — plus a
  malformed-frontmatter fail-closed test matrix and benchmarks for the hot
  paths (similarity sketching, cosine distance, canonical hashing,
  incremental rescan). Discovered crashers live in `testdata/fuzz/` as a
  permanent regression corpus.

- Per-document analysis progress: the `analyze`/`run` CLI commands print a
  `[i/N] path` line plus the per-document outcome, and HTTP analyze/run jobs
  update their `detail` while running so the dashboard shows the document in
  flight instead of a silent "In progress…".
- Live dashboard updates: `/knowledge` keeps polling `/api/ops` while idle
  (10s cadence) so CLI-started runs appear without a manual refresh, and
  refreshes documents/suggestions during a running op.
- Cross-process operation guard: `scan`/`analyze`/`run` now record durable
  jobs with a heartbeat; starting any op while a live job runs — from CLI or
  HTTP — is refused (`job #N (op) is already running`, HTTP 409). Jobs whose
  heartbeat freezes for 90s (e.g. a killed process) are swept to `failed`
  instead of blocking future runs. `/api/apply` is also refused while a
  background job is live.
- Graceful shutdown from the UI: `POST /api/shutdown` (loopback only) and a
  Stop server button on the knowledge dashboard. Refuses with `409` while an
  operation runs in this process unless `?force=1` is sent.
- Job-history retention: the `jobs` table (which also holds report run
  history) is bounded automatically — every new job prunes finished rows
  beyond the newest 200 — and `KBM-flow prune --keep N` applies a manual bound
  and sweeps stale `running` rows to `failed`. Running jobs are never pruned.
- Analysis provenance: each document records `analyzed_model` — the model that
  produced its last analysis — shown in the dashboard and in job summaries.
  `analyze --reanalyze` / `run --reanalyze` (or `reanalyze: true` in the
  `/api/ops` body / dashboard checkbox) redoes documents analyzed under a
  different model; re-analysis supersedes the document's still-pending
  suggestions while keeping accepted/rejected decisions. The landing page
  reports how many documents were analyzed with another model.

- A landing page at `/` with Bulma summary cards for the knowledge workflow and
  repository fleet; the full knowledge dashboard now lives at `/knowledge`,
  and the repository report remains at `/report`.
- A Go repository report with local checks, GitHub/Forgejo/CodeFactor/Sonar/
  Semgrep collectors, Ruby gem-fleet analysis, and Node/npm lockfile,
  runtime-version, drift, and outdated-package checks. It is configured
  through `report.registry_path` and optional `report.policy_path`; it remains
  read-only toward registered repos and does not run `kb-sync`.
- Report CLI controls for local-only refresh, one-repository refresh, forced
  remote/cache refresh, and full JSON output.
- Sortable repository columns and report-signal filters for open pull requests,
  Semgrep findings, Sonar gate failures, any selected signal, or repositories
  matching all three signals.
- Safe browser links from report rows to HTTP(S) repository remotes.
- Optional timestamped reference totals and seed cache from the original Ruby
  report's `data.json` (`report.comparison_path`) for migration validation.
- A dashboard summary API for changed documents, days since the last
  successful `run` cycle, repository count, scanner totals, and available
  comparison metrics.
- Frontmatter curation: `scan` parses and validates a document's YAML
  frontmatter against the knowledge-base-mcp-server field whitelist, stores
  the parsed fields and local issues per document, feeds them to the analyzer,
  and applies LLM-proposed corrections through the normal `expand`/`merge`
  review flow with a strict re-check at apply time.
- `mcp_server` config option selects the target-server prompt file
  (`prompts/<mcp_server>.md`); it defaults to `knowledge-base-mcp-server` and
  rejects unknown values until more servers are supported.
- The analyzer prompt now runs ordered review passes (freshness, similarity,
  linking/backlinks, location, completeness/frontmatter, deletion) with
  deterministic context: inbound `related` links, unreferenced sibling files,
  file modification date, and ranked merge candidates (same directory and
  already-linked documents first).
- Versioned CLI builds from the root `VERSION` file, with version/tag/changelog
  consistency checks before release tags.
- Monthly Dependabot updates for Go modules, npm frontend assets, Docker base
  images, and GitHub Actions.

### Changed

- Review-queue decisions now update the UI optimistically: accepting,
  rejecting or withdrawing a suggestion removes the card immediately and
  adjusts the pending/accepted counts locally, while a queue-only refresh
  reconciles server state in the background — the ~2 MB documents payload
  and the progress chart are no longer refetched per click. Reconciliation
  confirms use the same queue-scoped refresh.
- Bounded generation clients now self-adapt their output cap: a reply
  truncated at `enrichment_max_tokens` is retried once with a 4× cap (learned
  ceiling 8192), and a cap that proves sufficient is reused for subsequent
  calls — verbose/cloud models no longer require a manual config bump for
  occasional oversized replies.
- Frontend asset structure: the shared stylesheet is now `base.css` (design
  tokens, icons, shell, cards, tiles) with page rules split into
  `landing.css`, `knowledge.css`, and `report.css` — zero selectors appear in
  two files; `.report-icon` folded into the shared `.kbm-icon` normalizer
  with `.kbm-icon-colored` marking status icons that keep their tint in dark
  mode. Shared JavaScript moved into `common.js` loaded before each page
  script: i18n helpers, `requestJSON`, `formatTime`, the dialog modal, the
  theme-aware Chart.js options block, `jobTagClass`, and the common UI state
  fields — removing the copy-pasted boilerplate from `dashboard.js`,
  `landing.js`, and `report.js`. Chart instances are tracked through
  Chart.js's own `Chart.getChart` registry instead of a hand-rolled map.
  The burger control uses Bulma's built-in `navbar-burger` instead of
  custom markup/CSS.
- Frontend tooling file lists are now globs (`static/*.js`, `scripts/**/*.mjs`)
  instead of per-script enumerations — the filesystem is the single source of
  truth, so new frontend files are linted/formatted/checked automatically.
  `node --check` coverage moved into `scripts/check-static-js.mjs` (globs the
  directory), and the component-test VM boilerplate is shared via
  `scripts/eval-component.mjs`.
- The `/knowledge` progress chart no longer plots the cumulative
  `suggestions`/`handled` counters — monotone totals that never return to
  zero duplicated each other's climb and obscured the trend. They now render
  as compact totals (e.g. "7.6K suggestions · 7.6K handled") beneath the
  "Suggestions to review" stat; the chart keeps notes, analyses, applied
  suggestions and the review-backlog line (`suggestions − handled`).
- Pending and accepted suggestions for `missing` documents — files the
  scanner no longer sees, like a deleted or moved-away directory — no longer
  appear in the review list or the apply queue; they resurface if the file
  returns. A source file that vanished before apply now ends `superseded`
  rather than `failed`, and a missing document that reappears unchanged has
  its `analyzed` status restored instead of staying `missing`.
- The review-backlog line on `/knowledge` no longer stays inflated by
  superseded suggestions: leaving the pending queue (supersede, apply
  failure) now stamps `decided_at`, and existing superseded/failed rows are
  backfilled to their creation day so historical backlog approximates what
  was actually open.
- Scan recognizes renames by canonical hash: a moved file keeps its analysis
  lineage, embeddings and pending suggestions instead of being treated as a
  deletion plus a brand-new document (only for an unambiguous single match —
  moved-and-edited files, duplicated content and vanished same-hash pairs
  stay separate documents).
- `ModelStamps` (the dashboard's "last used" lineage) ignores missing
  documents so a deleted directory can no longer dominate the dominant-model
  answer.
- Detected renames are recorded (`renames` table, schema v10) and the next
  pipeline run deterministically proposes retargeting `related`/
  `contradicted_by` entries and body links that still point at the old path —
  following move chains to the live file, spending no model calls — rather
  than dropping the links as unresolved. Pending and accepted `merge`
  suggestions follow the renamed target in the same transaction; `move`
  destinations intentionally stay, since the vacated slot is still valid.

- The report's combined "Node and gem health" section is now two sections —
  **Gem health** and **Node and npm health** — rendered by `gemFleetDetails()`
  and `nodeFleetDetails()` respectively. The gem section leads with the
  RubyGems latest-version coverage count. Constraint-held packages
  (`severity: constrained` — transitive pins no depender allows upgrading)
  collapse into a `<details>` group summarised by count, so the visible
  `Behind` list shows only actionable updates; the npm stale-cache warning
  now lists at most 12 package names instead of dumping the entire cache.
- The `github.com/ollama/ollama` SDK dependency was replaced with a thin
  `net/http` client in `internal/ollama` (generate/show/embed over the
  documented wire format — same request fields, same error semantics,
  stream-tolerant decoding). The dependency tree shrank by ~95 modules and
  no longer carries Ollama server code, so `govulncheck` reports zero
  reachable advisories and the CI vulnerability scan is now a hard gate
  instead of advisory-only.
- New CI `semgrep` job: `p/golang` + `p/security-audit` registry rulesets
  in the pinned `semgrep/semgrep` image, `--error` so any finding fails CI
  (currently zero findings across Go, JS, Dockerfile and config; local
  parity via `make semgrep`).
- `make coverage`/`make coverage-ci` now run with `-coverpkg=./...` so the
  coverprofile attributes lines exercised by other packages' tests to the
  files that own them — Codecov and SonarQube previously under-reported
  cross-package coverage (~80% shown vs 85.5% real).

- `frontmatter.SetManaged` (the `kbm` writer) is now byte-preserving: only
  the `kbm` mapping is re-emitted, every other frontmatter byte and the body
  pass through verbatim. Previously it re-rendered the whole frontmatter, so
  a managed write on a human-formatted file changed `fm_sha256` and looked
  like a metadata edit; managed writes are now invisible to all three
  content hashes.
- Malformed analysis JSON now gets one annotated retry: the re-prompt names
  the parser error (e.g. an unescaped backslash) instead of blindly repeating
  a temperature-0 request that would produce the same slip. A second failure
  is still recorded per document; retry latency counts toward the stage
  duration. Enrichment keeps its existing next-run retry instead.
- Optional enrichment generation failures no longer prevent full analysis.
  They remain separately counted retryable warnings; source/privacy checks
  still fail closed and cancellation still aborts. Successful full analysis
  is not repeated merely to retry failed enrichment on a later run, and its
  document metadata is not overwritten by that late enrichment-only retry.
  Unloading an absent optional model is idempotent rather than blocking analysis.
- Enrichment has its own configurable 120-second deadline and 512-token output
  limit, always sends `think:false`, and reserves only a bounded reply context.
  Extracted title/tags produce locally validated missing-field proposals even
  without frontmatter; existing fields and explicit patch decisions are
  preserved. Both source and candidate annotations refresh between stages.
- A scan change refreshes unchanged semantic reviews when it changes an
  explicit link/name dependency or a high-confidence duplicate/embedding
  candidate. Unrelated documents are not automatically re-analyzed.
- `--reanalyze-all` (or `reanalyze_all: true` in `/api/ops`) explicitly refreshes
  all non-missing notes after prompt/taxonomy policy changes; normal runs do
  not repeat the full local-model pass.
- Incremental scans invalidate embeddings when the source hash changes, so
  semantic retrieval cannot reuse a vector for an older version of a note.
  Unchanged documents retain their cached vectors.
- Model stages now run in batches (embeddings, enrichment, analysis) rather
  than switching generation models for every document. Completed embedding/
  enrichment models unload at stage boundaries; analysis candidate metadata
  is refreshed after enrichment. Candidate context is bounded to 16 notes,
  with at most two complete high-overlap merge bodies in a 12 KB budget.
- Structured generation uses temperature `0`; length/context-truncated
  responses fail instead of being recorded as successful analysis. Schemas
  allowlist metadata patch fields, with matching local validation.
- CLI SIGINT/SIGTERM now cancels requests and records interrupted jobs cleanly.
  Live file privacy is rechecked before embedding/generation, so a policy
  added after scanning does not expose the document through those requests.
- Remote collectors (GitHub, Forgejo, Semgrep, Sonar, CodeFactor, RubyGems,
  npm, Node.js releases) now issue requests through `resty.dev/v3` (pinned
  to the v3.0.0 release candidate; the v2 line was the stable alternative)
  instead of a hand-rolled `net/http` wrapper. The shared helper decodes
  JSON directly into typed results, so unmarshal failures surface as
  errors instead of silently behaving like empty responses.
- Ollama communication now goes through the official `ollama/ollama/api`
  client instead of a hand-rolled HTTP wrapper, keeping the same
  `internal/ollama.Client` surface (model, timeout, `num_ctx`,
  structured-output `format`). Streaming and `keep_alive` are now
  available through the upstream client for future use. Requests send
  `think: false` by default (new `ollama_think` opt-in): measured on
  qwen3:14b, thinking mode took ~375s per analysis document where
  `think: false` took ~59s — the difference between timing out and
  completing under the default 300s request timeout.
- `ollama_num_ctx` now auto-sizes per request when unset/0: roughly
  `prompt_tokens × 2 + ~1000` tokens (expand/merge replies can be as large as
  the input document), floored at 4096 and capped at the model's
  `context_length` from `/api/show` (16384 fallback if the query fails). Small
  documents get small windows and faster KV-cache allocation; large ones fit
  without manual tuning. A positive value still pins the window as before.
- Version comparison in the repository report now uses the aquasecurity
  `go-gem-version` and `go-npm-version` libraries (the same engines Trivy
  uses) instead of hand-rolled parsers, covering RubyGems prerelease/`~>`
  semantics and npm `^`/`~`/`||` range rules correctly. Unparseable
  requirements stay non-blocking, and npm hyphen ranges (`X - Y`) remain
  supported via expansion. Behavior is pinned by a parity regression test.
- The bounded remote-fetch worker pools now use `golang.org/x/sync/errgroup`
  with `SetLimit` instead of hand-rolled `WaitGroup`/channel plumbing, and
  the report package migrated to stdlib `slices`/`maps`/`cmp`
  (`slices.Sort`, `slices.SortFunc`, `slices.Sorted(maps.Keys)`,
  `maps.Clone`, `cmp.Or`) in place of the `sort` package and small custom
  helpers.
- Path validation consolidated: the three private `cleanRelative` copies in
  scanner, review, and mcppolicy now share `internal/paths.CleanRelative`.
  The unified check is the strictest of the three — paths containing a `..`
  segment are rejected outright even when they would clean back inside the
  repository.
- Shared collection helpers for the report package: a generic `appendUnique`
  (replacing three type-specific copies), `addFleetLabel`/`sortFleetVersions`
  for the name→version→labels map shape, `sortVersionStrings` for the
  parse-aware version ordering, and `markStaleFields` for the GitHub/Forgejo
  stale-field marking.
- npm supply-chain hardening: `.npmrc` sets `min-release-age=7`, so freshly
  published package versions (< 7 days old) are not installed — matching the
  documented "prefer releases at least a week old" dependency policy.
- Semgrep suppressions for four `w.Write` XSS audit findings in
  `internal/server`: the three embedded static UI pages and the
  `application/json` report snapshot carry no user input, so the findings are
  documented false positives (`nosemgrep: no-direct-write-to-responsewriter`).
- Baseline HTTP security headers on every route: `Content-Security-Policy`
  (`default-src 'self'; script-src 'self'` — the vendored `@alpinejs/csp`
  build evaluates directives without `new Function`, so `'unsafe-eval'` is
  not granted), `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`,
  and `Referrer-Policy: no-referrer`.
- Frontend Alpine components are registered via `Alpine.data` in
  `alpine:init` listeners (required by the CSP build), and the three
  template-literal `x-text` expressions the CSP evaluator cannot parse moved
  into component methods.
- The container CI job now scans the built image with Trivy
  (`aquasecurity/trivy-action` v0.36.0, SHA-pinned), failing on HIGH/CRITICAL
  findings — OS-package coverage `govulncheck` cannot provide.
- `BenchmarkSketch` pins the per-document similarity-sketch cost that runs on
  every scanned file.
- `docker-compose.yml` is now the complete stack: KBM-flow plus
  knowledge-base-mcp-server (built from the pinned `v0.2.1` git tag, local
  checkout supported). Both services share the `./data/knowledge` corpus
  volume, keep their own state dirs (`./data/faiss`, `./data/kbm`), run as
  `user: 1000:1000`, and read shared values from one `.env`
  (`.env.example` provided). New `reindex_trigger_path` config: after each
  successful apply batch KBM-flow truncates a repository-relative trigger
  file; pointing the server's `REINDEX_TRIGGER_PATH` at the same file makes
  reindex automatic — compose wires exactly that, replacing the manual
  `kb reindex` step. `config.Load` now accepts environment overrides
  (`OLLAMA_BASE_URL` — deliberately the server's own variable —
  `KBM_REPOSITORY_PATH`, `KBM_DATABASE_PATH`, `KBM_HTTP_ADDR`,
  `KBM_OLLAMA_MODEL`, `KBM_OLLAMA_MODEL_FAST`), applied before required-field
  validation so a shared `.env` can drive both programs.
- `database.Open` takes a `context.Context` and threads it through the
  pragma/migration path (`ExecContext`, `QueryContext`, `BeginTx`) — the last
  ctx-blind blocking calls in the codebase. `.golangci.yml` now enables
  `noctx` (keeping every DB/HTTP/exec call context-aware) and `exhaustive`
  (guarding the action/status enum switches); `contextcheck`, `funlen`,
  `cyclop` and `gofumpt` were evaluated and rejected with the rationale
  recorded as comments in the config.
- `golangci-lint` wired into the quality gate: `.golangci.yml` enables
  errcheck/staticcheck/ineffassign/unused/revive/gocritic/gocyclo(>25)/dupl/
  gosec/bodyclose plus gofmt/goimports, `make lint` runs it (self-skipping
  without the binary, `LINT_REQUIRED=1` fails closed), `make check` includes
  it, and a dedicated CI `lint` job runs the pinned action. First-run
  cleanups: unified the identical GitHub/Forgejo pull structs into `pull` +
  `pullFields`, shared `jobByID` between the two job endpoints, split
  `deriveProblems` into per-domain helpers, tightened DB dir permissions to
  0750, and marked the two background-job goroutines `#nosec G118`
  (durable jobs intentionally outlive their request).
- `make vuln-check` runs pinned `govulncheck` (reachable advisories, strict
  locally; advisory in CI because open `github.com/ollama/ollama` advisories
  have no fixed release). `golang.org/x/crypto` bumped to v0.57.0 to clear
  the one fixable finding (ssh.ParsePrivateKey, reachable only transitively).
- `containsString` and the identical `githubPull`/`forgejoPull` structs
  replaced by `slices.Contains` and a shared `pull`/`pullFields` pair.

- CLI `run` cycles are persisted in SQLite so the landing page reports the
  last successful cycle consistently for CLI and web runs.
- MCP-targeted scanning skips dot-prefixed entries, the server's built-in
  temporary directories, and its ingest workflow sidecars.
- Analysis honors `kb_policy.no_llm_context` locally: policy-excluded
  documents are not read into prompts or sent to Ollama.
- Accepted filesystem changes honor shelf `.kb-policy.json` mutation policy;
  malformed policies fail closed and the policy file cannot be changed by
  KBM-flow.
- MCP compatibility guidance now recommends configuring one shelf as
  `repository_path`, rather than scanning the parent shelves directory.
- The browser dashboard uses pinned, locally embedded Bulma and Alpine.js
  assets with CI checks for asset consistency, JavaScript, CSS, and formatting.
- Docker builder and runtime images use pinned Debian Trixie-based images.

### Fixed

- Deterministic link repair no longer treats an unchanged live document as a
  rename or rewrites valid relative links into incorrect repository paths.
  Genuine repairs retain document-relative Markdown destinations and are
  validated against rename evidence before review and again before apply.
- Apply preserves the latest tool-owned `kbm` metadata instead of rejecting
  otherwise valid proposals after link-check/freshness updates.
- CLI/HTTP acceptance checks current sources, invalid expansion content and
  already-accepted alternatives. Successful applies immediately supersede
  other old source snapshots with an inspectable reason.
- Apply outcomes persist batch IDs and attempt timestamps, expose per-document
  errors, and report reindex-trigger failures separately instead of counting
  the trigger touch as another applied suggestion.
- Generation operations now scan before selecting work and refuse to send a
  live file that changed after the scan with a stale database snapshot. This
  prevents analysis from reading one version while stamping another.
- Managed writes and identity insertion no longer assume top-level
  frontmatter keys sit at column 0. `SetManaged`/`Canonical` excise the
  `kbm`/`document_id` block at the mapping's actual indent — an indented
  file previously kept its old block while a duplicate was appended,
  corrupting the document; `document_id` insertion now matches the file's
  own indent instead of producing mixed-indent YAML.
- Task selection separates strict proposal/source hashes from semantic work
  fingerprints. `related`/`contradicted_by` and relative Markdown link targets
  no longer re-run LLM evaluation or fan out dependent analysis; visible text,
  meaningful metadata, model changes and prompt/policy changes still do.
- Proposal frontmatter now uses a stable authoring order (`document_id`,
  `title`, `summary`, graph/retrieval fields, remaining metadata, `kbm` last),
  preventing YAML map sorting from moving unchanged fields on every rewrite.
  Existing notes are not bulk-reformatted.

- Evidence-dependents sweep no longer collapses under a dense embedding
  model: the absolute cosine threshold (0.72) is replaced by a per-run
  calibrated gate — each changed note contributes at most its 16 nearest
  neighbors, and only pairs above the 95th percentile of the corpus's own
  sampled cosine distribution. Cosine scores are model-specific, so a fixed
  bar tuned on one model re-analyzed nearly the whole repository after a
  denser model was selected.
- Dashboard "Inspect proposed content" stayed on "Loading…" forever, from
  two distinct CSP-build issues in `knowledge.html`. First, expressions
  calling `JSON.stringify`/`Math.round` threw "Undefined variable" — the
  `@alpinejs/csp` evaluator resolves no host globals. Second and deeper:
  `x-text="proposalText(suggestion.id)"` never updated because the CSP
  evaluator calls template-invoked methods with `this` bound to a scope
  object rather than the reactive component proxy, so `this.proposals[id]`
  reads inside the method were never tracked and the binding went stale.
  Expressions now read reactive state directly
  (`proposalText(proposals[suggestion.id])`, with `proposalText` a pure
  formatter), global access moved into `linkCheckTooltip`,
  `freshnessTooltip`, and `confidenceLabel` component methods, and
  `TestTemplatesAvoidForbiddenGlobals` lints Alpine attribute expressions
  against a full host-global denylist. Verified end-to-end in a real
  browser via Chrome DevTools Protocol.
- Same class audited across every template: two more `x-for`-scoped methods
  read mutable `this.*` state — `:disabled="modelUnavailable(m)"` read
  `this.discovered` and `repoDetails(repo)` read `this.snapshot` — both
  could go stale the same way. Both now receive the reactive value as an
  explicit argument (`modelUnavailable(m, discovered)`,
  `repoDetails(repo, snapshot)`). Argument-pure helpers, component-scope
  calls (like `filteredSuggestions()`), and event handlers were verified
  unaffected — handlers get the reactive `this`, writes propagate.
- `frontmatter.SetManaged` could emit a `kbm` block the parser silently
  drops: when the frontmatter's top-level mapping is indented (valid but
  unusual YAML), the column-0 `kbm:` insertion landed outside the mapping.
  The write is now self-verifying — the result must re-parse with `kbm`
  reachable and the canonical hash unchanged — and frontmatter shapes that
  cannot host a block fail closed instead of losing the write.
- `frontmatter.CanonicalParts` kept an empty `---\n---\n` block as literal
  bytes while `Parse` consumed it as an empty mapping, so a managed write
  into an empty block changed the canonical hash. Empty blocks now collapse
  like `kbm`-only ones, keeping managed writes hash-neutral.
- `links.ExternalURLs` treated any scheme starting with `http` (e.g.
  `http0://`) as an external URL in link targets; only `http://`/`https://`
  qualify now — matching the bare-URL pass.
- `tasks`/`all --model` applied the override to the embed lane too, so a
  chat model was sent to `/api/embed` and the batch aborted. The override
  now covers generation lanes only; embed uses its configured lane or an
  independent `--embed-model` override (standalone `embed --model` remains a
  backward-compatible alias).
- Freshness structured output now constrains `target_path` to the empty
  string, matching the in-place-only correction contract. The local proposal
  validator remains authoritative for non-additive body edits and code changes.
- CLI task model selection now uses the same capability/privacy preflight as
  analyze/run and the HTTP API; cloud generation requires `--external`, while
  remote enrichment/embedding requires `--allow-cloud`.

### Security

- Accepted suggestions are re-hashed before application; stale suggestions are
  marked superseded rather than applied.
- Filesystem changes are constrained to the repository root, including
  symlink-aware containment.
