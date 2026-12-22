// Helpers shared by the report page and the open-work page, which read the
// same snapshot: starting and following a run, and counting comment markers. Spread after
// window.kbm; the page supplies refresh(), which reloads its data.
window.kbmReportRuns = {
  jobs: [],
  opsJobs: [],
  busy: false,
  pollTimer: null,

  // Job progress is small; fetch the full report only once the run finishes.
  async pollJobs() {
    try {
      const [jobs, opsJobs] = await Promise.all([
        this.requestJSON("/api/report/jobs"),
        this.requestJSON("/api/ops"),
      ]);
      this.jobs = jobs;
      this.opsJobs = opsJobs;
      const wasBusy = this.busy;
      this.busy = this.runningJobs().length > 0;
      if (wasBusy && !this.busy) {
        this.notice = "";
        await this.refresh();
      } else {
        this.schedulePoll();
      }
    } catch (error) {
      this.error = error.message;
    }
  },

  async startReport(options = {}) {
    if (typeof options === "boolean") options = { localOnly: options };
    this.error = "";
    this.notice = "";
    try {
      const query = new URLSearchParams();
      if (options.localOnly) query.set("no_remote", "1");
      if (options.force) {
        query.set("force", "1");
        if (!options.localOnly) query.set("remote", "1");
      }
      if (options.repo) query.set("repo", options.repo);
      const encodedQuery = query.toString();
      const suffix = encodedQuery ? `?${encodedQuery}` : "";
      const path = `/api/report/run${suffix}`;
      await this.requestJSON(path, { method: "POST" });
      this.busy = true;
      const scope = options.localOnly
        ? this.t("ui.report.scope_local", "Local")
        : this.t("ui.report.scope_full", "Full");
      const target = options.repo
        ? this.t("ui.report.for_repo", " for {{.Repo}}", { Repo: options.repo })
        : "";
      this.notice = this.t(
        "ui.report.report_started",
        "{{.Scope}} report started{{.Target}}.",
        {
          Scope: scope,
          Target: target,
        },
      );
      await this.pollJobs();
    } catch (error) {
      this.error = error.message;
    }
  },

  schedulePoll() {
    clearTimeout(this.pollTimer);
    this.pollTimer = this.busy ? setTimeout(() => this.pollJobs(), 1500) : null;
  },

  // NOTE and WARNING inform the reader of the code; the rest is work to do.
  isInfoMarker(kind) {
    return kind === "note" || kind === "warning";
  },

  // openMarkers counts the comment markers of one repository that are work.
  openMarkers(repo) {
    const counts = repo.todos?.marker_counts || {};
    return Object.keys(counts)
      .filter((kind) => !this.isInfoMarker(kind))
      .reduce((total, kind) => total + counts[kind], 0);
  },
};
