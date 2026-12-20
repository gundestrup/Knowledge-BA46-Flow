# Optional deferred KBM-flow ideas

No required implementation items remain. Completed work and superseded options
were removed from this file; durable behavior is documented in `CHANGELOG.md`,
`docs/FUNCTIONS.md`, `docs/TESTING.md`, `docs/MCP_SERVER.md`,
`docs/CONFIGURATION.md`, and the `engineering-memory` knowledge base.

## Optional / deferred (not required)

- **Reusing the MCP server's `find_related` for candidates** — would need an
  online server and a matching embedding model; keep `embed` local. Revisit
  only if embedding cost becomes the bottleneck.
- **Shared `.index/*.chunks.json` change detection** — scans are not a
  bottleneck; skip.
