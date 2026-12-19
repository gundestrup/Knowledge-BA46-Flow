package analyzer

import (
	"os"
	"path/filepath"
	"testing"

	"knowledge-ba46-flow/internal/retrievaleval"
	"knowledge-ba46-flow/internal/scanner"
	"knowledge-ba46-flow/internal/similarity"
)

type projectionArmStats struct {
	queries          int
	selected         int
	relevantSelected int
	relevantTotal    int
	rankRelevant     float64
	rankOther        float64
	cosineRelevant   float64
	cosineOther      float64
	overlapRelevant  float64
	overlapOther     float64
	rankRelevantN    int
	rankOtherN       int
	cosineRelevantN  int
	cosineOtherN     int
	overlapRelevantN int
	overlapOtherN    int
}

func (s *projectionArmStats) add(trigger DependentTrigger, relevant bool, overlap bool) {
	s.selected++
	if trigger.Rank > 0 {
		if relevant {
			s.rankRelevant += float64(trigger.Rank)
			s.rankRelevantN++
		} else {
			s.rankOther += float64(trigger.Rank)
			s.rankOtherN++
		}
	}
	if trigger.Cosine > 0 {
		if relevant {
			s.cosineRelevant += trigger.Cosine
			s.cosineRelevantN++
		} else {
			s.cosineOther += trigger.Cosine
			s.cosineOtherN++
		}
	}
	if overlap && trigger.Overlap > 0 {
		if relevant {
			s.overlapRelevant += trigger.Overlap
			s.overlapRelevantN++
		} else {
			s.overlapOther += trigger.Overlap
			s.overlapOtherN++
		}
	}
}

func (s projectionArmStats) precision() float64 {
	if s.selected == 0 {
		return 0
	}
	return float64(s.relevantSelected) / float64(s.selected)
}

func (s projectionArmStats) recall() float64 {
	if s.relevantTotal == 0 {
		return 0
	}
	return float64(s.relevantSelected) / float64(s.relevantTotal)
}

func (s projectionArmStats) average(sum float64, n int) float64 {
	if n == 0 {
		return 0
	}
	return sum / float64(n)
}

func installEvalCorpus(t *testing.T, repo string, entries []evalDoc) {
	t.Helper()
	for _, entry := range entries {
		path := filepath.Join(repo, filepath.FromSlash(entry.doc.Path))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(entry.content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func loadEvalJudgments(t *testing.T, fixtureDir string) []retrievaleval.Judgment {
	t.Helper()
	f, err := os.Open(filepath.Join(fixtureDir, "judgments.json"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	judgments, err := retrievaleval.LoadJudgments(f)
	if err != nil {
		t.Fatal(err)
	}
	return judgments
}

// TestProjectionPrecisionOnLabeledCorpus measures the entity-source and
// embedding-neighbor projections against the labeled retrieval corpus. It
// records precision, recall, and per-trigger rank/cosine/overlap averages so
// any corpus-global fan-out budget or deferred-refresh lane is decided from
// measured relevance rather than intuition. It changes no production arm.
func TestProjectionPrecisionOnLabeledCorpus(t *testing.T) {
	ctx := t.Context()
	fixtureDir := filepath.Join("testdata", "retrieval-eval")
	entries := loadRetrievalEvalCorpus(t, filepath.Join(fixtureDir, "corpus"))
	judgments := loadEvalJudgments(t, fixtureDir)

	c, db := setup(t)
	if err := os.Remove(filepath.Join(c.RepositoryPath, "a.md")); err != nil {
		t.Fatal(err)
	}
	installEvalCorpus(t, c.RepositoryPath, entries)
	if _, err := scanner.Scan(ctx, c, db); err != nil {
		t.Fatal(err)
	}
	reply := `{"title":"Note","summary":"Summary","tags":["x"],"obsolete":false,"suggestions":[]}`
	if _, err := RunProgress(ctx, c, db, Generators{Analysis: &fakeLLM{reply: reply}}, RunOptions{}); err != nil {
		t.Fatal(err)
	}
	docs, err := db.Documents(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, doc := range docs {
		raw, err := os.ReadFile(filepath.Join(c.RepositoryPath, filepath.FromSlash(doc.Path)))
		if err != nil {
			t.Fatal(err)
		}
		if err := db.SaveEmbedding(ctx, doc, "fixture-embed", similarity.MarshalEmbedding(evalEmbedding(string(raw)))); err != nil {
			t.Fatalf("save fixture embedding for %s: %v", doc.Path, err)
		}
	}
	c.OllamaEmbedModel = "fixture-embed"
	p := newPipeline(ctx, c, db, Generators{}, RunOptions{}, runModels{analysis: c.OllamaModel, embed: "fixture-embed"}, false)
	p.removalGeneration, err = db.RemovalGeneration(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.loadCorpus(); err != nil {
		t.Fatal(err)
	}

	var entityStats, embeddingStats projectionArmStats
	for _, j := range judgments {
		entityStats.queries++
		embeddingStats.queries++
		entityStats.relevantTotal += len(j.Relevant)
		embeddingStats.relevantTotal += len(j.Relevant)

		entitySelected, err := p.entitySourceDependents(map[string]bool{j.Query: true}, nil)
		if err != nil {
			t.Fatal(err)
		}
		delete(entitySelected, j.Query)
		for path, trigger := range entitySelected {
			if trigger.rank < 1 || trigger.cosine < 0 || trigger.cosine > 1 || trigger.overlap < 0 || trigger.overlap > 1 {
				t.Fatalf("entity trigger %s has invalid rank/score: %+v", path, trigger)
			}
			relevant := j.Relevant[path] > 0
			if relevant {
				entityStats.relevantSelected++
			}
			entityStats.add(DependentTrigger{
				Detail: trigger.detail(), Rank: trigger.rank, Mentions: trigger.mentions,
				Cosine: trigger.cosine, Overlap: trigger.overlap,
			}, relevant, true)
		}
		embeddingSelected := p.embeddingDependents(map[string]bool{j.Query: true})
		for path, trigger := range embeddingSelected {
			if trigger.rank < 1 || trigger.cosine < 0 || trigger.cosine > 1 {
				t.Fatalf("embedding trigger %s has invalid rank/score: %+v", path, trigger)
			}
			relevant := j.Relevant[path] > 0
			if relevant {
				embeddingStats.relevantSelected++
			}
			embeddingStats.add(DependentTrigger{
				Detail: trigger.detail(), Rank: trigger.rank, Cosine: trigger.cosine,
			}, relevant, false)
		}
		t.Logf("%-32s entity selected=%2d relevant=%d precision=%.2f; embedding selected=%2d relevant=%d precision=%.2f",
			j.Query, len(entitySelected), countRelevantPaths(entitySelected, j.Relevant), ratio(countRelevantPaths(entitySelected, j.Relevant), len(entitySelected)),
			len(embeddingSelected), countRelevantPaths(embeddingSelected, j.Relevant), ratio(countRelevantPaths(embeddingSelected, j.Relevant), len(embeddingSelected)))
	}
	if entityStats.selected == 0 && embeddingStats.selected == 0 {
		t.Fatal("neither projection selected any candidate on the labeled corpus")
	}
	for name, stats := range map[string]projectionArmStats{"entity-source": entityStats, "embedding": embeddingStats} {
		if stats.precision() < 0 || stats.precision() > 1 || stats.recall() < 0 || stats.recall() > 1 {
			t.Fatalf("%s metrics out of range: %+v", name, stats)
		}
		t.Logf("%-14s selected=%d precision=%.3f recall=%.3f mean-rank: relevant=%.2f other=%.2f mean-cosine: relevant=%.3f other=%.3f mean-overlap: relevant=%.3f other=%.3f",
			name, stats.selected, stats.precision(), stats.recall(),
			stats.average(stats.rankRelevant, stats.rankRelevantN), stats.average(stats.rankOther, stats.rankOtherN),
			stats.average(stats.cosineRelevant, stats.cosineRelevantN), stats.average(stats.cosineOther, stats.cosineOtherN),
			stats.average(stats.overlapRelevant, stats.overlapRelevantN), stats.average(stats.overlapOther, stats.overlapOtherN))
	}
}

func countRelevantPaths[T any](selected map[string]T, relevant map[string]int) int {
	n := 0
	for path := range selected {
		if relevant[path] > 0 {
			n++
		}
	}
	return n
}

func ratio(n, d int) float64 {
	if d == 0 {
		return 0
	}
	return float64(n) / float64(d)
}
