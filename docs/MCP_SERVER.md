# Knowledge Base MCP Server alignment

KBM-flow maintains Markdown that the
[Knowledge Base MCP Server](https://github.com/jeanibarz/knowledge-base-mcp-server)
indexes. This page records which server release KBM-flow is aligned with, what
that alignment was checked against, and which KBM-flow edits cost the server a
re-embed.

## Aligned version

| Item                       | Value                                                                    |
| -------------------------- | ------------------------------------------------------------------------ |
| Server release             | **v0.4.0** (`301fa2e`, 2026-12-12)                                       |
| Docker source              | `jeanibarz/knowledge-base-mcp-server.git#v0.4.0` in `docker-compose.yml` |
| Recommended minimum        | v0.4.0                                                                   |
| Last alignment review      | 2026-12-17                                                               |
| KBM-flow version at review | 0.6.0 (`Unreleased` changes included)                                    |

The release tags are published by the upstream repository. The
`gundestrup/knowledge-base-mcp-server` fork carries no tags, so the compose file
points at upstream; a `#v0.2.1` ref against the fork does not resolve.

**What was verified (2026-12-17):**

- The `v0.4.0` Docker build context builds with the stock Dockerfile.
- `MCP_TRANSPORT`, `MCP_BIND_ADDR`, `MCP_PORT`, `MCP_AUTH_TOKEN`,
  `REINDEX_TRIGGER_PATH`, `KNOWLEDGE_BASES_ROOT_DIR`, `FAISS_INDEX_PATH`,
  `EMBEDDING_PROVIDER`, `OLLAMA_BASE_URL` and `OLLAMA_MODEL` appear in the
  v0.4.0 configuration reference with the meaning compose relies on.
- `src/ingest-filter.ts`, `src/sensitivity-policy.ts` and
  `src/frontmatter-lift.ts` at v0.4.0 match the KBM-flow scanner exclusions,
  `kb_policy` validation and frontmatter whitelist described below.

**What was not verified:** a live end-to-end run of the combined stack,
retrieval quality, or any release other than v0.4.0. Treat other versions as
untested.

When the server is upgraded, re-check this page, update the pinned ref in
`docker-compose.yml`, `README.md` and `docs/INSTALLATION.md` together (a drift
test fails if they disagree), and record the new date and commit here.

## Why v0.4.0 is the floor

KBM-flow's scan inserts a flat string `document_id` into every note and its
proposals carry a `summary`. Before the server's semantic content hash (RFC 023,
`#1398`, first released in v0.4.0) those string keys landed in
`frontmatter.extras`, which was part of every chunk's metadata hash. A metadata
stamp then forced a full-index rebuild, which turned a routine scan into a long
index-lock hold. From v0.4.0 the server hashes what ends up in the stored
chunks and treats metadata-only stamps as unchanged.

v0.4.0 also adds `reindex_status` (lock and refresh progress) and accepts
document writes while a reindex holds the lock.

## What costs the server a re-embed

On v0.4.0 with the default `FRONTMATTER_EXTRAS_WIRE_VISIBLE=false`:

| KBM-flow edit                                                                                       | Server effect                       |
| --------------------------------------------------------------------------------------------------- | ----------------------------------- |
| `document_id`, `summary`, custom string keys                                                        | Free: kept in `extras`, not hashed  |
| `related`, `links`, nested `kbm` (`link_check`, `freshness`)                                        | Free: non-string values are dropped |
| `title`, `tags`                                                                                     | Re-embeds that file                 |
| `status`, `review_status`, `tier`, `confidence`, `last_verified_at`, `contradicted_by`, `kb_policy` | Re-embeds that file                 |
| Body text (`expand`, `merge`, `freshness`)                                                          | Re-embeds that file                 |

The re-embed set is per file, not per corpus. One `apply` batch touches the
reindex trigger once, so the server runs one refresh for the whole batch.

Keep `FRONTMATTER_EXTRAS_WIRE_VISIBLE` off on a shelf KBM-flow manages. When it
is on, `extras` joins the hash and every `document_id`/`summary` write becomes a
re-embed again.

## Settings KBM-flow cannot see

KBM-flow's scanner mirrors the server's built-in ingest filter (dot-prefixed
entries, `logs/`, `tmp/`, `_tmp/`, `_seen.json(l)`, `_index.jsonl`, `._*`,
`.DS_Store`, `Thumbs.db`, `desktop.ini`, `:Zone.Identifier`). Two server
settings are operator-controlled and are not read by KBM-flow, so mirror them in
`exclude`/`extensions` yourself when you use them:

| Server setting            | KBM-flow equivalent                       |
| ------------------------- | ----------------------------------------- |
| `INGEST_EXCLUDE_PATHS`    | `exclude` (anchored glob patterns)        |
| `INGEST_EXTRA_EXTENSIONS` | `extensions` (default `.md`, `.markdown`) |

The server's base ingest set also includes `.txt`, `.rst`, `.html` and `.htm`;
KBM-flow analyzes Markdown only unless `extensions` says otherwise.

## Privacy policy parity

`kb_policy.no_llm_context`, `resource_read` (`allow`, `local_only`, `deny`) and
`sensitivity` are validated the same way on both sides, and an invalid value
fails closed. KBM-flow never sends such a document to a model and never edits
`kb_policy`. The server still returns `no_llm_context` chunks from
`retrieve_knowledge`; only its LLM-facing paths exclude them. That is why
KBM-flow does not reuse the server's `find_related` for candidate recall.

## Reindex after apply

`reindex_trigger_path` (Docker: `.reindex-trigger` inside the shelf) is
truncated after each successful apply batch. The server's trigger watcher then
refreshes the index. Scans, `check-links` and `freshness` managed writes do not
touch it; on v0.4.0 those stamps are free for the server anyway.

Each applied suggestion reports `server_impact` (`free` or `reembed`, computed
from the table above) in the apply output, `/api/apply` and the dashboard
notice. The trigger is deliberately not skipped when a batch is all `free`: the
server's next refresh is cheap on v0.4.0 and still advances its byte-hash
sidecars, and the classification depends on `FRONTMATTER_EXTRAS_WIRE_VISIBLE`
being off, which KBM-flow cannot observe.

KBM-flow can display the server's `reindex_status` tool in the dashboard when
`mcp_url` is set to the server's streamable-HTTP endpoint (for example
`http://127.0.0.1:8081/mcp`, or `http://mcp-server:8080/mcp` in compose).
`GET /api/mcp/reindex-status` performs the MCP initialize handshake, sends the
bearer `MCP_AUTH_TOKEN` from the environment or `.env`, calls `reindex_status`
and closes the session; the dashboard shows lock, mutation-refresh and
last-index-update state with a manual refresh button. With `mcp_url` unset the
panel stays hidden. The server's own `kb doctor` and `reindex_status` remain
the detailed inspection path for a long refresh.
