package analyzer

import (
	"encoding/json"
	"strings"
	"testing"

	"knowledge-ba46-flow/internal/scanner"
)

func TestAnnotationOnlyEditRestampsConsumerWithoutFullAnalysis(t *testing.T) {
	c, db := setup(t)
	writeDoc(t, c.RepositoryPath, "zebra.md",
		"---\ntitle: Zebra Protocol\n---\n# Zebra Protocol\n\nharbor kettle velvet orbit mango cinder brine lattice ember fjord.\n")
	writeDoc(t, c.RepositoryPath, "consumer.md",
		"# Consumer\n\nharbor kettle velvet orbit mango cinder brine lattice ember tundra.\n")
	if _, err := scanner.Scan(t.Context(), c, db); err != nil {
		t.Fatal(err)
	}
	reply := `{"title":"Note","summary":"Summary","tags":["x"],"obsolete":false,"suggestions":[]}`
	if _, err := RunProgress(t.Context(), c, db, Generators{Analysis: &fakeLLM{reply: reply}}, RunOptions{}); err != nil {
		t.Fatal(err)
	}

	// Annotation-only change: tags change; body/protected frontmatter/graph do not.
	writeDoc(t, c.RepositoryPath, "zebra.md",
		"---\ntitle: Zebra Protocol\ntags: [harbor]\n---\n# Zebra Protocol\n\nharbor kettle velvet orbit mango cinder brine lattice ember fjord.\n")
	if _, err := scanner.Scan(t.Context(), c, db); err != nil {
		t.Fatal(err)
	}
	est, err := EstimateAnalysis(t.Context(), c, db, RunOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if est.Pending != 1 || est.Dependents != 0 {
		t.Fatalf("annotation-only edit should queue only the edited note: %+v details=%+v", est, est.DependentDetails)
	}

	second := &fakeLLM{reply: reply}
	if _, err := RunProgress(t.Context(), c, db, Generators{Analysis: second}, RunOptions{}); err != nil {
		t.Fatal(err)
	}
	for _, prompt := range second.prompts {
		if strings.Contains(prompt, "Current path: consumer.md") {
			t.Fatal("annotation-only source change must not full-analyze its consumer")
		}
	}
	third, err := EstimateAnalysis(t.Context(), c, db, RunOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if third.Pending != 0 || third.Dependents != 0 {
		t.Fatalf("queue did not converge after annotation-only restamp: %+v", third)
	}
}

func TestGraphEdgeEditStillQueuesConsumer(t *testing.T) {
	c, db := setup(t)
	writeDoc(t, c.RepositoryPath, "zebra.md",
		"---\ntitle: Zebra Protocol\n---\n# Zebra Protocol\n\nharbor kettle velvet orbit mango cinder brine lattice ember fjord.\n")
	writeDoc(t, c.RepositoryPath, "consumer.md",
		"# Consumer\n\nharbor kettle velvet orbit mango cinder brine lattice ember tundra.\n")
	if _, err := scanner.Scan(t.Context(), c, db); err != nil {
		t.Fatal(err)
	}
	reply := `{"title":"Note","summary":"Summary","tags":["x"],"obsolete":false,"suggestions":[]}`
	if _, err := RunProgress(t.Context(), c, db, Generators{Analysis: &fakeLLM{reply: reply}}, RunOptions{}); err != nil {
		t.Fatal(err)
	}
	writeDoc(t, c.RepositoryPath, "zebra.md",
		"---\ntitle: Zebra Protocol\nrelated: [consumer.md]\n---\n# Zebra Protocol\n\nharbor kettle velvet orbit mango cinder brine lattice ember fjord.\n")
	if _, err := scanner.Scan(t.Context(), c, db); err != nil {
		t.Fatal(err)
	}
	est, err := EstimateAnalysis(t.Context(), c, db, RunOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if est.Dependents == 0 {
		t.Fatalf("graph-edge edit must stay on full-analysis path: %+v details=%+v", est, est.DependentDetails)
	}
}

func TestProtectedFrontmatterEditStillQueuesConsumer(t *testing.T) {
	c, db := setup(t)
	writeDoc(t, c.RepositoryPath, "zebra.md",
		"---\ntitle: Zebra Protocol\n---\n# Zebra Protocol\n\nharbor kettle velvet orbit mango cinder brine lattice ember fjord.\n")
	writeDoc(t, c.RepositoryPath, "consumer.md",
		"# Consumer\n\nharbor kettle velvet orbit mango cinder brine lattice ember tundra.\n")
	if _, err := scanner.Scan(t.Context(), c, db); err != nil {
		t.Fatal(err)
	}
	reply := `{"title":"Note","summary":"Summary","tags":["x"],"obsolete":false,"suggestions":[]}`
	if _, err := RunProgress(t.Context(), c, db, Generators{Analysis: &fakeLLM{reply: reply}}, RunOptions{}); err != nil {
		t.Fatal(err)
	}
	writeDoc(t, c.RepositoryPath, "zebra.md",
		"---\ntitle: Zebra Protocol\nstatus: reviewed\n---\n# Zebra Protocol\n\nharbor kettle velvet orbit mango cinder brine lattice ember fjord.\n")
	if _, err := scanner.Scan(t.Context(), c, db); err != nil {
		t.Fatal(err)
	}
	est, err := EstimateAnalysis(t.Context(), c, db, RunOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if est.Pending != 1 || est.Dependents == 0 {
		t.Fatalf("protected frontmatter change must still queue consumers: %+v details=%+v", est, est.DependentDetails)
	}
}

func TestLegacyEvidenceWithoutOwnProjectionStaysConservative(t *testing.T) {
	c, db := setup(t)
	writeDoc(t, c.RepositoryPath, "zebra.md",
		"---\ntitle: Zebra Protocol\n---\n# Zebra Protocol\n\nharbor kettle velvet orbit mango cinder brine lattice ember fjord.\n")
	writeDoc(t, c.RepositoryPath, "consumer.md",
		"# Consumer\n\nharbor kettle velvet orbit mango cinder brine lattice ember tundra.\n")
	if _, err := scanner.Scan(t.Context(), c, db); err != nil {
		t.Fatal(err)
	}
	reply := `{"title":"Note","summary":"Summary","tags":["x"],"obsolete":false,"suggestions":[]}`
	if _, err := RunProgress(t.Context(), c, db, Generators{Analysis: &fakeLLM{reply: reply}}, RunOptions{}); err != nil {
		t.Fatal(err)
	}
	doc := docByPath(t, db, "zebra.md")
	ev, ok := parseAnalysisEvidenceRecord(doc.AnalysisEvidenceJSON)
	if !ok {
		t.Fatal("expected v3 evidence")
	}
	ev.OwnAnnotationSHA256 = ""
	ev.OwnProtectedSHA256 = ""
	ev.OwnBodySHA256 = ""
	ev.OwnGraphSHA256 = ""
	raw, err := json.Marshal(ev)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE documents SET analysis_evidence_json=? WHERE path='zebra.md'`, string(raw)); err != nil {
		t.Fatal(err)
	}
	writeDoc(t, c.RepositoryPath, "zebra.md",
		"---\ntitle: Zebra Protocol\ntags: [harbor]\n---\n# Zebra Protocol\n\nharbor kettle velvet orbit mango cinder brine lattice ember fjord.\n")
	if _, err := scanner.Scan(t.Context(), c, db); err != nil {
		t.Fatal(err)
	}
	est, err := EstimateAnalysis(t.Context(), c, db, RunOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if est.Pending != 1 || est.Dependents == 0 {
		t.Fatalf("evidence without own projections must stay conservative: %+v details=%+v", est, est.DependentDetails)
	}
}
