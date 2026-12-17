package main

import (
	"fmt"
	"io"
	"sort"
	"strings"

	"knowledge-ba46-flow/internal/analyzer"
)

// printAnalyzeEstimate writes the read-only analysis queue preview: the direct
// queue, the unchanged dependents pulled in by evidence drift, the cause
// tally, and one line per dependent naming its trigger.
func printAnalyzeEstimate(w io.Writer, est analyzer.Estimate) {
	fmt.Fprintf(w, "analyze: %d queued directly (semantic changes %d, prompt/policy changes %d, model drift %d, unstamped %d)\n",
		est.Pending, est.SemanticChanges, est.PromptChanges, est.ModelDrift, est.Unstamped)
	fmt.Fprintf(w, "         +%d unchanged via changed evidence -> %d total\n", est.Dependents, est.Total)
	if len(est.DependentReasons) > 0 {
		causes := make([]string, 0, len(est.DependentReasons))
		for cause, count := range est.DependentReasons {
			causes = append(causes, fmt.Sprintf("%d %s", count, cause))
		}
		sort.Strings(causes)
		fmt.Fprintf(w, "         causes: %s\n", strings.Join(causes, ", "))
	}
	for _, ex := range est.DependentDetails {
		line := fmt.Sprintf("  %s: %s [evidence v%d]", ex.Path, ex.Detail, ex.EvidenceVersion)
		if len(ex.Also) > 0 {
			line += " (also: " + strings.Join(ex.Also, "; ") + ")"
		}
		fmt.Fprintln(w, line)
	}
	fmt.Fprintln(w, "Counts use the latest scan snapshot; a real run scans first and may differ. No models were called and nothing was written.")
}
