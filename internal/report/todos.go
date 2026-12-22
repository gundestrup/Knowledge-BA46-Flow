package report

import (
	"context"
	"io"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"knowledge-ba46-flow/internal/markdown"
)

// Limits keep one unusual repository from bloating the stored snapshot. Counts
// stay exact past them; only the listed entries stop.
const (
	maxTodoSourceBytes   = 512 * 1024
	maxTodoFileBytes     = 2 * 1024 * 1024
	maxTodoFilesListed   = 50
	maxTodoItemsPerFile  = 100
	maxTodoMarkersListed = 200
	maxTodoTextRunes     = 200
)

// TodoInfo is the open work written down inside one repository: todo files and
// tagged source comments. It is nil on snapshots collected before the scan
// existed, so "not scanned" stays distinct from "nothing found".
type TodoInfo struct {
	Files        []TodoFile     `json:"files"`
	Markers      []TodoMarker   `json:"markers"`
	MarkerCounts map[string]int `json:"marker_counts"`
	FileCount    int            `json:"file_count"`
	Open         int            `json:"open"`
	Done         int            `json:"done"`
	Truncated    bool           `json:"truncated,omitempty"`
	Error        string         `json:"error,omitempty"`
}

// TodoFile is one todo Markdown file. Items are its unchecked task-list
// entries; a file without any task list reports its Sections instead, because
// inventing an open count from prose would be a guess.
type TodoFile struct {
	Path     string        `json:"path"`
	Open     int           `json:"open"`
	Done     int           `json:"done"`
	Items    []TodoItem    `json:"items,omitempty"`
	Sections []TodoSection `json:"sections,omitempty"`
}

type TodoItem struct {
	Line    int    `json:"line"`
	Text    string `json:"text"`
	Section string `json:"section,omitempty"`
}

// TodoSection is a heading; State is "open", "done", or empty when the heading
// does not say.
type TodoSection struct {
	Line  int    `json:"line"`
	Text  string `json:"text"`
	State string `json:"state,omitempty"`
}

type TodoMarker struct {
	Kind string `json:"kind"`
	Path string `json:"path"`
	Line int    `json:"line"`
	Text string `json:"text,omitempty"`
}

// openWorkKinds are the markers that describe work to do. The remaining kinds
// (note, warning) are information for the reader of the code.
var openWorkKinds = []string{"todo", "fixme", "hack", "bug"}

func isOpenWork(kind string) bool { return slices.Contains(openWorkKinds, kind) }

// openMarkers counts the markers that describe work to do.
func (t *TodoInfo) openMarkers() int {
	total := 0
	for _, kind := range openWorkKinds {
		total += t.MarkerCounts[kind]
	}
	return total
}

// Comment leaders per language family. A leader must not follow a quote or a
// colon, which keeps string literals and URLs (https://…) out.
const (
	slashComment = `(?:^|[^:"'` + "`" + `\\])(?://+|/\*+)|^\s*\*`
	hashComment  = `(?:^|\s)#+`
	dashComment  = `(?:^|\s)--+`
	htmlComment  = `<!--|<%#|\{#|\{%-?\s*comment\s*-?%\}`
)

// markerPattern accepts three spellings after a comment leader: "@todo" and
// "todo:" / "todo(name)" / "todo[x]" in any case, and a bare word only in
// capitals. "note that …" in running prose is therefore not a marker.
func markerPattern(leader string) *regexp.Regexp {
	const words = `todo|fixme|hack|note|warning|bugs?`
	return regexp.MustCompile(`(?:` + leader + `)[\s*!/-]*(?:` +
		`@(?i:(` + words + `))\b|` +
		`(?i:(` + words + `))[:(\[]|` +
		`(` + strings.ToUpper(strings.ReplaceAll(words, "?", "")) + `|BUG)\b)`)
}

var (
	slashMarkers  = markerPattern(slashComment)
	hashMarkers   = markerPattern(hashComment)
	dashMarkers   = markerPattern(dashComment + `|/\*+`)
	markupMarkers = markerPattern(htmlComment + `|` + slashComment)
	mixedMarkers  = markerPattern(slashComment + `|` + hashComment)

	markersByExtension = map[string]*regexp.Regexp{}
	markersByName      = map[string]*regexp.Regexp{
		"dockerfile": hashMarkers, "makefile": hashMarkers, "gemfile": hashMarkers,
		"rakefile": hashMarkers, "procfile": hashMarkers,
	}

	taskItem    = regexp.MustCompile(`^\s*(?:[-*+]|\d+[.)])\s+\[([ xX])\]\s+(.*\S)`)
	atxHeading  = regexp.MustCompile(`^ {0,3}(#{1,6})\s+(.*?)\s*#*\s*$`)
	headingOpen = regexp.MustCompile(`(?i)(?:^|[—–:(\[-]\s*)(?:still open|open|pending|remaining|not (?:done|started|implemented))\W*$`)
	headingDone = regexp.MustCompile(`(?i)(?:^|[—–:(\[-]\s*)(?:done|completed?|implemented|closed)\W*$`)

	// commentTail strips a closing delimiter from a one-line comment.
	commentTail = regexp.MustCompile(`\s*(?:\*+/|--!?>|%>|#\})\s*$`)
)

func init() {
	for pattern, extensions := range map[*regexp.Regexp]string{
		slashMarkers:  "go js mjs cjs jsx ts tsx java kt kts swift rs c h cc cpp hpp m cs dart scala scss sass less css",
		hashMarkers:   "rb rake gemspec py sh bash zsh fish pl r ex exs yml yaml toml ps1 cr",
		dashMarkers:   "sql lua hs",
		markupMarkers: "html htm vue svelte erb liquid xml",
		mixedMarkers:  "php tf hcl",
	} {
		for _, extension := range strings.Fields(extensions) {
			markersByExtension["."+extension] = pattern
		}
	}
}

// generatedDirs hold third-party or build output that is not the repository's
// own work even when it is committed.
var generatedDirs = []string{"vendor", "node_modules", "third_party", "dist", "build", "coverage", "tmp", "log", "pods"}

// collectTodos reads todo files and tagged comments from the files Git tracks,
// plus new files it does not ignore. It never writes, and reads through an
// os.Root so a symlink cannot lead outside the repository.
func collectTodos(ctx context.Context, dir string) *TodoInfo {
	info := &TodoInfo{Files: []TodoFile{}, Markers: []TodoMarker{}, MarkerCounts: map[string]int{}}
	listing, err := git(ctx, dir, "ls-files", "-z", "--cached", "--others", "--exclude-standard")
	if err != nil {
		info.Error = "could not list files"
		return info
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		info.Error = "could not open repository"
		return info
	}
	defer root.Close()

	files := strings.Split(listing, "\x00")
	slices.Sort(files)
	for _, name := range slices.Compact(files) {
		if ctx.Err() != nil {
			return info
		}
		if name == "" || isGenerated(name) {
			continue
		}
		if isTodoFile(name) {
			if content, ok := readTodoSource(root, name, maxTodoFileBytes); ok {
				info.addFile(parseTodoFile(name, content))
			}
			continue
		}
		if pattern := markerPatternFor(name); pattern != nil {
			if content, ok := readTodoSource(root, name, maxTodoSourceBytes); ok {
				info.addMarkers(name, content, pattern)
			}
		}
	}
	return info
}

// isTodoFile matches Markdown files with "todo" as a dot-separated part of
// their name: TODO.md, README.todo.md, plan.todo.api.md.
func isTodoFile(name string) bool {
	parts := strings.Split(strings.ToLower(path.Base(name)), ".")
	last := len(parts) - 1
	if parts[last] != "md" && parts[last] != "markdown" {
		return false
	}
	return slices.Contains(parts[:last], "todo") || slices.Contains(parts[:last], "todos")
}

func isGenerated(name string) bool {
	lower := strings.ToLower(name)
	if strings.Contains(path.Base(lower), ".min.") {
		return true
	}
	for part := range strings.SplitSeq(path.Dir(lower), "/") {
		if slices.Contains(generatedDirs, part) {
			return true
		}
	}
	return false
}

func markerPatternFor(name string) *regexp.Regexp {
	base := strings.ToLower(path.Base(name))
	if pattern := markersByName[base]; pattern != nil {
		return pattern
	}
	return markersByExtension[path.Ext(base)]
}

// readTodoSource returns a regular text file of at most limit bytes. Symlinks,
// submodules, deleted, oversized and binary files are skipped.
func readTodoSource(root *os.Root, name string, limit int64) (string, bool) {
	stat, err := root.Lstat(name)
	if err != nil || !stat.Mode().IsRegular() || stat.Size() > limit {
		return "", false
	}
	file, err := root.Open(name)
	if err != nil {
		return "", false
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, limit))
	if err != nil || slices.Contains(raw, 0) {
		return "", false
	}
	return strings.ToValidUTF8(string(raw), "\uFFFD"), true
}

func (t *TodoInfo) addFile(file TodoFile, truncated bool) {
	t.FileCount++
	t.Open += file.Open
	t.Done += file.Done
	if len(t.Files) >= maxTodoFilesListed {
		t.Truncated = true
		return
	}
	t.Truncated = t.Truncated || truncated
	t.Files = append(t.Files, file)
}

// parseTodoFile reads task-list entries and headings outside code blocks. It
// reports whether the listed entries were cut short.
func parseTodoFile(name, content string) (TodoFile, bool) {
	file := TodoFile{Path: name}
	truncated := false
	section := ""
	var sections []TodoSection
	for _, line := range markdown.ProseLines(content) {
		if match := atxHeading.FindStringSubmatch(line.Text); match != nil {
			section = clipTodoText(match[2])
			// The top-level title names the file, not a piece of work.
			if len(match[1]) == 1 || section == "" {
				continue
			}
			sections = append(sections, TodoSection{Line: line.Number, Text: section, State: headingState(section)})
			continue
		}
		match := taskItem.FindStringSubmatch(line.Text)
		if match == nil {
			continue
		}
		if match[1] != " " {
			file.Done++
			continue
		}
		file.Open++
		if len(file.Items) >= maxTodoItemsPerFile {
			truncated = true
			continue
		}
		file.Items = append(file.Items, TodoItem{Line: line.Number, Text: clipTodoText(match[2]), Section: section})
	}
	if file.Open+file.Done == 0 {
		if len(sections) > maxTodoItemsPerFile {
			sections, truncated = sections[:maxTodoItemsPerFile], true
		}
		file.Sections = sections
	}
	return file, truncated
}

func headingState(heading string) string {
	switch {
	case headingOpen.MatchString(heading):
		return "open"
	case headingDone.MatchString(heading), strings.Contains(heading, "✅"):
		return "done"
	}
	return ""
}

func (t *TodoInfo) addMarkers(name, content string, pattern *regexp.Regexp) {
	number := 0
	// Each group has its own cap, so many notes cannot crowd out open work.
	listed := map[bool]int{}
	for _, marker := range t.Markers {
		listed[isOpenWork(marker.Kind)]++
	}
	for line := range strings.Lines(content) {
		number++
		match := pattern.FindStringSubmatchIndex(line)
		if match == nil {
			continue
		}
		kind := ""
		for group := 2; group < len(match); group += 2 {
			if match[group] >= 0 {
				kind = strings.ToLower(line[match[group]:match[group+1]])
				// Keep the "(name)" or "[ref]" that follows the word.
				match[1] = match[group+1]
				break
			}
		}
		if kind == "bugs" {
			kind = "bug"
		}
		t.MarkerCounts[kind]++
		if listed[isOpenWork(kind)] >= maxTodoMarkersListed {
			t.Truncated = true
			continue
		}
		listed[isOpenWork(kind)]++
		text := commentTail.ReplaceAllString(strings.TrimSpace(line[match[1]:]), "")
		t.Markers = append(t.Markers, TodoMarker{
			Kind: kind, Path: name, Line: number,
			Text: clipTodoText(strings.TrimLeft(text, ": -")),
		})
	}
}

// clipTodoText shortens text to maxTodoTextRunes and drops control characters.
func clipTodoText(text string) string {
	text = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, strings.TrimSpace(text))
	if utf8.RuneCountInString(text) <= maxTodoTextRunes {
		return text
	}
	return strings.TrimSpace(string([]rune(text)[:maxTodoTextRunes])) + "…"
}
