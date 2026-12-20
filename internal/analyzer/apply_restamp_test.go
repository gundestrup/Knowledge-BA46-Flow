package analyzer

import (
	"strings"
	"testing"

	"knowledge-ba46-flow/internal/database"
	"knowledge-ba46-flow/internal/frontmatter"
	"knowledge-ba46-flow/internal/review"
	"knowledge-ba46-flow/internal/scanner"
)

func TestApplyRestampFrontmatterWithBodyLink(t *testing.T) {
	c, db := setup(t)
	writeDoc(t, c.RepositoryPath, "note.md",
		"---\ndocument_id: 11111111-1111-4111-8111-111111111111\nrelated: [other.md]\nkbm:\n  link_check:\n    dead: []\n---\n# Note\n\nSee [Other](other.md).\n")
	writeDoc(t, c.RepositoryPath, "other.md", "# Other\n")
	if _, err := scanner.Scan(t.Context(), c, db); err != nil {
		t.Fatal(err)
	}
	reply := `{"title":"Note","summary":"Summary","tags":["x"],"obsolete":false,"suggestions":[]}`
	if _, err := RunProgress(t.Context(), c, db, Generators{Analysis: &fakeLLM{reply: reply}}, RunOptions{}); err != nil {
		t.Fatal(err)
	}
	note := docByPath(t, db, "note.md")
	proposal := "---\ndocument_id: 11111111-1111-4111-8111-111111111111\ntitle: New title\nrelated:\n  - other.md\ntags:\n  - x\n  - y\nkbm:\n  link_check:\n    dead: []\n---\n# Note\n\nSee [Other](other.md).\n"
	if err := db.SaveAnalysis(t.Context(), note, "test-model", "Note", "Summary", []string{"x"}, []database.Suggestion{
		{Action: "expand", Reason: "r", Confidence: 0.9, ProposedContent: proposal},
	}); err != nil {
		t.Fatal(err)
	}
	rows, err := db.PendingSuggestions(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var accepted bool
	for _, s := range rows {
		if s.DocumentPath == "note.md" && s.Action == "expand" {
			if err := db.Decide(t.Context(), s.ID, "accepted", ""); err != nil {
				t.Fatal(err)
			}
			accepted = true
		}
	}
	if !accepted {
		t.Fatal("no note.md proposal available")
	}
	results, err := review.Apply(t.Context(), c, db, review.WithEvidenceRestamp(RestampAppliedEvidence))
	if err != nil || len(results) == 0 || !results[0].Applied {
		t.Fatalf("apply results=%+v err=%v", results, err)
	}
	if _, err := scanner.Scan(t.Context(), c, db); err != nil {
		t.Fatal(err)
	}
	pending, err := db.Pending(t.Context(), "test-model", "test-model", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(pending) != 0 {
		t.Fatalf("fm-only apply must not re-pend, pending=%v", pending)
	}
	after := docByPath(t, db, "note.md")
	if after.Status != "analyzed" || after.AnalyzedSHA256 != after.AnalysisInputSHA256 ||
		after.AnalyzedSemanticSHA256 != after.SemanticSHA256 || after.SeenBodySHA256 != after.BodySHA256 {
		t.Fatalf("restamp state incomplete: status=%q analyzed=%q input=%q semantic=%q analyzedSemantic=%q seenBody=%q body=%q",
			after.Status, after.AnalyzedSHA256, after.AnalysisInputSHA256, after.SemanticSHA256,
			after.AnalyzedSemanticSHA256, after.SeenBodySHA256, after.BodySHA256)
	}
	if after.SeenFmSHA256 != after.FmSHA256 || after.FmSHA256 == after.SemanticFrontmatterSHA {
		t.Fatalf("seen_fm must use raw frontmatter hash: seen=%q fm=%q semanticFM=%q",
			after.SeenFmSHA256, after.FmSHA256, after.SemanticFrontmatterSHA)
	}
	if after.Title != "New title" || after.Summary != "Summary" {
		t.Fatalf("applied metadata not refreshed: title=%q summary=%q", after.Title, after.Summary)
	}
}

func TestApplyRestampFrontmatterLinkFreeStatus(t *testing.T) {
	c, db := setup(t)
	writeDoc(t, c.RepositoryPath, "note.md", "# Note\n\nPlain body.\n")
	if _, err := scanner.Scan(t.Context(), c, db); err != nil {
		t.Fatal(err)
	}
	reply := `{"title":"Note","summary":"Summary","tags":["x"],"obsolete":false,"suggestions":[]}`
	if _, err := RunProgress(t.Context(), c, db, Generators{Analysis: &fakeLLM{reply: reply}}, RunOptions{}); err != nil {
		t.Fatal(err)
	}
	note := docByPath(t, db, "note.md")
	if err := db.SaveAnalysis(t.Context(), note, "test-model", "Note", "Summary", []string{"x"}, []database.Suggestion{{
		Action: "expand", Reason: "r", Confidence: 0.9,
		ProposedContent: "---\ntags: [x, y]\n---\n# Note\n\nPlain body.\n",
	}}); err != nil {
		t.Fatal(err)
	}
	rows, err := db.PendingSuggestions(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range rows {
		if s.DocumentPath == "note.md" && s.Action == "expand" {
			if err := db.Decide(t.Context(), s.ID, "accepted", ""); err != nil {
				t.Fatal(err)
			}
		}
	}
	if _, err := review.Apply(t.Context(), c, db, review.WithEvidenceRestamp(RestampAppliedEvidence)); err != nil {
		t.Fatal(err)
	}
	if _, err := scanner.Scan(t.Context(), c, db); err != nil {
		t.Fatal(err)
	}
	after := docByPath(t, db, "note.md")
	if after.Status != "analyzed" || after.AnalyzedSHA256 != after.AnalysisInputSHA256 {
		t.Fatalf("link-free restamp status=%q analyzed=%q input=%q", after.Status, after.AnalyzedSHA256, after.AnalysisInputSHA256)
	}
}

func TestApplyRestampRebuildsEvidenceValidationContext(t *testing.T) {
	c, db := setup(t)
	writeDoc(t, c.RepositoryPath, "note.md", "---\nrelated: [missing.md]\n---\n# Note\n\nPlain body.\n")
	if _, err := scanner.Scan(t.Context(), c, db); err != nil {
		t.Fatal(err)
	}
	reply := `{"title":"Note","summary":"Summary","tags":["x"],"obsolete":false,"suggestions":[]}`
	if _, err := RunProgress(t.Context(), c, db, Generators{Analysis: &fakeLLM{reply: reply}}, RunOptions{}); err != nil {
		t.Fatal(err)
	}
	rows, err := db.PendingSuggestions(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var applied bool
	for _, s := range rows {
		if s.DocumentPath == "note.md" && s.Action == "expand" && strings.Contains(s.ProposedContent, "Plain body.") {
			if err := db.Decide(t.Context(), s.ID, "accepted", ""); err != nil {
				t.Fatal(err)
			}
			applied = true
		}
	}
	if !applied {
		t.Fatal("no deterministic fix suggestion for note.md")
	}
	if _, err := review.Apply(t.Context(), c, db, review.WithEvidenceRestamp(RestampAppliedEvidence)); err != nil {
		t.Fatal(err)
	}
	if _, err := scanner.Scan(t.Context(), c, db); err != nil {
		t.Fatal(err)
	}
	est, err := EstimateAnalysis(t.Context(), c, db, RunOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if est.Pending != 0 || est.Dependents != 0 {
		t.Fatalf("applied frontmatter fix requeued work: pending=%d dependents=%d details=%+v", est.Pending, est.Dependents, est.DependentDetails)
	}
	after := docByPath(t, db, "note.md")
	ev, ok := parseAnalysisEvidenceRecord(after.AnalysisEvidenceJSON)
	if !ok {
		t.Fatalf("missing rebuilt evidence: %q", after.AnalysisEvidenceJSON)
	}
	content, err := scanner.ReadDocument(c, "note.md")
	if err != nil {
		t.Fatal(err)
	}
	fields, _, err := frontmatter.Parse(content)
	if err != nil {
		t.Fatal(err)
	}
	known, err := db.Documents(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	want := frontmatterContext(after, fields, known)
	if ev.ValidationContext != want {
		t.Fatalf("validation context not rebuilt: got %q want %q", ev.ValidationContext, want)
	}
}
