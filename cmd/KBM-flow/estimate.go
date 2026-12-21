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
		line := fmt.Sprintf("  %s: %s", ex.Path, ex.Detail)
		if ex.EvidenceVersion > 0 {
			line += fmt.Sprintf(" [evidence v%d]", ex.EvidenceVersion)
		}
		if len(ex.Triggers) > 0 {
			parts := make([]string, 0, len(ex.Triggers))
			for _, trigger := range ex.Triggers {
				parts = append(parts, triggerScoreText(trigger))
			}
			line += " (scores: " + strings.Join(parts, "; ") + ")"
		}
		if len(ex.Also) > 0 {
			line += " (also: " + strings.Join(ex.Also, "; ") + ")"
		}
		fmt.Fprintln(w, line)
	}
	fmt.Fprintln(w, "Counts use the latest scan snapshot; a real run scans first and may differ. No analysis, generation or embedding was run and nothing was written.")
}

func triggerScoreText(trigger analyzer.DependentTrigger) string {
	var parts []string
	if trigger.Rank > 0 {
		parts = append(parts, fmt.Sprintf("rank #%d", trigger.Rank))
	}
	if trigger.Mentions > 0 {
		parts = append(parts, fmt.Sprintf("%d mentions", trigger.Mentions))
	}
	if trigger.Cosine > 0 {
		parts = append(parts, fmt.Sprintf("cosine %.2f", trigger.Cosine))
	}
	if trigger.Overlap > 0 {
		parts = append(parts, fmt.Sprintf("overlap %.2f", trigger.Overlap))
	}
	if len(parts) == 0 {
		return trigger.Detail
	}
	return trigger.Detail + " " + strings.Join(parts, ", ")
}
