package retrievaleval

import (
	"math"
	"slices"
	"strings"
	"testing"
)

func near(t *testing.T, name string, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-9 {
		t.Errorf("%s = %.6f, want %.6f", name, got, want)
	}
}

func TestMetricsByHand(t *testing.T) {
	relevant := map[string]int{"a": 3, "b": 1}
	ranked := []string{"x", "a", "y", "b"}
	near(t, "recall@2", RecallAtK(ranked, relevant, 2), 0.5)
	near(t, "recall@4", RecallAtK(ranked, relevant, 4), 1)
	near(t, "mrr@4", MRRAtK(ranked, relevant, 4), 0.5)
	near(t, "mrr@1", MRRAtK(ranked, relevant, 1), 0)
	// dcg = 7/log2(3) + 1/log2(5); ideal = 7/log2(2) + 1/log2(3)
	dcg := 7/math.Log2(3) + 1/math.Log2(5)
	ideal := 7/math.Log2(2) + 1/math.Log2(3)
	near(t, "ndcg@4", NDCGAtK(ranked, relevant, 4), dcg/ideal)
	near(t, "ndcg perfect", NDCGAtK([]string{"a", "b"}, relevant, 2), 1)
	near(t, "ndcg empty", NDCGAtK(nil, relevant, 5), 0)
}

func TestReciprocalRankFusion(t *testing.T) {
	dense := []string{"a", "b", "c"}
	lexical := []string{"c", "a", "d"}
	got := ReciprocalRankFusion(RRFConstant, dense, lexical)
	// a: 1/61+1/62, c: 1/63+1/61, b: 1/62, d: 1/63
	want := []string{"a", "c", "b", "d"}
	if !slices.Equal(got, want) {
		t.Fatalf("fused = %v, want %v", got, want)
	}
	if one := ReciprocalRankFusion(RRFConstant, dense); !slices.Equal(one, dense) {
		t.Fatalf("a single list must keep its order, got %v", one)
	}
}

func TestEvaluateComparesRankers(t *testing.T) {
	judgments := []Judgment{
		{Query: "q1", Relevant: map[string]int{"a": 2}},
		{Query: "q2", Relevant: map[string]int{"b": 2}},
	}
	good := Evaluate(judgments, 2, func(q string) []string {
		return map[string][]string{"q1": {"a", "z"}, "q2": {"b", "z"}}[q]
	})
	bad := Evaluate(judgments, 2, func(string) []string { return []string{"z", "y"} })
	if good.Cases != 2 || good.Recall != 1 || good.NDCG != 1 || good.MRR != 1 {
		t.Fatalf("good ranker = %+v", good)
	}
	if bad.Recall != 0 || bad.NDCG != 0 || bad.MRR != 0 {
		t.Fatalf("bad ranker = %+v", bad)
	}
	if empty := Evaluate(nil, 5, nil); empty.Cases != 0 {
		t.Fatalf("empty set = %+v", empty)
	}
}

func TestLoadJudgments(t *testing.T) {
	ok, err := LoadJudgments(strings.NewReader(`[{"query":"notes/a.md","relevant":{"notes/b.md":3}}]`))
	if err != nil || len(ok) != 1 || ok[0].Relevant["notes/b.md"] != 3 {
		t.Fatalf("valid judgments: %+v %v", ok, err)
	}
	for name, body := range map[string]string{
		"empty query":   `[{"query":"","relevant":{"b.md":1}}]`,
		"no relevant":   `[{"query":"a.md","relevant":{}}]`,
		"zero grade":    `[{"query":"a.md","relevant":{"b.md":0}}]`,
		"unknown field": `[{"query":"a.md","relevant":{"b.md":1},"extra":true}]`,
		"not an array":  `{"query":"a.md"}`,
	} {
		if _, err := LoadJudgments(strings.NewReader(body)); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestDuplicatesAndNonPositiveKDoNotInflateMetrics(t *testing.T) {
	relevant := map[string]int{"a": 3, "b": 1}
	dup := []string{"a", "a", "a", "b"}
	near(t, "recall with duplicates", RecallAtK(dup, relevant, 4), 1)
	if got := NDCGAtK(dup, relevant, 4); got > 1+1e-9 {
		t.Errorf("ndcg with duplicates = %.6f, must not exceed 1", got)
	}
	near(t, "ndcg duplicates equal deduped", NDCGAtK(dup, relevant, 4), NDCGAtK([]string{"a", "b"}, relevant, 4))
	for _, k := range []int{0, -1} {
		near(t, "recall k<1", RecallAtK(dup, relevant, k), 0)
		near(t, "ndcg k<1", NDCGAtK(dup, relevant, k), 0)
		near(t, "mrr k<1", MRRAtK(dup, relevant, k), 0)
	}
}
