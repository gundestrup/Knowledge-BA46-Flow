import assert from "node:assert/strict";
import { evalComponent } from "./eval-component.mjs";

const dashboard = evalComponent("dashboard.js").window.knowledgeDashboard();
dashboard.t = (_key, fallback, vars) => {
  if (!vars) return fallback;
  return fallback.replace(/\{\{\.(\w+)\}\}/g, (_, name) =>
    String(vars[name] ?? ""),
  );
};

assert.equal(dashboard.reindexEnabled(), false);
assert.deepEqual([...dashboard.mcpStatusLines()], []);

dashboard.reindexStatus = {
  enabled: true,
  available: false,
  error: "HTTP 401",
};
assert.equal(dashboard.reindexEnabled(), true);
assert.deepEqual(
  [...dashboard.mcpStatusLines()],
  ["Index status unavailable: HTTP 401"],
);

dashboard.reindexStatus = {
  enabled: true,
  available: true,
  status: {
    model_id: "embed",
    write_lock: { held: true },
    mutation_refresh: { state: "refreshing" },
    last_index_update: {
      status: "success",
      files_changed: 2,
      warning_count: 1,
      failure_count: 0,
    },
    contextual_progress: { files_pending: 3, chunks_failed: 1 },
  },
};
assert.deepEqual(
  [...dashboard.mcpStatusLines()],
  [
    "Model: embed",
    "Index write lock: held",
    "Mutation refresh: refreshing",
    "Last update: success (2 changed, 1 warnings, 0 failures)",
    "Contextual prefaces: 3 pending, 1 failed",
  ],
);

dashboard.reindexStatus = {
  enabled: true,
  available: true,
  status: { model_id: "embed", write_lock: { held: false } },
};
assert.deepEqual(
  [...dashboard.mcpStatusLines()],
  ["Model: embed", "Index write lock: free"],
);

const loader = evalComponent("dashboard.js").window.knowledgeDashboard();
let requested = null;
loader.requestJSON = async (url) => {
  requested = url;
  return {
    enabled: true,
    available: true,
    status: { model_id: "m", write_lock: { held: false } },
  };
};
await loader.loadReindexStatus();
assert.equal(requested, "/api/mcp/reindex-status");
assert.equal(loader.reindexLoading, false);
assert.equal(loader.reindexStatus.available, true);

const failing = evalComponent("dashboard.js").window.knowledgeDashboard();
failing.requestJSON = async () => {
  throw new Error("offline");
};
await failing.loadReindexStatus();
assert.equal(failing.reindexLoading, false);
assert.equal(failing.reindexStatus.enabled, true);
assert.equal(failing.reindexStatus.available, false);
assert.equal(failing.reindexStatus.error, "offline");

console.log("MCP status helpers passed.");
