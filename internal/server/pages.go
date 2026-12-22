package server

import (
	"bytes"
	"fmt"
	"html/template"
	"io/fs"
	"net/http"
)

// page is one UI page: a template under static/ plus the values the shared
// partials (static/partials/*.html — head, sidebar, navbar, dialog) read.
type page struct {
	File   string
	Title  string
	Active string // sidebar entry to highlight
}

var (
	landingPage   = page{File: "index.html", Title: "KBM-flow — home", Active: "home"}
	knowledgePage = page{File: "knowledge.html", Title: "KBM-flow — knowledge review", Active: "knowledge"}
	reportPage    = page{File: "report.html", Title: "KBM-flow — repository report", Active: "report"}
	todosPage     = page{File: "todos.html", Title: "KBM-flow — open work", Active: "todos"}
)

// render assembles the page from files. The delimiters are [[ ]] because the
// pages carry {{.Name}} placeholders inside their translation defaults, which
// the browser resolves.
func (p page) render(files fs.FS) ([]byte, error) {
	tmpl := template.New(p.File).Delims("[[", "]]")
	partials, err := fs.Glob(files, "partials/*.html")
	if err != nil {
		return nil, fmt.Errorf("list page partials: %w", err)
	}
	if tmpl, err = tmpl.ParseFS(files, append(partials, p.File)...); err != nil {
		return nil, fmt.Errorf("parse page %s: %w", p.File, err)
	}
	var out bytes.Buffer
	if err := tmpl.ExecuteTemplate(&out, p.File, p); err != nil {
		return nil, fmt.Errorf("render page %s: %w", p.File, err)
	}
	return out.Bytes(), nil
}

// servePage serves one UI page. The embedded copy is rendered once; with
// KBM_DEV_STATIC set the page is read from devFS and rendered per request.
func servePage(devFS fs.FS, p page) http.HandlerFunc {
	files := devFS
	if files == nil {
		files = embeddedStatic()
	}
	body, err := p.render(files)
	return func(w http.ResponseWriter, _ *http.Request) {
		body, err := body, err
		if devFS != nil {
			body, err = p.render(devFS)
			w.Header().Set("Cache-Control", "no-store")
		}
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		// Rendered from embedded templates and constants — no user input.
		// nosemgrep: no-direct-write-to-responsewriter
		_, _ = w.Write(body)
	}
}
