// Open work written down in the registered repositories: todo files and tagged
// source comments, read from the repository-report snapshot.
//
// `rows` prepares everything the template shows. The Alpine CSP build parses
// only simple expressions and does not track `this` reads made by methods
// called inside x-for, so the template binds plain properties of a row.
window.openWorkDashboard = () => ({
  snapshot: { configured: false, repos: [], summary: {} },
  snapshotLoaded: false,
  error: "",
  notice: "",
  filter: "",
  showInfo: false,
  showEmpty: false,
  expanded: null,

  ...window.kbm,
  ...window.kbmReportRuns,

  async init() {
    if (typeof window.location !== "undefined") {
      const repo = new URLSearchParams(window.location.search).get("repo");
      if (repo) {
        this.filter = repo;
        this.expanded = repo;
      }
    }
    await Promise.all([this.loadI18n(), this.refresh()]);
  },

  async refresh() {
    try {
      const [snapshot, jobs, opsJobs] = await Promise.all([
        this.requestJSON("/api/report"),
        this.requestJSON("/api/report/jobs"),
        this.requestJSON("/api/ops"),
      ]);
      this.snapshot = snapshot;
      this.snapshotLoaded = true;
      this.jobs = jobs;
      this.opsJobs = opsJobs;
      this.busy = this.runningJobs().length > 0;
      this.schedulePoll();
    } catch (error) {
      this.error = error.message;
    }
  },

  // A snapshot stored by an older version has no scan results at all.
  get scanned() {
    return (this.snapshot.repos || []).some((repo) => repo.todos);
  },

  get tiles() {
    const summary = this.scanned ? this.snapshot.summary : {};
    return [
      {
        icon: "icon-square-check-big",
        label: this.t("ui.todos.stat_open", "Open items"),
        value: summary.todo_open ?? "—",
      },
      {
        icon: "icon-file-text",
        label: this.t("ui.todos.stat_files", "Todo files"),
        value: summary.todo_files ?? "—",
      },
      {
        icon: "icon-scan-search",
        label: this.t("ui.todos.stat_markers", "Open markers in code"),
        value: summary.todo_markers ?? "—",
      },
    ];
  },

  get rows() {
    const needle = this.filter.trim().toLowerCase();
    return (this.snapshot.repos || [])
      .map((repo) => this.repoRow(repo, needle))
      .filter(
        (row) =>
          (this.showEmpty || row.hasWork) &&
          (row.nameMatches || row.files.length > 0 || row.markers.length > 0),
      )
      .sort(
        (a, b) => b.openTotal - a.openTotal || a.name.localeCompare(b.name),
      );
  },

  // repoRow narrows the listed entries to those matching the search, unless
  // the repository name itself matches. Counts always cover everything.
  repoRow(repo, needle) {
    const todos = repo.todos || {};
    const nameMatches = repo.name.toLowerCase().includes(needle);
    const matches = (...texts) =>
      nameMatches || texts.join(" ").toLowerCase().includes(needle);
    const counts = todos.marker_counts || {};
    const chips = Object.keys(counts)
      .filter((kind) => this.showInfo || !this.isInfoMarker(kind))
      .sort((a, b) => a.localeCompare(b))
      .map((kind) => ({
        kind,
        text: `${kind.toUpperCase()} ${counts[kind]}`,
        color: this.markerClass(kind),
      }));
    const openMarkers = this.openMarkers(repo);
    return {
      name: repo.name,
      url: repo.web_url || null,
      nameMatches,
      error: repo.error || todos.error || "",
      truncated: Boolean(todos.truncated),
      fileCount: todos.file_count || 0,
      open: todos.open || 0,
      done: todos.done || 0,
      openTotal: (todos.open || 0) + openMarkers,
      hasWork: (todos.file_count || 0) > 0 || chips.length > 0,
      chips,
      files: (todos.files || [])
        .map((file) => this.fileView(file, matches))
        .filter((file) => file.entries.length > 0 || matches(file.path)),
      markers: (todos.markers || [])
        .filter((marker) => this.showInfo || !this.isInfoMarker(marker.kind))
        .filter((marker) => matches(marker.kind, marker.path, marker.text))
        .map((marker) => ({
          kind: marker.kind.toUpperCase(),
          color: this.markerClass(marker.kind),
          where: `${marker.path}:${marker.line}`,
          text: marker.text || "",
        })),
    };
  },

  // A file with checkboxes lists its open items. One without lists its
  // headings, with a state only where the heading names one.
  fileView(file, matches) {
    const hasTasks = file.open + file.done > 0;
    const entries = hasTasks ? file.items : file.sections;
    return {
      path: file.path,
      summary: hasTasks
        ? this.t("ui.todos.file_counts", "{{.Open}} open · {{.Done}} done", {
            Open: file.open,
            Done: file.done,
          })
        : this.t("ui.todos.no_checkboxes", "no checkboxes — headings shown"),
      entries: (entries || [])
        .filter((entry) => matches(file.path, entry.text, entry.section || ""))
        .map((entry) => ({
          line: entry.line,
          text: entry.text,
          section: entry.section || "",
          state: this.stateLabel(entry.state),
          color: entry.state === "done" ? "is-success" : "is-warning",
        })),
    };
  },

  stateLabel(state) {
    if (state === "open") return this.t("ui.todos.state_open", "open");
    if (state === "done") return this.t("ui.todos.state_done", "done");
    return "";
  },

  markerClass(kind) {
    if (this.isInfoMarker(kind)) return "is-light";
    return kind === "todo" ? "is-info is-light" : "is-danger is-light";
  },

  toggleExpand(name) {
    this.expanded = this.expanded === name ? null : name;
  },

  statusText() {
    if (this.busy)
      return this.t("ui.report.run_in_progress", "A report run is in progress");
    if (!this.snapshot.generated_at)
      return this.t("ui.report.no_snapshot", "No report snapshot yet");
    return this.t("ui.todos.scanned_at", "Scanned {{.Time}}", {
      Time: this.formatTime(this.snapshot.generated_at),
    });
  },
});

if (typeof document !== "undefined") {
  document.addEventListener("alpine:init", () => {
    Alpine.data("openWorkDashboard", window.openWorkDashboard);
  });
}
