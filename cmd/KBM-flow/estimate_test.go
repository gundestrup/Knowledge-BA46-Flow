package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"knowledge-ba46-flow/internal/analyzer"
	"knowledge-ba46-flow/internal/database"
)

func TestPrintAnalyzeEstimateNamesEachDependent(t *testing.T) {
	var out bytes.Buffer
	printAnalyzeEstimate(&out, analyzer.Estimate{
		Pending: 2, Dependents: 1, Total: 3, SemanticChanges: 2,
		DependentReasons: map[string]int{"new inbound reference": 1},
		DependentDetails: []analyzer.DependentExplanation{{
			Path: "a.md", Cause: "new inbound reference", Detail: "new inbound reference",
			EvidenceVersion: 3, Also: []string{"embedding neighbor changed: b.md"},
			Triggers: []analyzer.DependentTrigger{{
				Detail: "embedding neighbor changed: b.md", Rank: 2, Cosine: 0.82,
			}},
		}},
	})
	text := out.String()
	for _, want := range []string{"2 queued directly", "+1 unchanged", "-> 3 total", "1 new inbound reference",
		"a.md: new inbound reference [evidence v3]", "(also: embedding neighbor changed: b.md)",
		"scores: embedding neighbor changed: b.md rank #2, cosine 0.82", "No analysis, generation or embedding was run"} {
		if !strings.Contains(text, want) {
			t.Errorf("output missing %q:\n%s", want, text)
		}
	}
}

func TestTriggerScoreText(t *testing.T) {
	cases := []struct {
		name    string
		trigger analyzer.DependentTrigger
		want    string
	}{
		{"detail only", analyzer.DependentTrigger{Detail: "embedding neighbor changed: b.md"}, "embedding neighbor changed: b.md"},
		{"all scores", analyzer.DependentTrigger{Detail: "entity source changed: a.md", Rank: 1, Mentions: 2, Cosine: 0.5, Overlap: 0.25}, "entity source changed: a.md rank #1, 2 mentions, cosine 0.50, overlap 0.25"},
		{"cosine only", analyzer.DependentTrigger{Detail: "embedding neighbor changed: b.md", Cosine: 0.9}, "embedding neighbor changed: b.md cosine 0.90"},
	}
	for _, tc := range cases {
		if got := triggerScoreText(tc.trigger); got != tc.want {
			t.Errorf("%s: triggerScoreText() = %q, want %q", tc.name, got, tc.want)
		}
	}
}

// analyze --dry-run is a pure preview: it prints the queue, claims no job and
// leaves the document table as the last scan left it.
func TestAnalyzeDryRunIsReadOnly(t *testing.T) {
	dir := t.TempDir()
	repo := filepath.Join(dir, "repo")
	if err := os.MkdirAll(repo, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "a.md"), []byte("# A\n\nBody text.\n"), 0644); err != nil {
		t.Fatal(err)
	}
	configPath := writeCLIConfig(t, dir, nil)
	if err := runCLI("scan", "--config", configPath); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	cmd := rootCmd()
	cmd.SetOut(&out)
	cmd.SetArgs([]string{"analyze", "--dry-run", "--config", configPath})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "analyze: 1 queued directly") || strings.Contains(out.String(), "[1/1]") {
		t.Fatalf("unexpected dry-run output:\n%s", out.String())
	}
	db, err := database.Open(t.Context(), filepath.Join(dir, "data", "knowledge.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	jobs, err := db.JobsForOps(t.Context(), 10, "analyze")
	if err != nil {
		t.Fatal(err)
	}
	if len(jobs) != 0 {
		t.Fatalf("dry-run must not claim a job: %+v", jobs)
	}
}

func TestPrintAnalyzeEstimateOmitsUnknownEvidenceVersion(t *testing.T) {
	var out bytes.Buffer
	printAnalyzeEstimate(&out, analyzer.Estimate{
		Dependents: 1, Total: 1,
		DependentDetails: []analyzer.DependentExplanation{{Path: "legacy.md", Cause: "c", Detail: "inbound graph edges changed"}},
	})
	if strings.Contains(out.String(), "evidence v") {
		t.Fatalf("version 0 must not be printed as a real version:\n%s", out.String())
	}
	if !strings.Contains(out.String(), "legacy.md: inbound graph edges changed") {
		t.Fatalf("missing dependent line:\n%s", out.String())
	}
}
