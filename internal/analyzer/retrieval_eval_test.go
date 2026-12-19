package analyzer

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"hash/fnv"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode"

	"knowledge-ba46-flow/internal/database"
	"knowledge-ba46-flow/internal/frontmatter"
	"knowledge-ba46-flow/internal/retrievaleval"
	"knowledge-ba46-flow/internal/similarity"
)

const evalEmbeddingDims = 48

// evalEmbedding is a deterministic hashed-token vector used only by the
// retrieval evaluation fixture. It stands in for the Ollama embedder so the
// harness needs no model; absolute scores are not production-realistic.
func evalEmbedding(text string) []float32 {
	v := make([]float32, evalEmbeddingDims)
	var token strings.Builder
	flush := func() {
		word := token.String()
		token.Reset()
		if len([]rune(word)) < 3 {
			return
		}
		h := fnv.New32a()
		_, _ = h.Write([]byte(word))
		v[int(h.Sum32()%evalEmbeddingDims)]++
	}
	for _, r := range strings.ToLower(text) {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			token.WriteRune(r)
		} else if token.Len() > 0 {
			flush()
		}
	}
	if token.Len() > 0 {
		flush()
	}
	return v
}

type evalDoc struct {
	doc     database.Document
	content string
	fields  map[string]any
	body    string
}

func loadRetrievalEvalCorpus(t *testing.T, corpusRoot string) []evalDoc {
	t.Helper()
	var paths []string
	err := filepath.WalkDir(corpusRoot, func(p string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || strings.ToLower(filepath.Ext(p)) != ".md" {
			return nil
		}
		rel, err := filepath.Rel(corpusRoot, p)
		if err != nil {
			return err
		}
		paths = append(paths, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		t.Fatalf("walk evaluation corpus: %v", err)
	}
	slices.Sort(paths)
	docs := make([]evalDoc, 0, len(paths))
	for _, rel := range paths {
		raw, err := os.ReadFile(filepath.Join(corpusRoot, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		content := string(raw)
		fields, body, err := frontmatter.Parse(content)
		if err != nil {
			t.Fatalf("parse corpus document %s: %v", rel, err)
		}
		title, _ := fields["title"].(string)
		summary, _ := fields["summary"].(string)
		tags := frontmatter.StringList(fields, "tags")
		tagsJSON, err := json.Marshal(tags)
		if err != nil {
			t.Fatal(err)
		}
		fmJSON, err := json.Marshal(fields)
		if err != nil {
			t.Fatal(err)
		}
		docs = append(docs, evalDoc{
			doc: database.Document{
				Path:            rel,
				Title:           title,
				Summary:         summary,
				TagsJSON:        string(tagsJSON),
				FrontmatterJSON: string(fmJSON),
				Status:          "analyzed",
			},
			content: content,
			fields:  fields,
			body:    body,
		})
	}
	return docs
}

// evalArmList ranks scored candidates for one retrieval arm, keeping only
// candidates with a signal and truncating to depth. Over-fetching a deeper
// arm list is how RRF variants differ from the current single blend.
func evalArmList(scored []candidate, depth int, hasSignal func(candidate) bool, score func(candidate) float64) []string {
	arm := make([]candidate, 0, len(scored))
	for _, c := range scored {
		if hasSignal(c) {
			arm = append(arm, c)
		}
	}
	slices.SortFunc(arm, func(a, b candidate) int {
		if c := cmp.Compare(score(b), score(a)); c != 0 {
			return c
		}
		return strings.Compare(a.doc.Path, b.doc.Path)
	})
	if depth > 0 && len(arm) > depth {
		arm = arm[:depth]
	}
	paths := make([]string, len(arm))
	for i, c := range arm {
		paths[i] = c.doc.Path
	}
	return paths
}

// evalRRFRanker fuses rank lists from the mention, embedding, shingle and
// lexical arms with Reciprocal Rank Fusion (c=60), then keeps the top
// candidateLimit paths. Each arm is over-fetched to depth first.
func evalRRFRanker(scored []candidate, depth int) []string {
	lists := [][]string{
		evalArmList(scored, depth, func(c candidate) bool { return len(c.mentions) > 0 }, func(c candidate) float64 {
			return float64(len(c.mentions))
		}),
		evalArmList(scored, depth, func(c candidate) bool { return c.rel > 0 }, func(c candidate) float64 { return c.rel }),
		evalArmList(scored, depth, func(c candidate) bool { return c.sim > 0 }, func(c candidate) float64 { return c.sim }),
		evalArmList(scored, depth, func(c candidate) bool { return c.lexical > 0 }, func(c candidate) float64 { return c.lexical }),
	}
	fused := retrievaleval.ReciprocalRankFusion(retrievaleval.RRFConstant, lists...)
	if len(fused) > candidateLimit {
		fused = fused[:candidateLimit]
	}
	return fused
}

func candidatePaths(ranked []candidate) []string {
	paths := make([]string, len(ranked))
	for i, c := range ranked {
		paths[i] = c.doc.Path
	}
	return paths
}

// TestRankCandidatesRetrievalEvaluation wires internal/retrievaleval to the
// real rankCandidates input path on a local labeled corpus. It measures the
// current blend against RRF over-fetch variants; it does not change ranking
// behavior or expect any queue reduction.
func TestRankCandidatesRetrievalEvaluation(t *testing.T) {
	fixtureDir := filepath.Join("testdata", "retrieval-eval")
	entries := loadRetrievalEvalCorpus(t, filepath.Join(fixtureDir, "corpus"))
	if len(entries) < 8 {
		t.Fatalf("evaluation corpus has only %d documents", len(entries))
	}
	f, err := os.Open(filepath.Join(fixtureDir, "judgments.json"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	judgments, err := retrievaleval.LoadJudgments(f)
	if err != nil {
		t.Fatal(err)
	}

	byPath := make(map[string]evalDoc, len(entries))
	allDocs := make([]database.Document, 0, len(entries))
	visible := make(map[string]bool, len(entries))
	sigs := make(map[string][]uint64, len(entries))
	embeds := make(map[string][]float32, len(entries))
	entities := newEntityIndex()
	for _, d := range entries {
		byPath[d.doc.Path] = d
		allDocs = append(allDocs, d.doc)
		visible[d.doc.Path] = true
		sigs[d.doc.Path] = similarity.Signature(d.content)
		embeds[d.doc.Path] = evalEmbedding(d.content)
		entities.addDocument(d.doc.Path, d.fields, d.content)
		entities.addExplicitMarkdownLinks(d.doc.Path, d.content)
	}
	entities.resolveDistinctWords(len(visible))
	entities.resolveExplicitMarkdownLinks(visible)

	ctx := t.Context()
	db, err := database.Open(ctx, filepath.Join(t.TempDir(), "retrieval-eval.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, d := range entries {
		sum := sha256.Sum256([]byte(frontmatter.Canonical(d.content)))
		tagText := strings.Join(frontmatter.StringList(d.fields, "tags"), " ")
		title, _ := d.fields["title"].(string)
		summary, _ := d.fields["summary"].(string)
		if err := db.IndexSearchDocument(ctx, d.doc.Path, hex.EncodeToString(sum[:]), title, summary, tagText, d.body); err != nil {
			t.Fatalf("index %s: %v", d.doc.Path, err)
		}
	}

	variantNames := []string{"current", "current-lexical-10x", "rrf-overfetch-4x", "rrf-overfetch-10x"}
	ranksByVariant := make(map[string]map[string][]string, len(variantNames))
	for _, name := range variantNames {
		ranksByVariant[name] = make(map[string][]string, len(judgments))
	}
	for _, j := range judgments {
		query, ok := byPath[j.Query]
		if !ok {
			t.Fatalf("judgment query %q is not in the evaluation corpus", j.Query)
		}
		for relPath := range j.Relevant {
			if _, ok := byPath[relPath]; !ok {
				t.Fatalf("judgment %q names unknown relevant document %q", j.Query, relPath)
			}
			if relPath == j.Query {
				t.Fatalf("judgment %q lists itself as relevant", j.Query)
			}
		}
		candidates := visibleCandidates(j.Query, allDocs, visible)
		mentions := entities.matches(query.doc.Path, query.content)
		mentionsByPath := make(map[string][]entityMention)
		for _, mention := range mentions {
			mentionsByPath[mention.path] = append(mentionsByPath[mention.path], mention)
		}
		docSig := sigs[query.doc.Path]
		docEmb := embeds[query.doc.Path]
		lexical10, err := db.SearchCandidateRanks(ctx, query.content, query.doc.Path, candidateLimit*10)
		if err != nil {
			t.Fatal(err)
		}
		lexical4, err := db.SearchCandidateRanks(ctx, query.content, query.doc.Path, lexicalCandidatePool)
		if err != nil {
			t.Fatal(err)
		}
		current := rankCandidates(query.doc.Path, query.fields, candidates, docSig, sigs, docEmb, embeds, mentionsByPath, lexical4, candidateLimit)
		overfetch := rankCandidates(query.doc.Path, query.fields, candidates, docSig, sigs, docEmb, embeds, mentionsByPath, lexical10, candidateLimit)
		scored := scoreCandidates(query.doc.Path, query.fields, candidates, docSig, sigs, docEmb, embeds, mentionsByPath, lexical10)
		ranksByVariant["current"][j.Query] = candidatePaths(current)
		ranksByVariant["current-lexical-10x"][j.Query] = candidatePaths(overfetch)
		ranksByVariant["rrf-overfetch-4x"][j.Query] = evalRRFRanker(scored, 4*candidateLimit)
		ranksByVariant["rrf-overfetch-10x"][j.Query] = evalRRFRanker(scored, 10*candidateLimit)
	}

	summaries := make(map[string]retrievaleval.Summary, len(variantNames))
	for _, name := range variantNames {
		ranks := ranksByVariant[name]
		summary := retrievaleval.Evaluate(judgments, candidateLimit, func(query string) []string {
			return ranks[query]
		})
		if summary.Cases != len(judgments) || summary.K != candidateLimit {
			t.Fatalf("%s summary = %+v, want %d cases at k=%d", name, summary, len(judgments), candidateLimit)
		}
		for metric, value := range map[string]float64{"recall": summary.Recall, "ndcg": summary.NDCG, "mrr": summary.MRR} {
			if math.IsNaN(value) || value < 0 || value > 1 {
				t.Fatalf("%s %s@%d out of range: %v", name, metric, candidateLimit, value)
			}
		}
		summaries[name] = summary
		t.Logf("%-20s recall@%d=%.3f ndcg@%d=%.3f mrr@%d=%.3f",
			name, candidateLimit, summary.Recall, candidateLimit, summary.NDCG, candidateLimit, summary.MRR)
	}
	if current := summaries["current"]; current.Recall <= 0 || current.NDCG <= 0 {
		t.Fatalf("fixture produced no current-ranker relevance: %+v", current)
	}
}
