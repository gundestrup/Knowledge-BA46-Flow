// Package server exposes the review workflow over HTTP: a JSON API for
// operations and suggestions plus an embedded Bulma/Alpine review UI.
// It binds to localhost by default (see config http_addr) — /api/apply mutates
// the filesystem, so wider exposure must be a deliberate choice.
package server

import (
	"compress/gzip"
	"context"
	"database/sql"
	"embed"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"knowledge-ba46-flow/internal/config"
	"knowledge-ba46-flow/internal/database"
	"knowledge-ba46-flow/internal/i18n"
	"knowledge-ba46-flow/internal/logging"
	"knowledge-ba46-flow/internal/paths"
	repositoryreport "knowledge-ba46-flow/internal/report"
	"knowledge-ba46-flow/internal/review"
	"knowledge-ba46-flow/internal/version"
)

//go:embed static/index.html
var landingUI []byte

//go:embed static/knowledge.html
var knowledgeUI []byte

//go:embed static/report.html
var reportUI []byte

//go:embed static/robots.txt
var robotsTxt []byte

//go:embed static/favicon.ico
var faviconICO []byte

//go:embed static/site.webmanifest
var siteWebmanifest []byte

//go:embed static
var staticFiles embed.FS

// Listen starts the HTTP server on c.HTTPAddr and blocks until the process is
// interrupted (SIGINT/SIGTERM), then shuts down gracefully.
func Listen(ctx context.Context, c config.Config, db *database.DB) error {
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()

	// A 'running' job cannot survive a restart — mark leftovers as failed so
	// they don't show up as perpetually running in job history.
	if err := db.FailStaleJobs(context.WithoutCancel(ctx)); err != nil {
		return err
	}

	stopCh := make(chan struct{})
	srv := &http.Server{
		Addr:              c.HTTPAddr,
		Handler:           NewMux(c, db, stopCh),
		ReadHeaderTimeout: 10 * time.Second,
	}
	errCh := make(chan error, 1)
	go func() {
		logging.Infof("KBM-flow listening on http://%s", srv.Addr)
		errCh <- srv.ListenAndServe()
	}()
	select {
	case <-ctx.Done():
	case <-stopCh:
		logging.Infof("shutdown requested via the web UI — stopping gracefully")
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second) // NOSONAR — request ctx may be cancelled; shutdown needs its own
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}

// NewMux builds the API, landing page, knowledge-review UI, and report UI.
// stop may be nil — the shutdown endpoint then reports unavailable; production
// use goes through Listen, which wires it to graceful server shutdown.
func NewMux(c config.Config, db *database.DB, stop chan<- struct{}) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/documents", documents(db))
	mux.HandleFunc("GET /api/documents/page", documentIndexPage(db))
	mux.HandleFunc("GET /api/models", modelsData(c, db))
	mux.HandleFunc("GET /api/suggestions", suggestions(c, db))
	mux.HandleFunc("GET /api/suggestions/{id}", suggestion(c, db))
	o := &ops{c: c, db: db}
	mux.HandleFunc("POST /api/suggestions/{id}/decide", o.decide)
	mux.HandleFunc("POST /api/apply", o.applyAccepted)
	mux.HandleFunc("GET /api/reconcile", o.previewReconcile)
	mux.HandleFunc("POST /api/reconcile", o.confirmReconcile)
	mux.HandleFunc("POST /api/ops", o.create)
	mux.HandleFunc("GET /api/ops", o.listJobs)
	mux.HandleFunc("GET /api/ops/{id}", o.get)
	mux.HandleFunc("GET /api/report", reportData(c, db))
	mux.HandleFunc("GET /api/report/history", reportHistory(db))
	mux.HandleFunc("GET /api/mcp/reindex-status", mcpReindexStatus(c))
	mux.HandleFunc("GET /api/progress", knowledgeProgress(db))
	mux.HandleFunc("GET /api/i18n", i18nData)
	mux.HandleFunc("GET /api/dashboard", landingData(c, db))
	mux.HandleFunc("POST /api/report/run", o.createReport)
	mux.HandleFunc("GET /api/report/jobs", o.listReportJobs)
	mux.HandleFunc("GET /api/report/jobs/{id}", o.getReportJob)
	mux.HandleFunc("POST /api/shutdown", o.shutdown(stop))
	dev := devStaticFS()
	mux.HandleFunc("GET /knowledge", servePage(dev, "knowledge.html", knowledgeUI))
	mux.HandleFunc("GET /knowledge/{$}", servePage(dev, "knowledge.html", knowledgeUI))
	mux.HandleFunc("GET /report", servePage(dev, "report.html", reportUI))
	mux.HandleFunc("GET /report/{$}", servePage(dev, "report.html", reportUI))
	mux.Handle("GET /static/", staticCache(dev != nil, staticHandler(dev)))
	mux.Handle("GET /robots.txt", staticCache(dev != nil, serveFile(dev, "robots.txt", robotsTxt, "text/plain; charset=utf-8")))
	mux.Handle("GET /favicon.ico", staticCache(dev != nil, serveFile(dev, "favicon.ico", faviconICO, "image/vnd.microsoft.icon")))
	mux.Handle("GET /site.webmanifest", staticCache(dev != nil, serveFile(dev, "site.webmanifest", siteWebmanifest, "application/manifest+json")))
	mux.HandleFunc("GET /sitemap.xml", sitemapXML)
	mux.HandleFunc("POST /api/client-log", clientLog)
	mux.HandleFunc("GET /{$}", servePage(dev, "index.html", landingUI)) // {$} matches the root path only
	return securityHeaders(compressResponses(protectLocalRequests(c.HTTPAddr, requestLog(mux))))
}

// protectLocalRequests blocks browser CSRF and DNS rebinding before a request
// reaches the API. The normal listener is loopback-only, but a browser visiting
// another site can still send requests to its own localhost.
func protectLocalRequests(listenAddr string, next http.Handler) http.Handler {
	csrf := http.NewCrossOriginProtection()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !allowedRequestHost(listenAddr, r.Host) {
			writeErr(w, http.StatusForbidden, errors.New("untrusted request host"))
			return
		}
		if err := csrf.Check(r); err != nil {
			writeErr(w, http.StatusForbidden, errors.New("cross-origin request forbidden"))
			return
		}
		next.ServeHTTP(w, r)
	})
}

func allowedRequestHost(listenAddr, requestHost string) bool {
	if listenAddr == "" {
		return true // NewMux unit-test configs; loaded configs always set http_addr.
	}
	listenHost, _, err := net.SplitHostPort(listenAddr)
	if err != nil {
		return false
	}
	host, _, err := net.SplitHostPort(requestHost)
	if err != nil {
		host = requestHost
	}
	host = strings.TrimSuffix(strings.ToLower(host), ".")
	listenHost = strings.ToLower(listenHost)
	if listenHost == "localhost" || (net.ParseIP(listenHost) != nil && net.ParseIP(listenHost).IsLoopback()) {
		return host == "localhost" || (net.ParseIP(host) != nil && net.ParseIP(host).IsLoopback())
	}
	// Binding all interfaces is already an explicit, unauthenticated opt-in.
	if listenHost == "0.0.0.0" || listenHost == "::" {
		return true
	}
	return host == listenHost
}

// requestLog emits one DEBUG line per HTTP request — method, path, status,
// duration. Silent unless config log_level is "debug"; static asset hits are
// skipped so polls of the UI don't drown the signal.
func requestLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/static/") {
			next.ServeHTTP(w, r)
			return
		}
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		logging.Debugf("%s %s -> %d (%s)", r.Method, r.URL.Path, rec.status, time.Since(start).Round(time.Millisecond))
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

// clientLog receives the browser's uncaught errors and unhandled rejections
// (see static/clientlog.js) so UI failures land in the server log with their
// stack — a JavaScript error never otherwise reaches the Go process.
func clientLog(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Message string `json:"message"`
		Source  string `json:"source"`
		Line    int    `json:"line"`
		Stack   string `json:"stack"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&b); err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid client log payload: %w", err))
		return
	}
	where := b.Source
	if b.Line > 0 {
		where = fmt.Sprintf("%s:%d", b.Source, b.Line)
	}
	logging.Infof("client error: %s (%s)", b.Message, where)
	if b.Stack != "" {
		logging.Infof("client stack: %s", b.Stack)
	}
	w.WriteHeader(http.StatusNoContent)
}

// securityHeaders sets baseline response headers on every route. The CSP
// forbids inline scripts and remote origins; script-src is 'self' alone
// because the vendored @alpinejs/csp build evaluates directives without
// `new Function` — 'unsafe-eval' must not return.
func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/static/") {
			w.Header().Set("Cache-Control", "no-store")
		}
		w.Header().Set("Content-Security-Policy",
			"default-src 'self'; script-src 'self'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
}

// Only text responses are compressed. Keep ranges, HEAD and event streams
// untouched; otherwise Content-Length, partial responses and flushing break.
func compressResponses(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !compressiblePath(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}
		w.Header().Add("Vary", "Accept-Encoding")
		if r.Method != http.MethodGet || r.Header.Get("Range") != "" ||
			strings.Contains(r.Header.Get("Accept"), "text/event-stream") || !acceptsGzip(r.Header.Get("Accept-Encoding")) {
			next.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Content-Encoding", "gzip")
		gz := gzip.NewWriter(w)
		defer func() {
			if err := gz.Close(); err != nil {
				logging.Debugf("gzip response flush: %v", err)
			}
		}()
		next.ServeHTTP(&gzipResponseWriter{ResponseWriter: w, writer: gz}, r)
	})
}

type gzipResponseWriter struct {
	http.ResponseWriter
	writer *gzip.Writer
}

func (w *gzipResponseWriter) WriteHeader(status int) {
	w.Header().Del("Content-Length")
	w.ResponseWriter.WriteHeader(status)
}

func (w *gzipResponseWriter) Write(p []byte) (int, error) {
	w.Header().Del("Content-Length")
	return w.writer.Write(p)
}

func compressiblePath(path string) bool {
	if strings.HasPrefix(path, "/api/") || path == "/" || path == "/knowledge" ||
		path == "/knowledge/" || path == "/report" || path == "/report/" ||
		path == "/robots.txt" || path == "/sitemap.xml" {
		return true
	}
	if !strings.HasPrefix(path, "/static/") {
		return false
	}
	for _, suffix := range []string{".css", ".js", ".svg", ".json", ".webmanifest", ".md", ".html"} {
		if strings.HasSuffix(path, suffix) {
			return true
		}
	}
	return false
}

func acceptsGzip(acceptEncoding string) bool {
	for part := range strings.SplitSeq(acceptEncoding, ",") {
		name, params, _ := strings.Cut(strings.TrimSpace(part), ";")
		if strings.TrimSpace(name) != "gzip" {
			continue
		}
		for param := range strings.SplitSeq(params, ";") {
			key, value, ok := strings.Cut(strings.TrimSpace(param), "=")
			if ok && key == "q" {
				q, err := strconv.ParseFloat(value, 64)
				return err == nil && q > 0
			}
		}
		return true
	}
	return false
}

func staticCache(dev bool, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if dev {
			w.Header().Set("Cache-Control", "no-store")
		} else {
			// Assets have stable names across builds, so do not cache them
			// immutably: an upgrade must become visible within one hour. The
			// version-scoped ETag (weak: gzip rewrites the bytes) turns every
			// post-TTL check into a cheap 304 revalidation instead of a full
			// refetch, while an upgraded binary still busts the tag.
			etag := `W/"` + version.Version + `:` + r.URL.Path + `"`
			w.Header().Set("Cache-Control", "public, max-age=3600")
			w.Header().Set("ETag", etag)
			if r.Method == http.MethodGet || r.Method == http.MethodHead {
				for candidate := range strings.SplitSeq(r.Header.Get("If-None-Match"), ",") {
					if tag := strings.TrimSpace(candidate); tag == etag || tag == "*" {
						w.WriteHeader(http.StatusNotModified)
						return
					}
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

// staticHandler serves locally embedded Bulma and Alpine assets — or the dev
// directory when KBM_DEV_STATIC is set. Keeping them in the binary makes the
// dashboard usable offline and avoids third-party requests from the user's
// browser.
func staticHandler(devFS fs.FS) http.Handler {
	files := devFS
	if files == nil {
		var err error
		if files, err = fs.Sub(staticFiles, "static"); err != nil {
			return http.NotFoundHandler()
		}
	}
	return http.StripPrefix("/static/", http.FileServer(http.FS(files)))
}

// documents returns every tracked document with its analysis metadata.
func documents(db *database.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		docs, err := db.Documents(r.Context())
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusOK, docs)
	}
}

// documentIndexPage sends a bounded projection to the review table while
// leaving the full /api/documents response intact for existing API clients.
func documentIndexPage(db *database.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		limit := 20
		if raw := r.URL.Query().Get("limit"); raw != "" {
			n, err := strconv.Atoi(raw)
			if err != nil || n < 1 || n > 100 {
				writeErr(w, http.StatusBadRequest, errors.New("limit must be between 1 and 100"))
				return
			}
			limit = n
		}
		offset := 0
		if raw := r.URL.Query().Get("offset"); raw != "" {
			n, err := strconv.Atoi(raw)
			if err != nil || n < 0 {
				writeErr(w, http.StatusBadRequest, errors.New("offset must be a non-negative integer"))
				return
			}
			offset = n
		}
		items, total, err := db.DocumentIndexPage(r.Context(), limit, offset)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		writeJSON(w, http.StatusOK, struct {
			Documents []database.DocumentIndexItem `json:"documents"`
			Total     int                          `json:"total"`
		}{items, total})
	}
}

// suggestions lists suggestions filtered by ?status= (default "pending").
// proposed_content is stripped — it can be huge; GET /api/suggestions/{id} has it.
func suggestions(c config.Config, db *database.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		status := r.URL.Query().Get("status")
		if status == "" {
			status = "pending"
		}
		sugs, err := db.Suggestions(r.Context(), status)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		queue, err := db.ActiveSuggestions(r.Context())
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		accepted := map[string]int64{}
		for _, s := range queue {
			if s.Status == "accepted" {
				accepted[s.DocumentPath] = s.ID
			}
		}
		for i := range sugs {
			if status == "pending" || status == "accepted" {
				a := review.Assess(r.Context(), c, db, sugs[i], accepted)
				sugs[i].ReviewState, sugs[i].ReviewReason = a.State, a.Reason
				sugs[i].ChangeTypes, sugs[i].DocumentID, sugs[i].AcceptedID = a.ChangeTypes, a.DocumentID, a.AcceptedID
			} else {
				// The original before-image is not archived. Do not invent
				// historical change types by comparing against today's note.
				sugs[i].ChangeTypes = []string{"unknown"}
				if sugs[i].Action != "expand" {
					sugs[i].ChangeTypes = []string{"file"}
				}
			}
			sugs[i].ProposedContent = ""
		}
		writeJSON(w, http.StatusOK, sugs)
	}
}

// suggestion returns one suggestion in full, including proposed_content, plus
// the current file content so the review UI can render a diff. The read is
// os.Root-confined and capped at MaxDocumentBytes — failures are reported in
// current_content_error and never fail the request itself.
func suggestion(c config.Config, db *database.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s, err := db.Suggestion(r.Context(), pathID(r))
		if errors.Is(err, sql.ErrNoRows) {
			writeErr(w, http.StatusNotFound, fmt.Errorf("suggestion not found"))
			return
		}
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		s.CurrentContent, s.CurrentContentError = currentContent(c, s.DocumentPath)
		writeJSON(w, http.StatusOK, s)
	}
}

// currentContent reads a document inside the repository for the diff view.
// Returns (content, "") on success or ("", reason) — an unreadable or
// oversized file downgrades the UI to proposed-text-only rather than failing.
func currentContent(c config.Config, rel string) (string, string) {
	root, err := os.OpenRoot(c.RepositoryPath)
	if err != nil {
		return "", "repository is not readable"
	}
	defer root.Close()
	local, err := paths.CleanRelative(rel)
	if err != nil {
		return "", "invalid document path"
	}
	f, err := root.Open(local)
	if err != nil {
		return "", "file not found or unreadable"
	}
	defer f.Close()
	limit := c.MaxDocumentBytes
	if limit <= 0 {
		limit = 200000 // same default config.Load applies
	}
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return "", "file not found or unreadable"
	}
	if int64(len(b)) > limit {
		return "", "file too large to diff"
	}
	return string(b), ""
}

// decideBody is the POST body for the decide endpoint.
type decideBody struct {
	Status string `json:"status"` // "accepted" or "rejected"
	// Note is the reviewer's optional "why" — stored on the suggestion and
	// shown back to the model as review feedback on later runs.
	Note string `json:"note"`
}

// decide transitions a pending suggestion to accepted/rejected — the HTTP
// equivalent of `KBM-flow accept|reject ID`.
func decide(c config.Config, db *database.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var b decideBody
		if err := json.NewDecoder(r.Body).Decode(&b); err != nil {
			writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid JSON body: %w", err))
			return
		}
		if b.Status != "accepted" && b.Status != "rejected" && b.Status != "pending" {
			writeErr(w, http.StatusBadRequest, fmt.Errorf("status must be 'accepted', 'rejected', or 'pending' (withdraw acceptance)"))
			return
		}
		if err := review.DecideCurrent(r.Context(), c, db, strconv.FormatInt(pathID(r), 10), b.Status, b.Note); err != nil {
			writeErr(w, http.StatusConflict, err) // already decided or unknown id
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": b.Status})
	}
}

// devStaticFS returns a filesystem rooted at the directory named by
// KBM_DEV_STATIC, or nil when the variable is unset or not a directory.
// With it set, the UI pages and /static/ assets are read from disk on every
// request — frontend work then only needs a save and a browser refresh, not
// a rebuild. Development use only.
func devStaticFS() fs.FS {
	dir := os.Getenv("KBM_DEV_STATIC")
	if dir == "" {
		return nil
	}
	// #nosec G703 -- dev-only: the operator sets KBM_DEV_STATIC to serve local
	// UI files from disk; there is no untrusted input to traverse.
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		logging.Infof("KBM_DEV_STATIC=%q is not a directory — serving embedded UI assets", dir)
		return nil
	}
	logging.Infof("serving UI assets from %s (KBM_DEV_STATIC dev mode)", dir)
	return os.DirFS(dir)
}

// servePage serves one of the UI pages: from devFS when KBM_DEV_STATIC is
// set, else the embedded copy.
func servePage(devFS fs.FS, name string, embedded []byte) http.HandlerFunc {
	return serveFile(devFS, name, embedded, "text/html; charset=utf-8")
}

func serveFile(devFS fs.FS, name string, embedded []byte, contentType string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if devFS != nil {
			http.ServeFileFS(w, r, devFS, name)
			return
		}
		w.Header().Set("Content-Type", contentType)
		// Embedded static page — no user input to escape.
		// nosemgrep: no-direct-write-to-responsewriter
		_, _ = w.Write(embedded)
	}
}

// sitemapXML lists the three page URLs under the request host — already
// validated by protectLocalRequests — so the sitemap follows the configured
// listen address.
func sitemapXML(w http.ResponseWriter, r *http.Request) {
	var b strings.Builder
	b.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n")
	b.WriteString("<urlset xmlns=\"http://www.sitemaps.org/schemas/sitemap/0.9\">\n")
	for _, path := range []string{"/", "/knowledge", "/report"} {
		b.WriteString("  <url><loc>http://")
		if err := xml.EscapeText(&b, []byte(r.Host)); err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		b.WriteString(path)
		b.WriteString("</loc></url>\n")
	}
	b.WriteString("</urlset>\n")
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	// Embedded static XML — no user input to escape beyond the XML-escaped host.
	// nosemgrep: no-direct-write-to-responsewriter, no-io-writestring-to-responsewriter
	_, _ = io.WriteString(w, b.String())
}

func reportData(c config.Config, db *database.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		empty := repositoryreport.Snapshot{
			Configured:    c.Report.RegistryPath != "",
			RemoteEnabled: c.Report.WantsRemote(),
			Scope:         "local-only",
			Repos:         []repositoryreport.Repository{},
		}
		if !empty.Configured {
			writeJSON(w, http.StatusOK, empty)
			return
		}
		_, data, err := db.RepoReportSnapshot(r.Context())
		if errors.Is(err, sql.ErrNoRows) {
			writeJSON(w, http.StatusOK, empty)
			return
		}
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		if !json.Valid(data) {
			writeErr(w, http.StatusInternalServerError, fmt.Errorf("stored report snapshot is invalid"))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		// JSON snapshot served as application/json — not rendered as HTML.
		// nosemgrep: no-direct-write-to-responsewriter
		_, _ = w.Write(data)
	}
}

// reportHistory returns per-run report summaries oldest-first for the
// progress-over-time chart on the report page.
func reportHistory(db *database.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		points, err := db.RepoReportHistory(r.Context(), 0)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		if points == nil {
			points = []database.ReportHistoryPoint{}
		}
		writeJSON(w, http.StatusOK, map[string]any{"points": points})
	}
}

// knowledgeProgress aggregates per-day document/suggestion pipeline events
// for the progress chart on the knowledge page.
func knowledgeProgress(db *database.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		days, err := db.KnowledgeProgress(r.Context())
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		if days == nil {
			days = []database.KnowledgeProgressDay{}
		}
		writeJSON(w, http.StatusOK, map[string]any{"days": days})
	}
}

// i18nData serves the UI's message catalog. ?lang=<tag> is the explicit
// override the dashboard's locale picker sends; otherwise the browser's
// Accept-Language negotiates. The response is the flattened key → message
// map Alpine's t() resolves, plus the shipped locale list for the picker.
func i18nData(w http.ResponseWriter, r *http.Request) {
	pref := r.URL.Query().Get("lang")
	if pref == "" {
		pref = r.Header.Get("Accept-Language")
	}
	tag, messages, err := i18n.Messages(pref)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	w.Header().Set("Vary", "Accept-Language")
	writeJSON(w, http.StatusOK, map[string]any{
		"locale":   tag,
		"locales":  i18n.Supported(),
		"messages": messages,
	})
}

// pathID parses the {id} path wildcard; non-numeric values yield -1, which can
// never match a real AUTOINCREMENT id.
func pathID(r *http.Request) int64 {
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	return id
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, err error) {
	writeJSON(w, code, map[string]string{"error": err.Error()})
}
