package links

import (
	"sort"
	"strings"

	"knowledge-ba46-flow/internal/markdown"
)

// SemanticBody replaces relative Markdown links with their visible label.
// Link destinations are navigation metadata; labels and surrounding prose
// remain part of the document's semantic content. Code blocks and inline code
// spans stay byte-for-byte because Goldmark only reports real inline links.
func SemanticBody(body string) string {
	spans := markdown.InlineLinkSpans(body)
	type splice struct {
		start, end int
		label      string
	}
	var edits []splice
	for _, span := range spans {
		if span.Destination == "" || !isRelativeTarget(span.Destination) {
			continue
		}
		edits = append(edits, splice{
			start: span.Start,
			end:   span.End,
			label: body[span.LabelStart:span.LabelEnd],
		})
	}
	if len(edits) == 0 {
		return body
	}
	sort.SliceStable(edits, func(i, j int) bool { return edits[i].start > edits[j].start })
	for _, edit := range edits {
		body = body[:edit.start] + edit.label + body[edit.end:]
	}
	return body
}

func isRelativeTarget(target string) bool {
	return target == "" || (!strings.Contains(target, "://") &&
		!strings.HasPrefix(target, "mailto:") && !strings.HasPrefix(target, "/"))
}
