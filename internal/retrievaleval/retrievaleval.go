// Package retrievaleval scores a candidate ranker against hand-labeled
// judgments, so a ranking change (for example Reciprocal Rank Fusion in place
// of the current arm blend) can be compared on Recall@k and nDCG@k before it
// reaches an analysis prompt. It follows the vocabulary of the MCP server's
// retrieval-eval methodology: graded relevance, nDCG@k, MRR@k, Recall@k.
//
// It is a pure measurement toolkit: no model, no database, no filesystem.
// Retrieval changes are not expected to reduce the analysis queue by
// themselves; this only answers whether candidates got better.
package retrievaleval

import (
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"slices"
)

// RRFConstant is the Reciprocal Rank Fusion constant the MCP server ships
// (ADR 0006, Cormack et al. 2009).
const RRFConstant = 60

// Judgment labels one changed note: the documents a reviewer would want among
// its candidates, with graded relevance (1 = related, 2 = strongly related,
// 3 = the canonical neighbor). Paths are repository-relative.
type Judgment struct {
	Query    string         `json:"query"`
	Relevant map[string]int `json:"relevant"`
}

// LoadJudgments decodes a JSON array of judgments and rejects empty or
// non-positive labels, which would silently score as zero.
func LoadJudgments(r io.Reader) ([]Judgment, error) {
	var judgments []Judgment
	dec := json.NewDecoder(r)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&judgments); err != nil {
		return nil, fmt.Errorf("decode judgments: %w", err)
	}
	for i, j := range judgments {
		if j.Query == "" {
			return nil, fmt.Errorf("judgment %d: query is empty", i)
		}
		if len(j.Relevant) == 0 {
			return nil, fmt.Errorf("judgment %q: no relevant documents", j.Query)
		}
		for path, grade := range j.Relevant {
			if path == "" || grade < 1 {
				return nil, fmt.Errorf("judgment %q: %q needs a grade of at least 1", j.Query, path)
			}
		}
	}
	return judgments, nil
}

// RecallAtK is the fraction of relevant documents present in the top k.
func RecallAtK(ranked []string, relevant map[string]int, k int) float64 {
	if len(relevant) == 0 {
		return 0
	}
	hits := 0
	for _, path := range top(ranked, k) {
		if relevant[path] > 0 {
			hits++
		}
	}
	return float64(hits) / float64(len(relevant))
}

// NDCGAtK is the graded nDCG: gain 2^grade-1, discounted by log2(rank+1),
// normalised by the best possible ordering of the labeled documents.
func NDCGAtK(ranked []string, relevant map[string]int, k int) float64 {
	gain := func(grade int) float64 { return math.Exp2(float64(grade)) - 1 }
	dcg := 0.0
	for i, path := range top(ranked, k) {
		if grade := relevant[path]; grade > 0 {
			dcg += gain(grade) / math.Log2(float64(i+2))
		}
	}
	grades := make([]int, 0, len(relevant))
	for _, grade := range relevant {
		grades = append(grades, grade)
	}
	slices.SortFunc(grades, func(a, b int) int { return cmp.Compare(b, a) })
	ideal := 0.0
	for i, grade := range grades {
		if i >= k {
			break
		}
		ideal += gain(grade) / math.Log2(float64(i+2))
	}
	if ideal == 0 {
		return 0
	}
	return dcg / ideal
}

// MRRAtK is the reciprocal rank of the first relevant document in the top k.
func MRRAtK(ranked []string, relevant map[string]int, k int) float64 {
	for i, path := range top(ranked, k) {
		if relevant[path] > 0 {
			return 1 / float64(i+1)
		}
	}
	return 0
}

// ReciprocalRankFusion merges rank lists by summing 1/(c+rank) per document,
// so lists with incomparable score scales combine without normalisation. Ties
// keep first-seen order, which makes the result deterministic.
func ReciprocalRankFusion(c float64, lists ...[]string) []string {
	score := map[string]float64{}
	var order []string
	for _, list := range lists {
		for i, path := range list {
			if _, seen := score[path]; !seen {
				order = append(order, path)
			}
			score[path] += 1 / (c + float64(i+1))
		}
	}
	slices.SortStableFunc(order, func(a, b string) int { return cmp.Compare(score[b], score[a]) })
	return order
}

// Summary is the mean of each metric over all judged queries.
type Summary struct {
	Cases  int     `json:"cases"`
	K      int     `json:"k"`
	Recall float64 `json:"recall"`
	NDCG   float64 `json:"ndcg"`
	MRR    float64 `json:"mrr"`
}

// Evaluate ranks every judged query with rank and averages the metrics at k.
func Evaluate(judgments []Judgment, k int, rank func(query string) []string) Summary {
	s := Summary{Cases: len(judgments), K: k}
	if len(judgments) == 0 {
		return s
	}
	for _, j := range judgments {
		ranked := rank(j.Query)
		s.Recall += RecallAtK(ranked, j.Relevant, k)
		s.NDCG += NDCGAtK(ranked, j.Relevant, k)
		s.MRR += MRRAtK(ranked, j.Relevant, k)
	}
	n := float64(len(judgments))
	s.Recall, s.NDCG, s.MRR = s.Recall/n, s.NDCG/n, s.MRR/n
	return s
}

// top returns the first k distinct paths of a ranking. A path repeated by a
// ranker counts once, at its first position, so duplicates cannot push recall
// or nDCG above 1. k below 1 selects nothing, consistently for every metric.
func top(ranked []string, k int) []string {
	if k < 1 {
		return nil
	}
	seen := make(map[string]struct{}, len(ranked))
	out := make([]string, 0, min(k, len(ranked)))
	for _, path := range ranked {
		if _, dup := seen[path]; dup {
			continue
		}
		seen[path] = struct{}{}
		out = append(out, path)
		if len(out) == k {
			break
		}
	}
	return out
}
