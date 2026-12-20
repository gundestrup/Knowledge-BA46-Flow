// Package links extracts link targets from document bodies for the link
// checks: internal markdown targets for the mandatory local check and
// external http(s) URLs for the opt-in check-links operation. Extraction uses
// the CommonMark AST via internal/markdown so fenced/indented code blocks and
// inline code spans are never mistaken for references.
package links

import (
	"net/url"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"knowledge-ba46-flow/internal/markdown"
	"knowledge-ba46-flow/internal/paths"
)

// bareURL finds http(s) URLs in prose text that are not Markdown link
// destinations.
var bareURL = regexp.MustCompile(`https?://[^\s<>"'\)\]]+`)

// InternalTargets returns repository-referenced markdown link targets: paths
// that are not external URLs, anchors, mailto or absolute paths. Duplicates
// are removed; order is first-appearance.
func InternalTargets(body string) []string {
	var out []string
	seen := map[string]bool{}
	for _, link := range markdown.Links(body) {
		target := strings.TrimSpace(link.Destination)
		if target == "" || strings.HasPrefix(target, "#") ||
			strings.Contains(target, "://") || strings.HasPrefix(target, "mailto:") ||
			strings.HasPrefix(target, "/") {
			continue
		}
		if !seen[target] {
			seen[target] = true
			out = append(out, target)
		}
	}
	return out
}

// ExternalURLs returns deduplicated http(s) URLs from link targets and bare
// text. Trailing punctuation that is almost never part of a URL is trimmed.
func ExternalURLs(body string) []string {
	var out []string
	seen := map[string]bool{}
	add := func(raw string) {
		u := strings.TrimRight(raw, ".,;:!?'\"")
		if u == "" || seen[u] {
			return
		}
		seen[u] = true
		out = append(out, u)
	}
	for _, link := range markdown.Links(body) {
		if strings.HasPrefix(link.Destination, "http://") || strings.HasPrefix(link.Destination, "https://") {
			add(link.Destination)
		}
	}
	for _, segment := range markdown.TextSegments(body) {
		for _, u := range bareURL.FindAllString(segment, -1) {
			add(u)
		}
	}
	for _, u := range markdown.AutoLinkURLs(body) {
		add(u)
	}
	return out
}

// InternalCandidates returns the repository-relative paths a link target
// could mean, in preference order: relative to the linking document's
// directory first, then repository-root relative. Fragile/empty inputs
// return nil. Fragments and query strings are stripped — link targets name
// files, not sections.
func InternalCandidates(docPath, target string) []string {
	t := strings.SplitN(strings.SplitN(target, "#", 2)[0], "?", 2)[0]
	t = strings.TrimSpace(t)
	if t == "" {
		return nil
	}
	if decoded, err := url.PathUnescape(t); err == nil {
		t = decoded
	}
	out := []string{}
	if dir := path.Dir(docPath); dir != "." {
		out = append(out, path.Join(dir, t))
	}
	out = append(out, path.Clean(t))
	return out
}

// IsDocumentTarget reports whether a link target names a markdown document —
// those resolve against the scanned document set; other relative targets are
// checked for plain file existence instead.
func IsDocumentTarget(target string) bool {
	ext := strings.ToLower(path.Ext(strings.SplitN(target, "#", 2)[0]))
	return ext == ".md" || ext == ".markdown"
}

// Retarget rewrites markdown link destinations whose target resolves to a
// path that no longer exists but whose document moved — retarget maps a
// resolved old path to its new live path. The replacement destination is the
// new document-relative path, with the original #fragment or ?query preserved.
// A currently resolving link is never rewritten, even if an old rename shares
// one of its fallback candidates. Code blocks and inline code spans are left
// untouched because Goldmark only reports real inline links. Returns the
// (possibly unchanged) body.
func Retarget(docPath, body string, retarget func(oldPath string) (string, bool), exists func(string) bool) string {
	spans := markdown.InlineLinkSpans(body)
	type splice struct {
		start, end int
		repl       string
	}
	var splices []splice
	for _, span := range spans {
		target := strings.TrimSpace(span.Destination)
		if target == "" || strings.HasPrefix(target, "#") ||
			strings.Contains(target, "://") || strings.HasPrefix(target, "mailto:") ||
			strings.HasPrefix(target, "/") {
			continue
		}
		// Fragments and queries ride along to the new location.
		stem := strings.SplitN(strings.SplitN(target, "#", 2)[0], "?", 2)[0]
		suffix := target[len(stem):]
		candidates := InternalCandidates(docPath, target)
		live := false
		for _, candidate := range candidates {
			if exists(candidate) {
				live = true
				break
			}
		}
		if live {
			continue
		}
		for _, candidate := range candidates {
			next, ok := retarget(candidate)
			if !ok || next == candidate || !exists(next) {
				continue
			}
			local, err := paths.CleanRelative(next)
			if err != nil {
				continue
			}
			relative, err := filepath.Rel(filepath.FromSlash(path.Dir(docPath)), local)
			if err != nil {
				continue
			}
			destination := (&url.URL{Path: filepath.ToSlash(relative)}).EscapedPath()
			splices = append(splices, splice{span.DestinationStart, span.DestinationEnd, destination + suffix})
			break
		}
	}
	if len(splices) == 0 {
		return body
	}
	sort.SliceStable(splices, func(i, j int) bool { return splices[i].start > splices[j].start })
	for _, s := range splices {
		body = body[:s.start] + s.repl + body[s.end:]
	}
	return body
}
