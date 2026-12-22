package report

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"knowledge-ba46-flow/internal/config"
)

func TestIsTodoFile(t *testing.T) {
	for name, want := range map[string]bool{
		"TODO.md": true, "docs/todo.md": true, "README.todo.md": true, "Plan.ToDo.api.md": true,
		"x.todos.markdown": true, "todo-app.md": false, "mytodo.md": false, "README.md": false,
		"todo.go": false, "todo": false, "README.md.todo": false,
	} {
		if got := isTodoFile(name); got != want {
			t.Errorf("isTodoFile(%q) = %v, want %v", name, got, want)
		}
	}
}

func scanMarkers(name, content string) *TodoInfo {
	info := &TodoInfo{MarkerCounts: map[string]int{}}
	info.addMarkers(name, content, markerPatternFor(name))
	return info
}

func TestMarkersAcceptTagsInAnyCase(t *testing.T) {
	for _, test := range []struct{ name, line, kind, text string }{
		{"a.go", "// TODO: write it", "todo", "write it"},
		{"a.go", "x := 1 // todo(svend): lower", "todo", "(svend): lower"},
		{"a.go", "// FIXME without colon", "fixme", "without colon"},
		{"a.js", "/* Hack: around it */", "hack", "around it"},
		{"a.js", " * @todo docblock tag", "todo", "docblock tag"},
		{"a.rb", "# Bugs: two of them", "bug", "two of them"},
		{"a.yml", "key: 1 # NOTE keep", "note", "keep"},
		{"Dockerfile", "# warning: old base", "warning", "old base"},
		{"a.sql", "-- TODO index", "todo", "index"},
		{"a.css", "/* TODO: color */", "todo", "color"},
		{"a.html", "<!-- TODO: markup -->", "todo", "markup"},
		{"a.erb", "<%# FIXME: view %>", "fixme", "view"},
		{"a.php", "# TODO: php hash", "todo", "php hash"},
	} {
		info := scanMarkers(test.name, test.line+"\n")
		if len(info.Markers) != 1 {
			t.Errorf("%s %q: markers = %+v, want one", test.name, test.line, info.Markers)
			continue
		}
		if got := info.Markers[0]; got.Kind != test.kind || got.Text != test.text || got.Line != 1 {
			t.Errorf("%s %q = %+v, want %s %q", test.name, test.line, got, test.kind, test.text)
		}
	}
}

func TestMarkersIgnoreProseStringsAndSelectors(t *testing.T) {
	for _, test := range []struct{ name, line string }{
		{"a.go", "// note that this is prose"},
		{"a.go", "// fixes a bug in the parser"},
		{"a.go", `s := "// TODO: in a string"`},
		{"a.go", `u := "https://todo:80/x"`},
		{"a.go", "todo := next()"},
		{"a.go", "// NOTE_KIND is a constant"},
		{"a.css", "#todo:hover { color: red }"},
		{"a.rb", `"#{note: 1}"`},
		{"a.sh", "echo note: hello"},
	} {
		if info := scanMarkers(test.name, test.line+"\n"); len(info.Markers) != 0 {
			t.Errorf("%s %q matched %+v", test.name, test.line, info.Markers)
		}
	}
	if markerPatternFor("README.md") != nil || markerPatternFor("logo.png") != nil {
		t.Error("Markdown and binary files must not be scanned for comment markers")
	}
}

func TestMarkerCapsKeepOpenWorkAndExactCounts(t *testing.T) {
	info := scanMarkers("a.go", strings.Repeat("// NOTE: x\n", maxTodoMarkersListed+50)+"// TODO: real work\n")
	if !info.Truncated || info.MarkerCounts["note"] != maxTodoMarkersListed+50 {
		t.Fatalf("truncated=%v counts=%v", info.Truncated, info.MarkerCounts)
	}
	if last := info.Markers[len(info.Markers)-1]; last.Kind != "todo" {
		t.Fatalf("notes crowded out open work: last marker %+v", last)
	}
}

func TestParseTodoFileCheckboxes(t *testing.T) {
	file, truncated := parseTodoFile("TODO.md", "# Title\n\n- [ ] first\n\n## Later\n\n1. [ ] numbered\n* [x] finished\n\n```md\n- [ ] in a fence\n## not a heading\n```\n")
	if truncated || file.Open != 2 || file.Done != 1 || file.Sections != nil {
		t.Fatalf("file = %+v truncated=%v", file, truncated)
	}
	want := []TodoItem{{Line: 3, Text: "first", Section: "Title"}, {Line: 7, Text: "numbered", Section: "Later"}}
	if !slices.Equal(file.Items, want) {
		t.Fatalf("items = %+v, want %+v", file.Items, want)
	}
}

func TestParseTodoFileWithoutCheckboxesListsSections(t *testing.T) {
	file, _ := parseTodoFile("TODO.md", "# TODO\n## Contract fixtures — OPEN\n### Complete\n### Still open\n## Open source licence\n## ✅ Shipped\n## Not implemented\n")
	if file.Open != 0 || file.Done != 0 {
		t.Fatalf("prose must not produce counts: %+v", file)
	}
	states := make([]string, 0, len(file.Sections))
	for _, section := range file.Sections {
		states = append(states, section.State)
	}
	if want := []string{"open", "done", "open", "", "done", "open"}; !slices.Equal(states, want) {
		t.Fatalf("states = %q, want %q (%+v)", states, want, file.Sections)
	}
}

func TestCollectTodosStaysInsideTheRepository(t *testing.T) {
	outside := t.TempDir()
	writeReportFile(t, outside, "secret.todo.md", "- [ ] secret\n")
	dir := filepath.Join(t.TempDir(), "repo")
	createGitRepository(t, dir)
	writeReportFile(t, dir, ".gitignore", "ignored.todo.md\n")
	writeReportFile(t, dir, "ignored.todo.md", "- [ ] ignored\n")
	writeReportFile(t, dir, "TODO.md", "- [ ] tracked\n- [x] done\n")
	writeReportFile(t, dir, "deleted.todo.md", "- [ ] deleted\n")
	writeReportFile(t, dir, "main.go", "// TODO: code\n// NOTE: info\n")
	writeReportFile(t, dir, "vendor/dep.go", "// TODO: not ours\n")
	writeReportFile(t, dir, "app.min.js", "// TODO: minified\n")
	writeReportFile(t, dir, "blob.go", "// TODO: binary\x00\n")
	writeReportFile(t, dir, "big.go", "// TODO: big\n"+strings.Repeat("x", maxTodoSourceBytes))
	if err := os.Symlink(filepath.Join(outside, "secret.todo.md"), filepath.Join(dir, "link.todo.md")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-qm", "init")
	if err := os.Remove(filepath.Join(dir, "deleted.todo.md")); err != nil {
		t.Fatal(err)
	}
	writeReportFile(t, dir, "new.todo.md", "- [ ] untracked\n")
	before := runGit(t, dir, "status", "--porcelain")

	info := collectTodos(t.Context(), dir)
	paths := make([]string, 0, len(info.Files))
	for _, file := range info.Files {
		paths = append(paths, file.Path)
	}
	if want := []string{"TODO.md", "new.todo.md"}; !slices.Equal(paths, want) {
		t.Errorf("files = %q, want %q", paths, want)
	}
	if info.Error != "" || info.Open != 2 || info.Done != 1 || info.FileCount != 2 {
		t.Errorf("info = %+v", info)
	}
	if len(info.Markers) != 2 || info.openMarkers() != 1 || info.MarkerCounts["note"] != 1 {
		t.Errorf("markers = %+v counts = %v", info.Markers, info.MarkerCounts)
	}
	if after := runGit(t, dir, "status", "--porcelain"); after != before {
		t.Errorf("scan changed the repository: %q -> %q", before, after)
	}
}

func TestCollectTodosOutsideGitReportsError(t *testing.T) {
	if info := collectTodos(t.Context(), t.TempDir()); info.Error == "" || info.Files == nil {
		t.Fatalf("info = %+v, want an error and non-nil lists", info)
	}
}

func TestCollectSummarizesTodosWithoutAddingProblems(t *testing.T) {
	base := t.TempDir()
	createGitRepository(t, filepath.Join(base, "one"))
	writeReportFile(t, base, "one/.engineering-memory.yml", "x: 1\n")
	writeReportFile(t, base, "repos.yml", "repos:\n  one:\n    path: one\n")
	cfg := config.ReportConfig{RegistryPath: filepath.Join(base, "repos.yml")}
	clean, err := Collect(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	writeReportFile(t, base, "one/TODO.md", "- [ ] a\n- [ ] b\n")
	writeReportFile(t, base, "one/a.go", "// FIXME: c\n// NOTE: d\n")
	snapshot, err := Collect(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if s := snapshot.Summary; s.TodoFiles != 1 || s.TodoOpen != 2 || s.TodoMarkers != 1 {
		t.Errorf("summary = %+v", s)
	}
	if snapshot.Summary.Problems != clean.Summary.Problems {
		t.Errorf("todos changed the findings count: %d -> %d", clean.Summary.Problems, snapshot.Summary.Problems)
	}
}
