# KBM-flow usage skill

Use this guide when operating or debugging KBM-flow against a Markdown knowledge
repository and its `.kbm/state.db`. `AGENTS.md` and the repository docs remain
authoritative; do not duplicate or weaken their safety rules. This file is
IDE/agent-agnostic.

## Safe operating loop

1. Prefer `analyze --dry-run` from the CLI or dashboard estimate before a large
   run. It is read-only and uses the latest scan snapshot; it does **not**
   rescan files changed since the last scan.
2. For real work run `scan` or `run` (which scans first). Never infer runtime
   savings or convergence from a dry-run alone.
3. Review suggestions explicitly (`review`, dashboard, or `accept`/`reject`)
   and apply only after review. `apply` revalidates source hashes and protected
   metadata.
4. `apply` touches `reindex_trigger_path` once after a successful batch. The
   Knowledge Base MCP Server watcher then refreshes its own index. Do not
   manually reindex unless diagnosing an index problem.

Useful commands:

```bash
./KBM-flow scan --config <config.json>
./KBM-flow analyze --dry-run --config <config.json>
./KBM-flow analyze --config <config.json> --model <configured-model>
./KBM-flow list --config <config.json>
./KBM-flow apply --config <config.json>
```

## Model and privacy boundaries

- Cloud/remote generation needs explicit consent (`--external` or
  `--allow-remote`); embedding/enrichment cloud use needs `--allow-cloud`.
  Never make external execution implicit.
- `no_llm_context` documents are never sent to a model and are not candidates.
  A document tagged `stub` (or under the stub body-line threshold) skips
  generation but remains a link target.
- `MCP_AUTH_TOKEN` for the dashboard MCP status panel is env/`.env` only;
  `mcp_url` config enables the opt-in `reindex_status` panel.
- Keep the HTTP server loopback-only unless there is an explicit security
  rationale; `/api/apply` is mutating.

## Evidence and queue convergence

- Analysis evidence v3 records consumed candidates, typed inbound graph edges,
  siblings and validation context. Semantic frontmatter edits (especially tags
  on highly consumed index notes) can fan out through recorded candidate
  evidence. That is expected evidence invalidation, not a phantom loop.
- `analyze --dry-run` on a current snapshot should show 0 direct + 0 dependents
  after a completed convergence run unless real edits remain. Failed model runs
  (quota/DNS) leave work pending; do not confuse failures with oscillation.
- Never blanket-restamp or hand-edit `analysis_evidence_json` to hide a queue.
  `document_id` and `kbm` are tool-owned; proposals must not edit them.
- Frontmatter-only applies restamp raw body/frontmatter hashes, restore
  `status='analyzed'`, refresh applied title/summary metadata, and rebuild
  deterministic evidence. Body edits must stay pending for full analysis.
- Annotation-only edits (title/summary/tags changed while body, protected
  frontmatter and graph edges are unchanged) rebuild deterministic evidence
  for consumers instead of full analysis; body, lifecycle/privacy,
  `contradicted_by`, removal, graph-kind and merge-body changes stay
  conservative.
- Markdown structure is parsed with goldmark's CommonMark AST across link
  extraction, semantic projection, retargeting and entity scanning.
- Malformed frontmatter cannot be safely restamped; repair the YAML minimally
  and rescan.

## Knowledge Base MCP Server interaction

- The server is a read/retrieval layer; KBM-flow owns maintenance,
  `document_references` and evidence. Do not use the server's `find_related`
  for link topology or invalidation.
- Aligned server v0.4.0 hashes body, lifted frontmatter and tags:
  `title`, `tags`, lifecycle/privacy fields, `contradicted_by` and body edits
  re-embed the edited file. `document_id`, `summary`, `related`/`links` and
  nested `kbm` are free while `FRONTMATTER_EXTRAS_WIRE_VISIBLE` is off.
- Restamps write only SQLite; they create no extra Markdown writes, no extra
  MCP re-embed work and no extra reindex trigger.

## Verification

- Run `gofmt -w` on changed Go files, then `make check` (fmt, vet, lint, race
  tests, build) and `make frontend-check` for UI/JS/CSS changes.
- For production-data safety, use the opt-in replay and point it at a snapshot
  config; it must leave source DB/WAL and files unchanged:

```bash
KBM_REPLAY_CONFIG=<shelf>/.kbm/config.json \
KBM_REPLAY_REPORT=/tmp/kbm-replay.json \
go test ./internal/review -run '^TestProductionReplay$' -count=1 -v
```

- After a production convergence run, verify with a fresh backup/dry-run and
  inspect errors before declaring success. Do not commit production fixtures or
  reports.
