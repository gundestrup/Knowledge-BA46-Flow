// Package serverimpact classifies whether a document edit makes the Knowledge
// Base MCP Server re-embed the file.
//
// The server (v0.4.0, RFC 023) hashes what ends up in a file's stored chunks:
// the body after the frontmatter, the lifted frontmatter keys, and the tags.
// Everything else is metadata-only for it — string keys outside the lift
// whitelist stay in `extras` (not hashed while FRONTMATTER_EXTRAS_WIRE_VISIBLE
// is off, the default) and non-string values (graph lists, the nested `kbm`
// map) are dropped. See docs/MCP_SERVER.md.
//
// The classification is conservative: any doubt (unparseable frontmatter, a
// changed body byte) reports a re-embed, never a free edit.
package serverimpact

import (
	"reflect"
	"slices"

	"knowledge-ba46-flow/internal/frontmatter"
)

// Impact values reported on apply results.
const (
	// Free means the server's index sees no change worth embedding.
	Free = "free"
	// Reembed means the server re-chunks and re-embeds the file.
	Reembed = "reembed"
)

// hashedKeys are the frontmatter keys the server lifts onto every chunk
// (src/frontmatter-lift.ts at v0.4.0) plus tags; a change to any of them
// changes stored chunk metadata and therefore the semantic hash.
var hashedKeys = []string{
	"tags",
	"arxiv_id", "title", "authors", "published", "ingested_at",
	"judge_method", "metrics_used", "bias_handling",
	"status", "review_status", "promote_model", "tier", "last_verified_at",
	"relevance_score", "confidence", "manual_edits", "contradicted_by",
	"kb_policy",
}

// Classify compares a document before and after an edit. It returns Free only
// when both versions parse, the bodies are identical and no server-hashed
// frontmatter key differs.
func Classify(before, after string) string {
	if before == after {
		return Free
	}
	beforeFM, beforeBody, err := frontmatter.Parse(before)
	if err != nil {
		return Reembed
	}
	afterFM, afterBody, err := frontmatter.Parse(after)
	if err != nil {
		return Reembed
	}
	if beforeBody != afterBody {
		return Reembed
	}
	for _, key := range hashedKeys {
		if !reflect.DeepEqual(beforeFM[key], afterFM[key]) {
			return Reembed
		}
	}
	return Free
}

// HashedKeys lists the frontmatter keys whose change re-embeds a file. It is
// exported for documentation checks.
func HashedKeys() []string { return slices.Clone(hashedKeys) }
