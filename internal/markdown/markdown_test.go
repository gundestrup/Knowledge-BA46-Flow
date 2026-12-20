package markdown

import (
	"slices"
	"testing"
)

func TestProseLinesSkipFencedAndIndentedCode(t *testing.T) {
	body := "# Heading\n\nkeep prose\n\n```md\nfenced skip\n```\n\n    indented skip\n    still indented\n\nafter code\n"
	lines := ProseLines(body)
	var texts []string
	for _, line := range lines {
		texts = append(texts, line.Text)
	}
	if !slices.Contains(texts, "keep prose") || !slices.Contains(texts, "after code") || !slices.Contains(texts, "# Heading") {
		t.Fatalf("prose lines missing real content: %#v", lines)
	}
	for _, line := range lines {
		if line.Text == "fenced skip" || line.Text == "    indented skip" || line.Text == "```md" {
			t.Fatalf("code line leaked into prose: %#v", lines)
		}
	}
}

func TestLinksHandleCommonMarkEdgeCases(t *testing.T) {
	body := "[a [nested] label](nested.md) and [ref][r].\n\n" +
		"````md\n```go\n[inside](inside.md)\n```\n````\n\n" +
		"    [indented](indented.md)\n\n" +
		"``[multi](multi.md)`` is code.\n\n" +
		"[r]: ref.md\n"
	var destinations []string
	for _, link := range Links(body) {
		destinations = append(destinations, link.Destination)
	}
	if !slices.Contains(destinations, "nested.md") || !slices.Contains(destinations, "ref.md") {
		t.Fatalf("links missed nested/reference targets: %v", destinations)
	}
	for _, blocked := range []string{"inside.md", "indented.md", "multi.md"} {
		if slices.Contains(destinations, blocked) {
			t.Fatalf("code target %q leaked into links: %v", blocked, destinations)
		}
	}
}
