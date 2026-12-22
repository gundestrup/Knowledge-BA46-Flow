import assert from "node:assert/strict";
import { evalComponent } from "./eval-component.mjs";

const page = evalComponent("todos.js").window.openWorkDashboard();
const repo = (name, todos) => ({ name, web_url: "", todos });
assert.equal(page.scanned, false);
assert.equal(page.tiles[0].value, "—", "unscanned snapshots show no number");

page.snapshot = {
  summary: { todo_open: 2, todo_files: 2, todo_markers: 1 },
  repos: [
    repo("empty", { files: [], markers: [], marker_counts: {} }),
    repo("notes", {
      files: [],
      markers: [{ kind: "note", path: "a.go", line: 1, text: "keep" }],
      marker_counts: { note: 1 },
    }),
    repo("prose", {
      file_count: 1,
      files: [
        {
          path: "TODO.md",
          open: 0,
          done: 0,
          sections: [
            { line: 2, text: "Fixtures — OPEN", state: "open" },
            { line: 5, text: "Background" },
          ],
        },
      ],
      markers: [],
      marker_counts: {},
    }),
    repo("tasks", {
      file_count: 1,
      open: 2,
      done: 1,
      files: [
        {
          path: "x.todo.md",
          open: 2,
          done: 1,
          items: [
            { line: 3, text: "Write parser", section: "Later" },
            { line: 4, text: "Ship it" },
          ],
        },
      ],
      markers: [
        { kind: "fixme", path: "b.go", line: 9, text: "race" },
        { kind: "warning", path: "b.go", line: 10, text: "slow" },
      ],
      marker_counts: { fixme: 1, warning: 1 },
    }),
    { name: "missing", error: "path missing" },
  ],
};
const names = () => Array.from(page.rows, (row) => row.name);
const row = (name) => page.rows.find((r) => r.name === name);

assert.equal(page.scanned, true);
assert.deepEqual(names(), ["tasks", "prose"], "most open work first");
assert.equal(row("tasks").openTotal, 3);
assert.deepEqual(
  Array.from(row("tasks").markers, (m) => `${m.kind} ${m.where}`),
  ["FIXME b.go:9"],
  "information markers stay hidden by default",
);
// Headings are listed for a file without checkboxes, but never counted.
assert.equal(row("prose").open, 0);
assert.deepEqual(
  Array.from(row("prose").files[0].entries, (e) => [e.text, e.state]),
  [
    ["Fixtures — OPEN", "open"],
    ["Background", ""],
  ],
);

page.showInfo = true;
assert.deepEqual(names(), ["tasks", "notes", "prose"]);
assert.equal(row("tasks").markers.length, 2);
page.showInfo = false;

page.showEmpty = true;
assert.equal(names().length, 5);
assert.equal(row("missing").error, "path missing");
page.showEmpty = false;

// A search narrows the listed entries; a repository name shows all of them.
page.filter = "PARSER";
assert.deepEqual(names(), ["tasks"]);
assert.equal(row("tasks").files[0].entries.length, 1);
assert.equal(row("tasks").open, 2, "counts are not narrowed");
page.filter = "tasks";
assert.equal(row("tasks").files[0].entries.length, 2);
page.filter = "nothing here";
assert.equal(page.rows.length, 0);

const report = evalComponent("report.js").window.repoReportDashboard();
assert.equal(report.hasTodos({ name: "old snapshot" }), false);
const tasks = page.snapshot.repos[3];
assert.equal(report.hasTodos(tasks), true);
assert.equal(report.todosText(tasks), "Open work: 3 items, 1 todo files");
assert.equal(
  report.todosUrl({ name: "a b&c" }),
  "/report/todos?repo=a%20b%26c",
);

console.log("Open-work rows, search, and report links passed.");
