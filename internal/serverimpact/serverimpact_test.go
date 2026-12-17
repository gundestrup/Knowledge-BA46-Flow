package serverimpact

import (
	"strings"
	"testing"
)

const base = "---\ntitle: Note\ntags: [a, b]\nstatus: draft\n---\n# Note\n\nBody text.\n"

func TestClassify(t *testing.T) {
	cases := []struct {
		name  string
		after string
		want  string
	}{
		{"identical", base, Free},
		{"document_id stamp", strings.Replace(base, "title: Note", "document_id: 0b7e2a9c\ntitle: Note", 1), Free},
		{"summary string", strings.Replace(base, "title: Note", "title: Note\nsummary: Short.", 1), Free},
		{"related graph list", strings.Replace(base, "status: draft", "status: draft\nrelated: [other.md]", 1), Free},
		{"nested kbm map", strings.Replace(base, "status: draft", "status: draft\nkbm:\n  freshness:\n    checked: 2026-12-17", 1), Free},
		{"custom string key", strings.Replace(base, "status: draft", "status: draft\nowner: team", 1), Free},
		{"key reorder only", "---\nstatus: draft\ntags: [a, b]\ntitle: Note\n---\n# Note\n\nBody text.\n", Free},
		{"title change", strings.Replace(base, "title: Note", "title: Renamed", 1), Reembed},
		{"tag added", strings.Replace(base, "[a, b]", "[a, b, c]", 1), Reembed},
		{"tag order", strings.Replace(base, "[a, b]", "[b, a]", 1), Reembed},
		{"lifecycle status", strings.Replace(base, "status: draft", "status: approved", 1), Reembed},
		{"contradicted_by", strings.Replace(base, "status: draft", "status: draft\ncontradicted_by: [x.md]", 1), Reembed},
		{"kb_policy", strings.Replace(base, "status: draft", "status: draft\nkb_policy:\n  no_llm_context: true", 1), Reembed},
		{"body edit", strings.Replace(base, "Body text.", "Body text, expanded.", 1), Reembed},
		{"malformed after", "---\ntitle: bad: value: here\n---\n# Note\n", Reembed},
	}
	for _, tc := range cases {
		if got := Classify(base, tc.after); got != tc.want {
			t.Errorf("%s: Classify = %s, want %s", tc.name, got, tc.want)
		}
	}
}

func TestClassifyMalformedBeforeFailsClosed(t *testing.T) {
	if got := Classify("---\ntitle: bad: value: here\n---\nx\n", base); got != Reembed {
		t.Fatalf("malformed source must report a re-embed, got %s", got)
	}
}

func TestNoFrontmatterBodyOnly(t *testing.T) {
	if got := Classify("# A\n\nText.\n", "# A\n\nText.\n\nMore.\n"); got != Reembed {
		t.Fatalf("body change without frontmatter = %s", got)
	}
}
