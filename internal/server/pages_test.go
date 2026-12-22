package server

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPagesRenderSharedPartials(t *testing.T) {
	_, _, srv := setup(t)
	defer srv.Close()
	for path, component := range map[string]string{
		"/":             "landingDashboard",
		"/knowledge":    "knowledgeDashboard",
		"/report":       "repoReportDashboard",
		"/report/todos": "openWorkDashboard",
	} {
		body := getPage(t, srv.URL+path, http.StatusOK)
		if strings.Contains(body, "[[") {
			t.Errorf("%s contains an unrendered template action", path)
		}
		for want, count := range map[string]int{
			`x-data="` + component + `"`: 1,
			`<aside class="kbm-aside"`:   1,
			`<nav class="kbm-navbar">`:   1,
			`id="kbm-dialog-title"`:      1,
			`<title>KBM-flow — `:         1,
			`class="is-active"`:          1,
			`href="` + path + `"`:        1,
		} {
			if got := strings.Count(body, want); got != count {
				t.Errorf("%s: %q appears %d times, want %d", path, want, got, count)
			}
		}
		// Translation placeholders belong to the browser, not to Go.
		if path == "/report" && !strings.Contains(body, "{{.Time}}") {
			t.Errorf("%s lost its {{.Time}} placeholders", path)
		}
		if got := strings.Contains(body, "stopServer()"); got != (path == "/knowledge") {
			t.Errorf("%s: stop button present = %v", path, got)
		}
	}
}

// Dev mode renders per request, so a partial edit shows on refresh and a broken
// template is an error response rather than a crash or a half page.
func TestDevStaticDirRendersPartials(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("index.html", `<p>[[ template "part.html" . ]]</p>`)
	write("partials/part.html", "one")
	t.Setenv("KBM_DEV_STATIC", dir)
	_, _, srv := setup(t)
	defer srv.Close()

	if body := getPage(t, srv.URL+"/", http.StatusOK); body != "<p>one</p>" {
		t.Fatalf("body = %q", body)
	}
	write("partials/part.html", "two")
	if body := getPage(t, srv.URL+"/", http.StatusOK); body != "<p>two</p>" {
		t.Fatalf("partial edit not picked up: %q", body)
	}
	write("partials/part.html", "[[ broken")
	getPage(t, srv.URL+"/", http.StatusInternalServerError)
}

func getPage(t *testing.T, url string, status int) string {
	t.Helper()
	res, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != status {
		t.Fatalf("GET %s = %d, want %d: %s", url, res.StatusCode, status, body)
	}
	return string(body)
}
