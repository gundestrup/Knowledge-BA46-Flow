package main

// The Knowledge Base MCP Server release KBM-flow is aligned with is stated in
// four places: the compose build context, the README, docs/INSTALLATION.md and
// docs/MCP_SERVER.md. They must name the same tag, and the compose file must
// build from the repository that publishes release tags (the gundestrup fork
// carries none, so a fork ref cannot resolve).

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestMCPServerPinAgreesAcrossDocs(t *testing.T) {
	read := func(name string) string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join("..", "..", name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		return string(data)
	}
	compose := read("docker-compose.yml")
	m := regexp.MustCompile(`context:\s*https://github\.com/([\w.-]+/[\w.-]+?)\.git#([0-9a-f]{40})\b`).FindStringSubmatch(compose)
	if m == nil {
		t.Fatal("docker-compose.yml mcp-server build.context must be a git URL pinned to a full 40-character commit id (a tag can be moved)")
	}
	repo, commit := m[1], m[2]
	// The comment names the aligned tag and its short commit; the pinned
	// commit must be that release.
	rel := regexp.MustCompile(`Aligned release: (v\d+\.\d+\.\d+) \(([0-9a-f]{7}),`).FindStringSubmatch(compose)
	if rel == nil {
		t.Fatal("docker-compose.yml must state `Aligned release: vX.Y.Z (<short commit>, date)` above the build context")
	}
	tag := rel[1]
	if !strings.HasPrefix(commit, rel[2]) {
		t.Fatalf("compose pins commit %s but its comment says %s is the %s commit", commit, rel[2], tag)
	}
	if repo != "jeanibarz/knowledge-base-mcp-server" {
		t.Fatalf("compose builds from %s; only the upstream repository publishes release tags", repo)
	}
	for _, name := range []string{"README.md", "docs/INSTALLATION.md", "docs/MCP_SERVER.md"} {
		if !strings.Contains(read(name), tag) {
			t.Errorf("%s does not mention the pinned MCP server tag %s", name, tag)
		}
		for _, stale := range regexp.MustCompile(`v\d+\.\d+\.\d+`).FindAllString(mcpPinContext(read(name)), -1) {
			if stale != tag {
				t.Errorf("%s names MCP server tag %s but compose pins %s", name, stale, tag)
			}
		}
	}
}

// mcpPinContext keeps only the lines that talk about the MCP server's built
// tag, so unrelated version strings (KBM-flow's own, Go's) are not compared.
func mcpPinContext(doc string) string {
	var keep []string
	for _, line := range strings.Split(doc, "\n") {
		if strings.Contains(line, "tag") && strings.Contains(line, "mcp-server") ||
			strings.Contains(line, "Server release") || strings.Contains(line, "built from the") {
			keep = append(keep, line)
		}
	}
	return strings.Join(keep, "\n")
}
