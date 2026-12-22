package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"knowledge-ba46-flow/internal/database"
	"knowledge-ba46-flow/internal/review"
)

// maintenanceFixture is a repository with one note and one pending proposal.
func maintenanceFixture(t *testing.T) (configPath, note, databasePath string) {
	t.Helper()
	dir := t.TempDir()
	repo := filepath.Join(dir, "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	configPath = writeCLIConfig(t, dir, nil)
	databasePath = filepath.Join(dir, "data", "knowledge.db")
	seedDocument(t, repo, databasePath, "guide.md", "# Guide\n", database.Suggestion{
		Action: "expand", ProposedContent: "---\ntitle: Guide\n---\n# Guide\n",
	})
	return configPath, filepath.Join(repo, "guide.md"), databasePath
}

// runJSON runs a command and decodes the JSON it prints.
func runJSON[T any](t *testing.T, args ...string) T {
	t.Helper()
	var out bytes.Buffer
	cmd := rootCmd()
	cmd.SetOut(&out)
	cmd.SetArgs(args)
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	var result T
	if err := json.Unmarshal(out.Bytes(), &result); err != nil {
		t.Fatalf("%v: %v\n%s", args, err, out.String())
	}
	return result
}

func activeSuggestions(t *testing.T, databasePath string) []database.Suggestion {
	t.Helper()
	db, err := database.Open(t.Context(), databasePath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	active, err := db.ActiveSuggestions(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return active
}

func TestReconcileCommandPreviewsThenRetiresOnConfirm(t *testing.T) {
	configPath, note, databasePath := maintenanceFixture(t)
	edited := []byte("# Guide\n\nEdited by hand.\n")
	if err := os.WriteFile(note, edited, 0o600); err != nil {
		t.Fatal(err)
	}

	plan := runJSON[review.Reconciliation](t, "reconcile", "--config", configPath)
	if plan.RetireCount != 1 || plan.Token == "" || plan.Retired != 0 {
		t.Fatalf("preview=%+v", plan)
	}
	if err := runCLI("reconcile", "--confirm", "not-the-token", "--config", configPath); err == nil {
		t.Fatal("an unknown token was accepted")
	}
	if active := activeSuggestions(t, databasePath); len(active) != 1 {
		t.Fatalf("preview or a wrong token changed the queue: %+v", active)
	}

	done := runJSON[review.Reconciliation](t, "reconcile", "--confirm", plan.Token, "--config", configPath)
	if done.Retired != 1 || len(activeSuggestions(t, databasePath)) != 0 {
		t.Fatalf("confirm=%+v", done)
	}
	if got, err := os.ReadFile(note); err != nil || !bytes.Equal(got, edited) {
		t.Fatalf("reconcile changed the note: %q %v", got, err)
	}
}

func TestIdentifyCommandPreparesOnlyOnRequest(t *testing.T) {
	configPath, note, databasePath := maintenanceFixture(t)
	other := filepath.Join(filepath.Dir(note), "other.md")
	content := "# Other\n"
	seedDocument(t, filepath.Dir(note), databasePath, "other.md", content, database.Suggestion{
		Action: "expand", ProposedContent: "---\ntitle: Other\n---\n# Other\n",
	})
	// An active proposal blocks initialization, so clear this note's queue.
	for _, s := range activeSuggestions(t, databasePath) {
		if s.DocumentPath == "other.md" {
			if err := runCLI("reject", strconv.FormatInt(s.ID, 10), "--config", configPath); err != nil {
				t.Fatal(err)
			}
		}
	}

	preview := runJSON[review.IdentityPlan](t, "identify", "--config", configPath)
	if len(preview.Items) != 2 || preview.Prepared != 0 || len(activeSuggestions(t, databasePath)) != 1 {
		t.Fatalf("preview=%+v", preview)
	}
	plan := runJSON[review.IdentityPlan](t, "identify", "--prepare", "--note", "other.md", "--config", configPath)
	if len(plan.Items) != 1 || plan.Prepared != 1 {
		t.Fatalf("plan=%+v", plan)
	}
	if active := activeSuggestions(t, databasePath); len(active) != 2 || !strings.Contains(active[0].Origin+active[1].Origin, "identity") {
		t.Fatalf("active=%+v", active)
	}
	if got, err := os.ReadFile(other); err != nil || string(got) != content {
		t.Fatalf("identify changed the note: %q %v", got, err)
	}
	if err := runCLI("identify", "--note", "missing.md", "--config", configPath); err == nil {
		t.Fatal("an unscanned note was accepted")
	}
}

func TestRestampEvidenceCommandFillsMissingEvidence(t *testing.T) {
	configPath, _, databasePath := maintenanceFixture(t)
	evidence := func() (value string) {
		t.Helper()
		db, err := database.Open(t.Context(), databasePath)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		if err := db.QueryRowContext(t.Context(), `SELECT analysis_evidence_json FROM documents WHERE path='guide.md'`).Scan(&value); err != nil {
			t.Fatal(err)
		}
		return value
	}
	if got := evidence(); got != "" {
		t.Fatalf("fixture already has evidence: %s", got)
	}
	if err := runCLI("restamp-evidence", "--config", configPath); err != nil {
		t.Fatal(err)
	}
	if got := evidence(); !strings.Contains(got, `"v":`) {
		t.Fatalf("evidence was not recorded: %q", got)
	}
}
