package analyzer

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"knowledge-ba46-flow/internal/scanner"
	"knowledge-ba46-flow/internal/similarity"
)

// TestEmbeddingDependentsRespectCalibratedGate reproduces the dense-model
// incident: an embedding model whose cosine distribution sits above the old
// absolute 0.72 threshold flagged a quarter of all pairs, so one changed
// note dragged nearly the whole repository back through analysis. The gate
// must instead take each changed note's few nearest neighbors and only when
// they clear the corpus's own sampled high-percentile floor.
func TestEmbeddingDependentsRespectCalibratedGate(t *testing.T) {
	ctx := context.Background()
	c, db := setup(t)
	c.OllamaEmbedModel = "test-embedder"

	// changed.md anchors a 20-note cluster of near-identical vectors; twenty
	// unrelated notes each get their own dimension — the corpus pair
	// distribution is bimodal, so the calibrated floor sits above the noise.
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(c.RepositoryPath, name), []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 20; i++ {
		write(fmt.Sprintf("near-%02d.md", i), fmt.Sprintf("# Near %d\n\n%s", i, strings.Repeat(fmt.Sprintf("nearword%d ", i), 12)))
		write(fmt.Sprintf("far-%02d.md", i), fmt.Sprintf("# Far %d\n\n%s", i, strings.Repeat(fmt.Sprintf("farword%d ", i+100), 12)))
	}
	write("changed.md", "# Changed\n\nanchor words here.")
	if _, err := scanner.Scan(ctx, c, db); err != nil {
		t.Fatal(err)
	}
	docs, err := db.Documents(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// Stamp vectors directly: cluster notes share the identical direction
	// (pairwise cosine exactly 1), far notes each own one basis axis (0) —
	// the bimodal distribution puts the calibrated floor inside the cluster.
	for i, d := range docs {
		v := make([]float32, 48)
		if strings.HasPrefix(d.Path, "near-") || d.Path == "changed.md" {
			v[0] = 1
		} else {
			v[4+i] = 1
		}
		if err := db.SaveEmbedding(ctx, d, "test-embedder", similarity.MarshalEmbedding(v)); err != nil {
			t.Fatal(err)
		}
	}
	reply := `{"title":"T","summary":"S","tags":[],"obsolete":false,"suggestions":[]}`
	first := &fakeLLM{reply: reply}
	if _, err := RunProgress(ctx, c, db, Generators{Analysis: first, Embed: &fakeEmbedder{}}, RunOptions{}); err != nil {
		t.Fatal(err)
	}

	// Editing the anchor makes it pending and its stored vector stale. The
	// dry-run has no embedder for new-neighbor projection, but it still counts
	// the nearby notes whose saved prompts actually consumed the anchor.
	write("changed.md", "# Changed\n\nanchor words revised.")
	if _, err := scanner.Scan(ctx, c, db); err != nil {
		t.Fatal(err)
	}
	est, err := EstimateAnalysis(ctx, c, db, RunOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if est.Pending != 1 || est.Dependents == 0 || est.Total != 1+est.Dependents {
		t.Fatalf("dry-run estimate=%+v, want one direct item plus recorded evidence dependents", est)
	}

	// The real run backfills the anchor's vector into the cluster; its
	// calibrated projection may add at most the capped nearest-neighbor set
	// beyond the dependents already proven by saved prompt evidence.
	emb := switchingEmbedder(func(context.Context, string) ([]float32, error) {
		v := make([]float32, 48)
		v[0] = 1
		return v, nil
	})
	second := &fakeLLM{reply: reply}
	result, err := RunProgress(ctx, c, db, Generators{Analysis: second, Embed: emb}, RunOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if result.Processed != 1+result.Dependents {
		t.Fatalf("processed=%d, direct=%d dependents=%d", result.Processed, 1, result.Dependents)
	}
	if result.Dependents > est.Dependents+evidenceNeighborLimit {
		t.Fatalf("dependents=%d exceeded exact evidence %d plus neighbor cap %d", result.Dependents, est.Dependents, evidenceNeighborLimit)
	}
	nearProcessed := 0
	for _, prompt := range second.prompts {
		if strings.Contains(prompt, "Current path: far-") {
			t.Fatalf("unrelated note was re-analyzed on embedding proximity alone: %s", prompt[:200])
		}
		if strings.Contains(prompt, "Current path: near-") {
			nearProcessed++
		}
	}
	if nearProcessed == 0 {
		t.Fatal("no near-cluster note was re-analyzed — the calibrated projection is inert")
	}
}

// TestEvidenceGateSilentWithoutEmbeddings keeps the sweep purely lexical when
// no embedding model is configured — and a degenerate all-zero vector space
// must not fabricate dependencies either.
func TestEvidenceGateSilentWithoutEmbeddings(t *testing.T) {
	ctx := context.Background()
	c, db := setup(t)
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(c.RepositoryPath, name), []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 8; i++ {
		write(fmt.Sprintf("peer-%02d.md", i), fmt.Sprintf("# Peer %d\n\n%s", i, strings.Repeat(fmt.Sprintf("peerword%d ", i), 10)))
	}
	write("changed.md", "# Changed\n\nanchor words here.")
	if _, err := scanner.Scan(ctx, c, db); err != nil {
		t.Fatal(err)
	}
	reply := `{"title":"T","summary":"S","tags":[],"obsolete":false,"suggestions":[]}`
	if _, err := RunProgress(ctx, c, db, Generators{Analysis: &fakeLLM{reply: reply}}, RunOptions{}); err != nil {
		t.Fatal(err)
	}
	write("changed.md", "# Changed\n\nanchor words revised.")
	if _, err := scanner.Scan(ctx, c, db); err != nil {
		t.Fatal(err)
	}
	second := &fakeLLM{reply: reply}
	result, err := RunProgress(ctx, c, db, Generators{Analysis: second}, RunOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if result.Processed != 1 {
		t.Fatalf("lexically unrelated corpus re-analyzed %d docs, want 1", result.Processed)
	}
}

// TestEmbeddingDependentsSelectsNeighborsAboveFloor pins the projection's
// selection quality directly: the calibrated floor must admit genuinely
// near neighbors, reject orthogonal noise, and — past the cap — keep the
// highest-scoring candidates rather than the first paths in sort order.
func TestEmbeddingDependentsSelectsNeighborsAboveFloor(t *testing.T) {
	// changed.md anchors a six-doc cluster whose shared two axes give every
	// in-cluster pair cosine ≈0.99 while thirteen far docs sit on their own
	// orthogonal axes. Cluster pairs are ~6.5% of the corpus, so the 95th
	// percentile floor lands inside the cluster instead of collapsing to 0.
	changedVec := func() []float32 {
		v := make([]float32, 24)
		v[0], v[1] = 9, 1
		return v
	}
	embeds := map[string][]float32{"changed.md": changedVec()}
	nearVec := func(i int) []float32 {
		v := make([]float32, 24)
		v[0], v[1], v[2+i] = 9, 1, 1
		return v
	}
	farVec := func(i int) []float32 {
		v := make([]float32, 24)
		v[8+i] = 1
		return v
	}
	for i := 0; i < 5; i++ {
		embeds[fmt.Sprintf("near-%02d.md", i)] = nearVec(i)
	}
	for i := 0; i < 13; i++ {
		embeds[fmt.Sprintf("far-%02d.md", i)] = farVec(i)
	}
	p := &pipeline{embeds: embeds}
	selected := p.embeddingDependents(map[string]bool{"changed.md": true})
	if len(selected) != 5 {
		t.Fatalf("selected %d neighbors, want the five cluster members: %v", len(selected), selected)
	}
	for path, trigger := range selected {
		if !strings.HasPrefix(path, "near-") || trigger.source != "changed.md" || trigger.rank == 0 || trigger.cosine <= 0 {
			t.Fatalf("unexpected projection %s <- %+v", path, trigger)
		}
	}

	// Every near doc clearing the floor past the cap is ranked by cosine:
	// near-19's stronger direction must win over lexical path order while
	// the lowest-scoring members drop off the bounded projection.
	embeds = map[string][]float32{"changed.md": changedVec()}
	for i := 0; i < 20; i++ {
		embeds[fmt.Sprintf("near-%02d.md", i)] = nearVec(i)
	}
	strongest := nearVec(21)
	strongest[0] = 10 // cosine ≈0.995 — above the ≈0.994 uniform cluster
	embeds["near-19.md"] = strongest
	p = &pipeline{embeds: embeds}
	selected = p.embeddingDependents(map[string]bool{"changed.md": true})
	if len(selected) != evidenceNeighborLimit {
		t.Fatalf("selected %d neighbors, want capped %d", len(selected), evidenceNeighborLimit)
	}
	if _, ok := selected["near-19.md"]; !ok {
		t.Fatalf("highest-cosine neighbor lost to path order: %v", selected)
	}
	for _, dropped := range []string{"near-15.md", "near-16.md", "near-17.md", "near-18.md"} {
		if _, ok := selected[dropped]; ok {
			t.Fatalf("lower-ranked %s should drop off the %d-neighbor cap: %v", dropped, evidenceNeighborLimit, selected)
		}
	}
}
