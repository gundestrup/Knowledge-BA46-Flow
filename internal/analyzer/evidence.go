// The evidence machinery: what an analysis prompt actually consumed
// (recording) and which unchanged documents must be re-analyzed when that
// evidence drifts (the dependents sweep). Versioned sets are exact; rows
// without a recording keep the conservative heuristic sweep.
package analyzer

import (
	"cmp"
	"context"
	"encoding/json"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"knowledge-ba46-flow/internal/config"
	"knowledge-ba46-flow/internal/database"
	"knowledge-ba46-flow/internal/frontmatter"
	"knowledge-ba46-flow/internal/scanner"
	"knowledge-ba46-flow/internal/similarity"
)

// analysisEvidence records which documents and graph edges an analysis prompt
// actually consumed. Inbound graph edge kinds are persisted because a
// contradicted_by relationship has different semantics from a related edge.
// Version 2 used path-only inbound entries; those rows are upgraded lazily.
type analysisEvidence struct {
	Version           int                    `json:"v,omitempty"`
	Fm                []string               `json:"fm"`
	Full              []string               `json:"full"`
	Inbound           []string               `json:"inbound,omitempty"`
	InboundEdges      []database.InboundEdge `json:"inbound_edges,omitempty"`
	MergeBodies       []string               `json:"merge_bodies,omitempty"`
	Siblings          []string               `json:"siblings,omitempty"`
	ValidationContext string                 `json:"validation_context,omitempty"`
	// Own* fingerprint the analyzed document's own prompt-visible partition
	// so a later sweep can classify a title/summary/tag-only edit as
	// annotation-only and restamp consumers instead of re-running the model.
	OwnAnnotationSHA256 string `json:"own_annotation_sha256,omitempty"`
	OwnProtectedSHA256  string `json:"own_protected_sha256,omitempty"`
	OwnBodySHA256       string `json:"own_body_sha256,omitempty"`
	OwnGraphSHA256      string `json:"own_graph_sha256,omitempty"`
}

// withOwnEvidenceProjection stamps the analyzed document's annotation,
// protected-frontmatter, semantic-body and graph projections onto a fresh
// evidence record.
func withOwnEvidenceProjection(raw string, doc database.Document, fm map[string]any) string {
	ev, ok := parseAnalysisEvidenceRecord(raw)
	if !ok {
		return raw
	}
	ev.OwnAnnotationSHA256 = frontmatter.SemanticAnnotationHash(fm)
	ev.OwnProtectedSHA256 = frontmatter.SemanticProtectedHash(fm)
	ev.OwnBodySHA256 = doc.SemanticBodySHA256
	ev.OwnGraphSHA256 = frontmatter.SemanticGraphHash(fm)
	encoded, err := json.Marshal(ev)
	if err != nil {
		return raw
	}
	return string(encoded)
}

// annotationOnlyChange reports whether the direct-pending document changed
// only its annotation fields since the recorded analysis evidence. Missing
// projection fields (legacy evidence) or any body/protected/graph change stay
// conservative and return false.
func (p *pipeline) annotationOnlyChange(doc database.Document) bool {
	ev, ok := parseAnalysisEvidenceRecord(p.laneEvidenceJSON(doc))
	if !ok || ev.Version < 3 || ev.OwnBodySHA256 == "" || ev.OwnProtectedSHA256 == "" || ev.OwnGraphSHA256 == "" || ev.OwnAnnotationSHA256 == "" {
		return false
	}
	if ev.OwnBodySHA256 != doc.SemanticBodySHA256 {
		return false
	}
	var fields map[string]any
	if doc.FrontmatterJSON == "" || json.Unmarshal([]byte(doc.FrontmatterJSON), &fields) != nil {
		return false
	}
	return ev.OwnProtectedSHA256 == frontmatter.SemanticProtectedHash(fields) &&
		ev.OwnGraphSHA256 == frontmatter.SemanticGraphHash(fields) &&
		ev.OwnAnnotationSHA256 != frontmatter.SemanticAnnotationHash(fields)
}

func fmLinkTargets(fields map[string]any, keys ...string) []string {
	var out []string
	for _, key := range keys {
		out = append(out, frontmatter.StringList(fields, key)...)
	}
	return out
}

func marshalAnalysisEvidence(ranked []candidate, inbound []database.InboundEdge, siblings []string, mergeBodies map[string]string, entityPaths []string, validationContext string) string {
	fm := make(map[string]bool)
	full := make(map[string]bool)
	for _, c := range ranked {
		fm[c.doc.Path] = true
		// The candidate annotation includes shingle/embedding similarity;
		// these scores consume body semantics even when no target body is
		// included verbatim.
		if c.sim > 0 || c.rel > 0 || c.lexical > 0 {
			full[c.doc.Path] = true
		}
	}
	for path := range mergeBodies {
		full[path] = true
	}
	for _, path := range entityPaths {
		full[path] = true
	}
	delete(fm, "")
	delete(full, "")
	raw, _ := json.Marshal(analysisEvidence{
		Version: 3, Fm: slices.Sorted(maps.Keys(fm)), Full: slices.Sorted(maps.Keys(full)),
		InboundEdges: sortedInboundEdges(inbound), MergeBodies: slices.Sorted(maps.Keys(mergeBodies)),
		Siblings:          sortedUnique(siblings),
		ValidationContext: validationContext,
	})
	return string(raw)
}

func sortedInboundEdges(edges []database.InboundEdge) []database.InboundEdge {
	out := slices.Clone(edges)
	slices.SortFunc(out, func(a, b database.InboundEdge) int {
		if c := strings.Compare(a.SourcePath, b.SourcePath); c != 0 {
			return c
		}
		return strings.Compare(a.Kind, b.Kind)
	})
	return slices.CompactFunc(out, func(a, b database.InboundEdge) bool {
		return a.SourcePath == b.SourcePath && a.Kind == b.Kind
	})
}

func inboundEdgeSources(edges []database.InboundEdge) []string {
	sources := make([]string, 0, len(edges))
	for _, edge := range edges {
		sources = append(sources, edge.SourcePath)
	}
	return sortedUnique(sources)
}

func equalInboundEdges(a, b []database.InboundEdge) bool {
	a, b = sortedInboundEdges(a), sortedInboundEdges(b)
	return slices.Equal(a, b)
}

func minusInboundEdges(a, b []database.InboundEdge) []database.InboundEdge {
	remove := make(map[database.InboundEdge]bool, len(b))
	for _, edge := range b {
		remove[edge] = true
	}
	out := make([]database.InboundEdge, 0, len(a))
	for _, edge := range sortedInboundEdges(a) {
		if !remove[edge] {
			out = append(out, edge)
		}
	}
	return out
}

func sortedUnique(values []string) []string {
	out := slices.Clone(values)
	slices.Sort(out)
	return slices.Compact(out)
}

func parseAnalysisEvidenceRecord(raw string) (analysisEvidence, bool) {
	if raw == "" {
		return analysisEvidence{}, false
	}
	var ev analysisEvidence
	if json.Unmarshal([]byte(raw), &ev) != nil {
		return analysisEvidence{}, false
	}
	return ev, true
}

// parseAnalysisEvidence decodes the stored evidence sets. A missing or
// malformed value means the row predates evidence recording — callers fall
// back to the heuristic sweep.
func parseAnalysisEvidence(raw string) (fm, full map[string]bool, ok bool) {
	ev, ok := parseAnalysisEvidenceRecord(raw)
	if !ok {
		return nil, nil, false
	}
	fm = make(map[string]bool, len(ev.Fm))
	for _, p := range ev.Fm {
		fm[p] = true
	}
	full = make(map[string]bool, len(ev.Full))
	for _, p := range ev.Full {
		full[p] = true
	}
	return fm, full, true
}

// evidenceDependents sweeps for documents whose analysis context changed even
// though their own inputs did not. Documents with a recorded evidence set are
// invalidated exactly — a doc is re-analyzed only when a path its prompt
// actually consumed changed. Two seed sets apply: changedPaths covers
// full-semantic drift (body-level evidence); changedFmPaths covers frontmatter
// drift since the last analysis stamp (annotation-level evidence) — a linker
// sees a target's title/tags/summary, not its body. Documents without recorded
// evidence (predating the column) fall back to the conservative heuristic
// sweep until they are re-analyzed and stamped with their real evidence set.
func intersectsAfter(set map[string]bool, seeds map[string]int64, generation int64) bool {
	for path := range set {
		if seeds[path] > generation {
			return true
		}
	}
	return false
}

// sweepSeeds carries the derived change sets through the dependents sweep —
// classified once per run from the scan diff and the evidence generations,
// then consumed read-only per document by sweepDocument/isEvidenceDependent.
// Bundling them keeps the dependency arms named and the function signatures
// stable when a new seed kind appears.
type sweepSeeds struct {
	changed             map[string]bool                // semantic/body drift → body-level evidence
	annotationOnly      map[string]bool                // body/protected/graph unchanged; only title/summary/tags changed
	changedFm           map[string]bool                // frontmatter drift → annotation-level evidence
	changedNewFm        map[string]bool                // never-analyzed docs → heuristic-only seeds
	analysisPending     map[string]bool                // already in the direct queue
	directPaths         map[string]bool                // direct queue membership (dependent vs direct)
	inbound             map[string]bool                // linkers to fm-changed targets (legacy arm)
	inboundNew          map[string]bool                // linkers to brand-new targets
	related             map[string]embeddingTrigger    // embedding-projection neighbors → trigger doc
	entitySource        map[string]entitySourceTrigger // bounded entity projection
	removed             map[string]int64               // missing docs → removal generation
	removedInbound      map[string]int64               // linkers to removed targets → generation
	acknowledgeRemovals bool                           // real runs stamp; estimates only preview
}

// evidenceDependents sweeps for documents whose analysis context changed even
// though their own inputs did not. The changed/new/removed seeds are exact:
// docs with a recorded evidence set invalidate only on real evidence overlap,
// legacy rows keep the conservative heuristic sweep until they are stamped.
func (p *pipeline) evidenceDependents(docs []database.Document, acknowledgeRemovals bool) ([]database.Document, error) {
	changed, annotationOnly, changedFm, changedNewFm, analysisPending := p.pendingEvidencePaths(docs)
	seeds := &sweepSeeds{
		changed:             visiblePathSet(changed, p.visiblePaths),
		annotationOnly:      visiblePathSet(annotationOnly, p.visiblePaths),
		changedFm:           visiblePathSet(changedFm, p.visiblePaths),
		changedNewFm:        changedNewFm,
		analysisPending:     analysisPending,
		directPaths:         make(map[string]bool, len(docs)),
		acknowledgeRemovals: acknowledgeRemovals,
	}
	for _, doc := range docs {
		seeds.directPaths[doc.Path] = true
	}
	var err error
	seeds.removed, err = p.removedPaths()
	if err != nil {
		return nil, err
	}
	if len(seeds.changed) == 0 && len(seeds.changedFm) == 0 &&
		!p.needsRemovalSweep(p.removalGeneration) && !p.needsEvidenceFormatSweep() {
		return nil, nil
	}
	seeds.inbound, seeds.inboundNew, seeds.removedInbound, err = p.inboundMaps(seeds.changedFm, changedNewFm, seeds.removed)
	if err != nil {
		return nil, err
	}
	seeds.related = p.embeddingDependents(seeds.changed)
	seeds.entitySource, err = p.entitySourceDependents(seeds.changedFm, changedNewFm)
	if err != nil {
		return nil, err
	}
	var dependents []database.Document
	for _, doc := range p.allDocs {
		if p.ctx.Err() != nil {
			return nil, p.ctx.Err()
		}
		dependent, err := p.sweepDocument(doc, seeds)
		if err != nil {
			return nil, err
		}
		if dependent {
			dependents = append(dependents, doc)
		}
	}
	return dependents, nil
}

// needsEvidenceFormatSweep keeps the lazy v2-to-v3 evidence migration
// independent of unrelated file changes. Restamping unchanged prompt context
// is cheap; v2 rows whose rendered contradiction context changed are queued
// by recordedContextChanged.
func (p *pipeline) needsEvidenceFormatSweep() bool {
	for _, doc := range p.allDocs {
		if p.laneSHA(doc) == "" {
			continue
		}
		ev, ok := parseAnalysisEvidenceRecord(p.laneEvidenceJSON(doc))
		if ok && ev.Version == 2 {
			return true
		}
	}
	return false
}

func visiblePathSet(paths, visible map[string]bool) map[string]bool {
	filtered := make(map[string]bool)
	for path := range paths {
		if visible[path] {
			filtered[path] = true
		}
	}
	return filtered
}

func (p *pipeline) needsRemovalSweep(generation int64) bool {
	for _, doc := range p.allDocs {
		if doc.Status != "missing" && p.laneRemovalGeneration(doc) < generation {
			return true
		}
	}
	return false
}

// sweepDocument applies the seeds to one corpus document: it may mark the doc
// as an evidence-dependent for this run (forceAnalysis) and reports whether
// that marking was genuinely new work (not already a direct queue member).
// Independently it acknowledges the lane's removal generation once the doc is
// confirmed stable or unreachable.
func (p *pipeline) sweepDocument(doc database.Document, seeds *sweepSeeds) (bool, error) {
	if doc.Status == "missing" {
		return false, nil
	}
	seenGeneration := p.laneRemovalGeneration(doc)
	if !p.visiblePaths[doc.Path] {
		return false, p.acknowledgeRemoval(doc.Path, seenGeneration, seeds.acknowledgeRemovals)
	}
	if seeds.analysisPending[doc.Path] || p.isLanePending(doc) {
		return false, nil
	}
	dependent, detail, skip, err := p.isEvidenceDependent(&doc, seeds)
	if err != nil {
		return false, err
	}
	if skip {
		if !p.currentlyVisible(doc.Path) {
			return false, p.acknowledgeRemoval(doc.Path, seenGeneration, seeds.acknowledgeRemovals)
		}
		return false, nil
	}
	if !dependent || !p.currentlyVisible(doc.Path) {
		return false, p.acknowledgeRemoval(doc.Path, seenGeneration, seeds.acknowledgeRemovals)
	}
	p.emit(Progress{Path: doc.Path, Outcome: "dependent", Detail: detail})
	if p.depReasons == nil {
		p.depReasons = map[string]int{}
	}
	p.depReasons[dependentCategory(detail)]++
	p.depExplanations = append(p.depExplanations, p.explainDependent(doc, detail, seeds))
	p.forceAnalysis[doc.Path] = true
	return !seeds.directPaths[doc.Path], nil
}

// DependentTrigger exposes a seed-driven trigger with its ranking score when
// the arm computes one (entity-source rank/mentions/cosine/overlap and
// embedding-neighbor rank/cosine). Detail keeps the human-readable reason.
type DependentTrigger struct {
	Detail   string  `json:"detail"`
	Rank     int     `json:"rank,omitempty"`
	Mentions int     `json:"mentions,omitempty"`
	Cosine   float64 `json:"cosine,omitempty"`
	Overlap  float64 `json:"overlap,omitempty"`
}

// DependentExplanation says why one unchanged document is in the analysis
// queue. Cause is the primary class used by the dependent_reasons tally;
// Detail is the first-hit reason, naming the trigger path or edge delta.
// Triggers carries per-trigger rank and score details for the seed-driven
// arms when available. Also lists other seed-driven arms that would have
// selected the same document, so a note queued for two reasons is visible as
// such. Only arms that are cheap lookups on the sweep seeds are listed; the
// evidence-overlap arms stop at the first hit, so Also is a lower bound, not a
// full proof.
type DependentExplanation struct {
	Path            string             `json:"path"`
	Cause           string             `json:"cause"`
	Detail          string             `json:"detail"`
	EvidenceVersion int                `json:"evidence_version"`
	Triggers        []DependentTrigger `json:"triggers,omitempty"`
	Also            []string           `json:"also,omitempty"`
}

// explainDependent builds the per-document explanation for a document the
// sweep just selected. It reads the sweep seeds and the stored evidence only.
func (p *pipeline) explainDependent(doc database.Document, detail string, seeds *sweepSeeds) DependentExplanation {
	cause := dependentCategory(detail)
	ex := DependentExplanation{Path: doc.Path, Cause: cause, Detail: detail}
	if ev, ok := parseAnalysisEvidenceRecord(p.laneEvidenceJSON(doc)); ok {
		ex.EvidenceVersion = ev.Version
	}
	var others []string
	if seeds.inboundNew[doc.Path] {
		others = append(others, "new inbound reference")
	}
	if trigger, ok := seeds.entitySource[doc.Path]; ok {
		others = append(others, trigger.detail())
		ex.Triggers = append(ex.Triggers, DependentTrigger{
			Detail: trigger.detail(), Rank: trigger.rank, Mentions: trigger.mentions,
			Cosine: trigger.cosine, Overlap: trigger.overlap,
		})
	}
	if trigger, ok := seeds.related[doc.Path]; ok {
		others = append(others, trigger.detail())
		ex.Triggers = append(ex.Triggers, DependentTrigger{
			Detail: trigger.detail(), Rank: trigger.rank, Cosine: trigger.cosine,
		})
	}
	if seeds.removedInbound[doc.Path] > p.laneRemovalGeneration(doc) {
		others = append(others, "inbound reference removed")
	}
	for _, other := range others {
		if dependentCategory(other) != cause {
			ex.Also = append(ex.Also, other)
		}
	}
	return ex
}

// dependentCategory reduces a sweep reason to its cause class so run summaries
// can show why the queue grew, not just that it did.
func dependentCategory(detail string) string {
	if i := strings.IndexAny(detail, ":("); i > 0 {
		return strings.TrimSpace(detail[:i])
	}
	return detail
}

func (p *pipeline) acknowledgeRemoval(path string, seenGeneration int64, acknowledge bool) error {
	if !acknowledge || seenGeneration >= p.removalGeneration {
		return nil
	}
	return p.db.MarkRemovalChecked(p.ctx, path, p.external, p.removalGeneration)
}

// inboundMaps builds the linker sets for the sweep: sources linking to any
// frontmatter-changed target (legacy sweep), to new-seed targets only, and
// to newly removed targets.
func (p *pipeline) inboundMaps(changedFm, changedNewFm map[string]bool, removed map[string]int64) (inbound, inboundNew map[string]bool, removedInbound map[string]int64, err error) {
	inbound = make(map[string]bool)
	inboundNew = make(map[string]bool)
	removedInbound = make(map[string]int64)
	collect := func(targets map[string]bool, mark func(string)) error {
		for target := range targets {
			sources, err := p.db.InboundLinks(p.ctx, target)
			if err != nil {
				return err
			}
			for _, source := range sources {
				if p.visiblePaths[source] {
					mark(source)
				}
			}
		}
		return nil
	}
	if err := collect(changedFm, func(s string) { inbound[s] = true }); err != nil {
		return nil, nil, nil, err
	}
	if err := collect(changedNewFm, func(s string) { inboundNew[s] = true }); err != nil {
		return nil, nil, nil, err
	}
	for target, eventGeneration := range removed {
		sources, err := p.db.InboundLinks(p.ctx, target)
		if err != nil {
			return nil, nil, nil, err
		}
		for _, source := range sources {
			if p.visiblePaths[source] && eventGeneration > removedInbound[source] {
				removedInbound[source] = eventGeneration
			}
		}
	}
	return inbound, inboundNew, removedInbound, nil
}

// removedPaths returns currently missing paths and their monotonic deletion
// generations. The per-lane acknowledgement makes events idempotent across
// repeated runs and robust to clock adjustments or multiple scans.
func (p *pipeline) removedPaths() (map[string]int64, error) {
	removed := make(map[string]int64)
	docs, err := p.db.MissingDocuments(p.ctx)
	if err != nil {
		return nil, err
	}
	for _, doc := range docs {
		if doc.Generation <= p.removalGeneration {
			removed[doc.Path] = doc.Generation
		}
	}
	return removed, nil
}

// isEvidenceDependent decides whether an unchanged, non-pending doc must be
// re-analyzed because evidence it consumed (or would newly consume) drifted.
// Recorded evidence is exact; rows without a recording keep the conservative
// heuristic sweep. skip means the doc is unreadable or excluded from LLM
// context.

// recordedEvidenceLost is the cheap first pass of the dependents sweep: does
// any recorded relied-upon or displayed evidence path now resolve to a
// changed or removed seed? Returns the firing reason or "".
func recordedEvidenceLost(fmEv, fullEv map[string]bool, seeds *sweepSeeds, seenGeneration int64, exactEvidence, recorded bool) string {
	if exactEvidence {
		if p := firstHit(fullEv, seeds.changed); p != "" {
			return "consumed evidence changed: " + p
		}
		if p := firstHitAfter(fmEv, seeds.removed, seenGeneration); p != "" {
			return "candidate removed: " + p
		}
		if p := firstHitAfter(fullEv, seeds.removed, seenGeneration); p != "" {
			return "consumed evidence removed: " + p
		}
	}
	if recorded && !exactEvidence &&
		(intersectsAfter(fmEv, seeds.removed, seenGeneration) || intersectsAfter(fullEv, seeds.removed, seenGeneration)) {
		return "recorded evidence removed"
	}
	return ""
}

// isEvidenceDependent reports whether the doc's recorded context lost or
// gained relied-upon evidence — plus a human-readable reason and trigger for
// queue attribution ("why was this doc re-analyzed"). Displayed candidates
// (Fm) are not dependencies: they invalidate only on structural loss.
func (p *pipeline) isEvidenceDependent(doc *database.Document, seeds *sweepSeeds) (dep bool, detail string, skip bool, err error) {
	ev, recorded, err := p.evidenceRecord(doc, seeds)
	if err != nil {
		return false, "", false, err
	}
	fmEv := stringSet(ev.Fm)
	fullEv := stringSet(ev.Full)
	seenGeneration := p.laneRemovalGeneration(*doc)
	exactEvidence := recorded && ev.Version >= 2
	bookkeepingOnly := false
	if detail := recordedEvidenceLost(fmEv, fullEv, seeds, seenGeneration, exactEvidence, recorded); detail != "" {
		// A changed catalog/index body recorded as consumed merge evidence is
		// bookkeeping residue — catalogs are never merge targets, and their
		// recorded presence came from shared backlink boilerplate inflating
		// the shingle overlap. Restamp instead of paying a full analysis.
		if !exactEvidence || !p.catalogOnlyConsumedDrift(detail, fullEv, seeds) {
			return true, detail, false, nil
		}
		bookkeepingOnly = true
	}
	content, err := scanner.ReadDocument(p.c, doc.Path)
	if err != nil {
		return false, "", true, nil
	}
	fm, _, err := frontmatter.Parse(content)
	if err != nil || frontmatter.NoLLMContext(fm) {
		return false, "", true, nil
	}
	if exactEvidence {
		dep, detail, bk, err := p.exactEvidenceDependent(doc, fm, content, ev, fmEv, fullEv, bookkeepingOnly, seeds)
		if err != nil {
			return false, "", false, err
		}
		if dep {
			return true, detail, false, nil
		}
		if err := p.restampBookkeepingOnly(doc, bk, seeds); err != nil {
			return false, "", false, err
		}
		return false, "", false, nil
	}
	if recorded {
		// Older evidence flattened candidates and inbound links together.
		// Recover clear newly-added inbound paths, but do not interpret every
		// old candidate path as proof that its body was injected.
		source, err := p.legacyInboundAdded(doc.Path, fmEv)
		if err != nil {
			return false, "", false, err
		}
		if source != "" {
			return true, "new inbound reference (legacy evidence): " + source, false, nil
		}
	}
	if seeds.inbound[doc.Path] {
		return true, "inbound evidence changed", false, nil
	}
	if seeds.removedInbound[doc.Path] > seenGeneration {
		return true, "inbound reference removed", false, nil
	}
	if trigger, ok := seeds.entitySource[doc.Path]; ok {
		return true, trigger.detail(), false, nil
	}
	if p := firstHitAfter(stringSet(fmLinkTargets(fm, "related", "contradicted_by", "links")), seeds.removed, seenGeneration); p != "" {
		return true, "linked document removed: " + p, false, nil
	}
	if hit, detail, _ := p.dependsOnChangedEvidence(*doc, fm, content, seeds.changed, seeds.changedFm, seeds.related, nil); hit {
		return true, detail, false, nil
	}
	return false, "", false, nil
}

// exactEvidenceDependent checks exact recorded context and bounded projection
// arms for one document. It reports a full-analysis dependent or whether the
// document only needs deterministic bookkeeping restamp.
func (p *pipeline) exactEvidenceDependent(doc *database.Document, fm map[string]any, content string, ev analysisEvidence, fmEv, fullEv map[string]bool, bookkeepingOnly bool, seeds *sweepSeeds) (bool, string, bool, error) {
	contextChanged, detail, inboundBookkeeping, err := p.recordedContextChanged(doc, fm, content, ev)
	if err != nil {
		return false, "", false, err
	}
	if contextChanged {
		return true, detail, false, nil
	}
	bookkeepingOnly = bookkeepingOnly || inboundBookkeeping
	// An annotation-only source changes candidate title/summary/tags but not
	// body/protected/graph context. Consumers restamp deterministic evidence
	// rather than paying for a full model pass.
	if firstHit(fmEv, seeds.annotationOnly) != "" || firstHit(fullEv, seeds.annotationOnly) != "" {
		bookkeepingOnly = true
	}
	// New seeds and semantic projections model evidence the prompt would
	// newly cite; persisted evidence cannot contain it yet.
	if seeds.inboundNew[doc.Path] {
		return true, "new inbound reference", false, nil
	}
	if trigger, ok := seeds.entitySource[doc.Path]; ok {
		if seeds.annotationOnly[trigger.source] {
			bookkeepingOnly = true
		} else {
			return true, trigger.detail(), false, nil
		}
	}
	if hit, detail, annotationOnlyHit := p.dependsOnChangedEvidence(*doc, fm, content, seeds.changed, seeds.changedNewFm, seeds.related, seeds.annotationOnly); hit {
		return true, detail, false, nil
	} else if annotationOnlyHit {
		bookkeepingOnly = true
	}
	return false, "", bookkeepingOnly, nil
}

// evidenceRecord returns the stored analysis evidence for doc, reconstructing
// and persisting an exact record for analyzed docs that predate evidence
// recording. Estimates evaluate the same reconstruction without writing.
func (p *pipeline) evidenceRecord(doc *database.Document, seeds *sweepSeeds) (analysisEvidence, bool, error) {
	ev, recorded := parseAnalysisEvidenceRecord(p.laneEvidenceJSON(*doc))
	if recorded || p.laneSHA(*doc) == "" {
		return ev, recorded, nil
	}
	fresh, err := p.restampDoc(*doc)
	if err != nil || fresh == "" {
		return ev, false, err
	}
	ev, _ = parseAnalysisEvidenceRecord(fresh)
	if seeds.acknowledgeRemovals {
		if err := p.db.RestampEvidence(p.ctx, doc.Path, p.external, fresh, p.removalGeneration); err != nil {
			return ev, true, err
		}
	}
	return ev, true, nil
}

// catalogOnlyConsumedDrift reports whether the recorded-loss detail is a
// consumed-evidence change whose every changed path is a catalog/index page.
func (p *pipeline) catalogOnlyConsumedDrift(detail string, fullEv map[string]bool, seeds *sweepSeeds) bool {
	hit := firstHit(fullEv, seeds.changed)
	return hit != "" && detail == "consumed evidence changed: "+hit && p.onlyCatalogs(fullEv, seeds.changed)
}

func (p *pipeline) legacyInboundAdded(path string, oldEvidence map[string]bool) (string, error) {
	inbound, err := p.llmVisibleInbound(path)
	if err != nil {
		return "", err
	}
	for _, source := range slices.Sorted(maps.Keys(stringSet(inbound))) {
		if !oldEvidence[source] {
			return source, nil
		}
	}
	return "", nil
}

func (p *pipeline) recordedContextChanged(doc *database.Document, fm map[string]any, content string, ev analysisEvidence) (changed bool, detail string, bookkeepingOnly bool, err error) {
	inbound, err := p.llmVisibleInboundEdges(doc.Path)
	if err != nil {
		return false, "", false, err
	}
	if ev.Version < 3 {
		oldPaths := sortedUnique(ev.Inbound)
		currentPaths := inboundEdgeSources(inbound)
		addedPaths := minusStrings(currentPaths, oldPaths)
		removedPaths := minusStrings(oldPaths, currentPaths)
		switch {
		case len(addedPaths) > 0 || len(removedPaths) > 0:
			if len(removedPaths) == 0 {
				added := edgesForSources(inbound, addedPaths)
				bookkeepingOnly, err = p.inboundAdditionsAreAppliedEdges(doc.Path, added)
				if err != nil {
					return false, "", false, err
				}
			}
			if !bookkeepingOnly {
				return true, inboundPathDeltaDetail(addedPaths, removedPaths), false, nil
			}
		case hasInboundKind(inbound, "contradicted_by"):
			// V2 prompts showed paths only. Adding the contradiction kind to
			// this prompt is a real context change and needs one analysis.
			return true, "inbound contradiction context upgraded", false, nil
		default:
			// The rendered path list is unchanged. Restamp v3 evidence without
			// recalculation; old rows cannot prove that removed paths were
			// body-only, so any path loss takes the conservative branch above.
			bookkeepingOnly = true
		}
	} else if !equalInboundEdges(ev.InboundEdges, inbound) {
		added := minusInboundEdges(inbound, ev.InboundEdges)
		removed := minusInboundEdges(ev.InboundEdges, inbound)
		if len(added) > 0 && len(removed) == 0 {
			bookkeepingOnly, err = p.inboundAdditionsAreAppliedEdges(doc.Path, added)
			if err != nil {
				return false, "", false, err
			}
		}
		if !bookkeepingOnly {
			return true, inboundEdgeDeltaDetail(added, removed), false, nil
		}
	}
	siblings, err := scanner.SiblingFiles(p.c, doc.Path)
	if err != nil {
		return false, "", false, err
	}
	// Only a recorded sibling disappearing is provable context loss (deleted,
	// renamed, or now-mentioned). A newly added sibling is merely a candidate
	// the prompt might newly cite — relevance, not adjacency, decides that, so
	// additions are projected through the semantic arms below instead of
	// refreshing every neighbor in the directory.
	_, siblingPaths := siblingContext(siblings, content)
	rendered := stringSet(siblingPaths)
	for _, s := range ev.Siblings {
		if !rendered[s] {
			return true, "sibling removed: " + s, false, nil
		}
	}
	if ev.ValidationContext != frontmatterContext(*doc, fm, p.knownDocs) {
		return true, "validation context changed", false, nil
	}
	return false, "", bookkeepingOnly, nil
}

func edgesForSources(edges []database.InboundEdge, sources []string) []database.InboundEdge {
	wanted := stringSet(sources)
	out := make([]database.InboundEdge, 0, len(edges))
	for _, edge := range edges {
		if wanted[edge.SourcePath] {
			out = append(out, edge)
		}
	}
	return sortedInboundEdges(out)
}

func hasInboundKind(edges []database.InboundEdge, kind string) bool {
	for _, edge := range edges {
		if edge.Kind == kind {
			return true
		}
	}
	return false
}

func inboundPathDeltaDetail(added, removed []string) string {
	return "inbound links changed (+" + strings.Join(added, ",") +
		" -" + strings.Join(removed, ",") + ")"
}

func inboundEdgeDeltaDetail(added, removed []database.InboundEdge) string {
	label := func(edges []database.InboundEdge) string {
		values := make([]string, 0, len(edges))
		for _, edge := range sortedInboundEdges(edges) {
			values = append(values, edge.SourcePath+"["+edge.Kind+"]")
		}
		return strings.Join(values, ",")
	}
	return "inbound graph edges changed (+" + label(added) + " -" + label(removed) + ")"
}

// restampBookkeepingOnly rebuilds the evidence record when the sweep's only
// context delta was bookkeeping residue — a self-healing migration for
// records written under an older inbound contract, so the noise cannot
// requeue the document on every later sweep. Estimates preview the same
// verdict without writing.
func (p *pipeline) restampBookkeepingOnly(doc *database.Document, bookkeepingOnly bool, seeds *sweepSeeds) error {
	if !bookkeepingOnly {
		return nil
	}
	fresh, err := p.restampDoc(*doc)
	if err != nil {
		return err
	}
	if fresh != "" && seeds.acknowledgeRemovals {
		return p.db.RestampEvidence(p.ctx, doc.Path, p.external, fresh, p.removalGeneration)
	}
	return nil
}

// onlyCatalogs reports whether every changed document recorded in ev is a
// catalog/index page — bookkeeping consumption, never merge evidence.
func (p *pipeline) onlyCatalogs(ev map[string]bool, changed map[string]bool) bool {
	for path := range ev {
		if changed[path] && !p.catalogDocs[path] {
			return false
		}
	}
	return true
}

// inboundAdditionsAreAppliedEdges reports whether every newly inbound edge is
// a current, reviewed `related` edge. Contradictions and unproven additions
// stay on the full-analysis path.
func (p *pipeline) inboundAdditionsAreAppliedEdges(target string, added []database.InboundEdge) (bool, error) {
	for _, edge := range added {
		if edge.Kind != "related" {
			return false, nil
		}
		reviewed, err := p.db.AppliedGraphEdgeExists(p.ctx, edge.SourcePath, target, edge.Kind)
		if err != nil {
			return false, err
		}
		if !reviewed {
			return false, nil
		}
	}
	return len(added) > 0, nil
}

func equalStrings(a, b []string) bool {
	return slices.Equal(sortedUnique(a), sortedUnique(b))
}

// firstHit returns a deterministic member of set present in seeds, or "".
func firstHit(set, seeds map[string]bool) string {
	for _, p := range slices.Sorted(maps.Keys(set)) {
		if seeds[p] {
			return p
		}
	}
	return ""
}

// firstHitAfter is firstHit for generation-stamped seed maps.
func firstHitAfter(set map[string]bool, seeds map[string]int64, generation int64) string {
	for _, p := range slices.Sorted(maps.Keys(set)) {
		if seeds[p] > generation {
			return p
		}
	}
	return ""
}

// minusStrings returns the sorted members of a absent from b.
func minusStrings(a, b []string) []string {
	bs := stringSet(b)
	out := []string{}
	for _, v := range a {
		if !bs[v] {
			out = append(out, v)
		}
	}
	return sortedUnique(out)
}

func stringSet(values []string) map[string]bool {
	set := make(map[string]bool, len(values))
	for _, value := range values {
		if value != "" {
			set[value] = true
		}
	}
	return set
}

// embeddingEvidenceFloor returns the evidenceFloorQuantile cosine of the
// sampled document-pair distribution under the live embedding model — the
// per-run calibration of "unusually close." A zero floor (sparse or tiny
// corpus) degrades gracefully to a pure top-k neighborhood.
func (p *pipeline) embeddingEvidenceFloor() float64 {
	paths := slices.Sorted(maps.Keys(p.embeds))
	n := len(paths)
	if n < 4 {
		return 0
	}
	total := n * (n - 1) / 2
	stride := max(1, total/evidenceFloorSamplePairs)
	scores := make([]float64, 0, min(evidenceFloorSamplePairs, total))
	idx := 0
	for i := 0; i < n; i++ {
		for j := i + 1; j < n; j++ {
			if idx%stride == 0 {
				scores = append(scores, similarity.Cosine(p.embeds[paths[i]], p.embeds[paths[j]]))
			}
			idx++
		}
	}
	if len(scores) == 0 {
		return 0
	}
	slices.Sort(scores)
	return scores[int(evidenceFloorQuantile*float64(len(scores)-1))]
}

// embeddingTrigger names the changed source document that selected an
// embedding neighbor, with the neighbor's rank within that source's hits and
// its cosine score.
type embeddingTrigger struct {
	source string
	rank   int
	cosine float64
}

func (trigger embeddingTrigger) detail() string {
	return "embedding neighbor changed: " + trigger.source
}

// embeddingDependents returns the documents unusually close to a changed
// document under the live embedding model: each changed document contributes
// at most its evidenceNeighborLimit nearest neighbors, and only those that
// also clear the corpus-calibrated floor. Rank plus calibration keeps the
// sweep selective across embedding models with very different cosine
// distributions — under the old absolute threshold a dense model flagged a
// quarter of all pairs and re-analyzed nearly the whole repository.
func (p *pipeline) embeddingDependents(changed map[string]bool) map[string]embeddingTrigger {
	related := map[string]embeddingTrigger{}
	floor := p.embeddingEvidenceFloor()
	type neighbor struct {
		path  string
		score float64
	}
	for _, path := range slices.Sorted(maps.Keys(changed)) {
		emb := p.embeds[path]
		if len(emb) == 0 {
			continue
		}
		var hits []neighbor
		for other, otherEmb := range p.embeds {
			if other == path {
				continue
			}
			if c := similarity.Cosine(emb, otherEmb); c >= floor {
				hits = append(hits, neighbor{other, c})
			}
		}
		slices.SortFunc(hits, func(a, b neighbor) int {
			if c := cmp.Compare(b.score, a.score); c != 0 {
				return c
			}
			return cmp.Compare(a.path, b.path)
		})
		for i := 0; i < len(hits) && i < evidenceNeighborLimit; i++ {
			if _, exists := related[hits[i].path]; exists {
				continue
			}
			related[hits[i].path] = embeddingTrigger{source: path, rank: i + 1, cosine: hits[i].score}
		}
	}
	return related
}

type entitySourceTrigger struct {
	source   string
	reason   string
	rank     int
	mentions int
	cosine   float64
	overlap  float64
}

func (trigger entitySourceTrigger) detail() string {
	return trigger.reason + ": " + trigger.source
}

type entitySourceHit struct {
	path     string
	mentions int
	related  float64
	overlap  float64
	reason   string
}

// entitySourceDependents bounds this speculative projection like the
// embedding-neighbor arm. Only prompt-visible entity candidates qualify, and
// each changed alias source selects its most relevant consumers.
func (p *pipeline) entitySourceDependents(changedFm, changedNewFm map[string]bool) (map[string]entitySourceTrigger, error) {
	sources := p.changedEntitySources(changedFm, changedNewFm)
	if len(sources) == 0 {
		return nil, nil
	}
	hits, err := p.collectEntitySourceHits(sources, sources)
	if err != nil {
		return nil, err
	}
	return selectEntitySourceDependents(hits, p.sigs, p.embeds), nil
}

func (p *pipeline) changedEntitySources(sets ...map[string]bool) map[string]bool {
	sources := make(map[string]bool)
	for _, set := range sets {
		for source := range set {
			if p.visiblePaths[source] {
				sources[source] = true
			}
		}
	}
	return sources
}

func (p *pipeline) collectEntitySourceHits(sources, entityPaths map[string]bool) (map[string]map[string]entitySourceHit, error) {
	bySource := make(map[string]map[string]entitySourceHit)
	for _, doc := range p.allDocs {
		if err := p.ctx.Err(); err != nil {
			return nil, err
		}
		if doc.Status == "missing" || p.isLanePending(doc) || !p.visiblePaths[doc.Path] {
			continue
		}
		content, err := scanner.ReadDocument(p.c, doc.Path)
		if err != nil {
			continue
		}
		fm, _, err := frontmatter.Parse(content)
		if err != nil || frontmatter.NoLLMContext(fm) {
			continue
		}
		mentions := p.entities.matches(doc.Path, content)
		if len(mentions) == 0 {
			continue
		}
		visible, err := visibleEntityCandidateSet(p, doc, fm, content, mentions)
		if err != nil {
			return nil, err
		}
		for _, mention := range mentions {
			if !visible[mention.path] {
				continue
			}
			if entityPaths[mention.path] {
				addEntitySourceHit(bySource, mention.path, doc.Path, "entity evidence changed")
			}
			for _, source := range mention.sourcePaths {
				if !sources[source] || source == mention.path {
					continue
				}
				addEntitySourceHit(bySource, source, doc.Path, "entity source changed")
			}
		}
	}
	return bySource, nil
}

func selectEntitySourceDependents(bySource map[string]map[string]entitySourceHit, sigs map[string][]uint64, embeds map[string][]float32) map[string]entitySourceTrigger {
	selected := make(map[string]entitySourceTrigger)
	for _, source := range slices.Sorted(maps.Keys(bySource)) {
		targets := bySource[source]
		sourceSig := sigs[source]
		sourceEmbedding := embeds[source]
		hits := make([]entitySourceHit, 0, len(targets))
		for path, hit := range targets {
			hit.related = similarity.Cosine(embeds[path], sourceEmbedding)
			hit.overlap = similarity.Estimate(sigs[path], sourceSig)
			hits = append(hits, hit)
		}
		slices.SortFunc(hits, func(a, b entitySourceHit) int {
			if c := cmp.Compare(b.mentions, a.mentions); c != 0 {
				return c
			}
			if c := cmp.Compare(b.related, a.related); c != 0 {
				return c
			}
			if c := cmp.Compare(b.overlap, a.overlap); c != 0 {
				return c
			}
			return cmp.Compare(a.path, b.path)
		})
		for i := 0; i < len(hits) && i < evidenceNeighborLimit; i++ {
			if _, exists := selected[hits[i].path]; !exists {
				selected[hits[i].path] = entitySourceTrigger{
					source: source, reason: hits[i].reason, rank: i + 1,
					mentions: hits[i].mentions, cosine: hits[i].related, overlap: hits[i].overlap,
				}
			}
		}
	}
	return selected
}

func addEntitySourceHit(bySource map[string]map[string]entitySourceHit, source, target, reason string) {
	if bySource[source] == nil {
		bySource[source] = make(map[string]entitySourceHit)
	}
	hit := bySource[source][target]
	hit.path = target
	hit.mentions++
	if hit.reason == "" || reason == "entity evidence changed" {
		hit.reason = reason
	}
	bySource[source][target] = hit
}

func (p *pipeline) dependsOnChangedEvidence(doc database.Document, fm map[string]any, content string, changed, changedFm map[string]bool, related map[string]embeddingTrigger, annotationOnly map[string]bool) (bool, string, bool) {
	annotationOnlyHit := false
	for _, target := range frontmatter.GraphLinkTargets(fm) {
		if t := filepath.ToSlash(strings.TrimSpace(target)); changedFm[t] {
			if annotationOnly[t] {
				annotationOnlyHit = true
				continue
			}
			return true, "linked evidence changed: " + t, false
		}
	}
	if trigger, ok := related[doc.Path]; ok {
		return true, trigger.detail(), false
	}
	docSignature := p.sigs[doc.Path]
	if len(docSignature) == 0 {
		docSignature = similarity.Signature(content)
	}
	for _, path := range slices.Sorted(maps.Keys(changed)) {
		if similarity.Estimate(docSignature, p.sigs[path]) >= overlapThreshold {
			return true, "content overlap: " + path, annotationOnlyHit
		}
	}
	return false, "", annotationOnlyHit
}

// visibleEntityCandidateSet limits source fan-out to entity hints that reach
// this document's top-k prompt candidate list. Alias sources outside that
// list cannot affect the generated prompt and need no analysis.
func visibleEntityCandidateSet(p *pipeline, doc database.Document, fm map[string]any, content string, mentions []entityMention) (map[string]bool, error) {
	mentionsByPath := make(map[string][]entityMention)
	for _, mention := range mentions {
		mentionsByPath[mention.path] = append(mentionsByPath[mention.path], mention)
	}
	docSig := p.sigs[doc.Path]
	if len(docSig) == 0 {
		docSig = similarity.Signature(content)
	}
	lexical, err := p.db.SearchCandidateRanks(p.ctx, content, doc.Path, lexicalCandidatePool)
	if err != nil {
		return nil, err
	}
	ranked := rankCandidates(
		doc.Path, fm, visibleCandidates(doc.Path, p.allDocs, p.visiblePaths),
		docSig, p.sigs, p.embeds[doc.Path], p.embeds, mentionsByPath, lexical, candidateLimit,
	)
	visible := make(map[string]bool, len(ranked))
	for _, candidate := range ranked {
		if p.currentlyVisible(candidate.doc.Path) && len(candidate.mentions) > 0 {
			visible[candidate.doc.Path] = true
		}
	}
	return visible, nil
}

// RestampAppliedEvidence rebuilds the deterministic evidence record for
// frontmatter-only applies without calling a model. The applied file's
// semantic body is unchanged, but its own validation context (for example a
// removed invalid related target) or candidate context can differ from the
// stored record; rebuilding avoids requeueing the applied note as a dependent.
// Only the local evidence lane is restamped because apply restamps the local
// analyzed_* lineage.
func RestampAppliedEvidence(ctx context.Context, c config.Config, db *database.DB, paths []string) error {
	if len(paths) == 0 {
		return nil
	}
	models, err := resolveRunModels(c, RunOptions{})
	if err != nil {
		// Evidence reconstruction is local and deterministic; a missing model
		// configuration must not block apply's restamp.
		models = runModels{embed: c.OllamaEmbedModel}
	}
	p := newPipeline(ctx, c, db, Generators{}, RunOptions{}, models, false)
	if err := p.loadCorpus(); err != nil {
		return err
	}
	generation, err := db.RemovalGeneration(ctx)
	if err != nil {
		return err
	}
	byPath := make(map[string]database.Document, len(p.allDocs))
	for _, doc := range p.allDocs {
		byPath[doc.Path] = doc
	}
	unique := make(map[string]bool, len(paths))
	for _, path := range paths {
		unique[path] = true
	}
	for _, rel := range slices.Sorted(maps.Keys(unique)) {
		doc, ok := byPath[rel]
		if !ok || doc.Status == "missing" {
			continue
		}
		fresh, err := p.restampDoc(doc)
		if err != nil {
			return err
		}
		if fresh == "" {
			continue
		}
		if err := db.RestampEvidence(ctx, rel, false, fresh, generation); err != nil {
			return err
		}
	}
	return nil
}

// RestampEvidence rebuilds v2 evidence records for analyzed rows that lack
// them — the knowledge migration for deployments upgraded before evidence
// recording existed. Deterministic context (ranked candidates, inbound
// links, unmentioned siblings, entity paths, validation context) is
// reconstructed exactly; merge bodies are model-chosen and not
// reconstructable, so they are omitted — the scored candidates already in
// Full keep the bias toward refresh, never toward missed invalidation.
// Rows also acknowledge the current removal generation so historical
// deletions do not re-fire. No model calls.
func RestampEvidence(ctx context.Context, c config.Config, db *database.DB, opts RunOptions) (int, error) {
	models, err := resolveRunModels(c, opts)
	if err != nil {
		return 0, err
	}
	p := newPipeline(ctx, c, db, Generators{}, opts, models, false)
	if err := p.loadCorpus(); err != nil {
		return 0, err
	}
	generation, err := db.RemovalGeneration(ctx)
	if err != nil {
		return 0, err
	}
	restamped := 0
	for _, doc := range p.allDocs {
		if p.laneEvidenceJSON(doc) != "" || p.laneSHA(doc) == "" || !p.visiblePaths[doc.Path] {
			continue
		}
		ev, err := p.restampDoc(doc)
		if err != nil {
			return restamped, err
		}
		if ev == "" {
			continue
		}
		if err := db.RestampEvidence(ctx, doc.Path, p.external, ev, generation); err != nil {
			return restamped, err
		}
		restamped++
	}
	return restamped, nil
}

// restampDoc reconstructs a v3 evidence record for one analyzed document.
// Evidence is local bookkeeping — paths and edge kinds, never content — so
// it is rebuilt even for no_llm_context documents; only unreadable or
// unparseable files return "", where callers keep their fallback path.
func (p *pipeline) restampDoc(doc database.Document) (string, error) {
	content, err := scanner.ReadDocument(p.c, doc.Path)
	if err != nil {
		return "", nil
	}
	fm, _, err := frontmatter.Parse(content)
	if err != nil {
		return "", nil
	}
	docSig := p.sigs[doc.Path]
	if len(docSig) == 0 {
		docSig = similarity.Signature(content)
	}
	mentionsByPath := make(map[string][]entityMention)
	for _, mention := range p.entities.matches(doc.Path, content) {
		mentionsByPath[mention.path] = append(mentionsByPath[mention.path], mention)
	}
	lexical, err := p.db.SearchCandidateRanks(p.ctx, content, doc.Path, lexicalCandidatePool)
	if err != nil {
		return "", err
	}
	ranked := rankCandidates(doc.Path, fm, visibleCandidates(doc.Path, p.allDocs, p.visiblePaths), docSig, p.sigs, p.embeds[doc.Path], p.embeds, mentionsByPath, lexical, candidateLimit)
	ranked = slices.DeleteFunc(ranked, func(c candidate) bool { return !p.currentlyVisible(c.doc.Path) })
	_, mergeBodies := p.mergeContext(ranked)
	inbound, err := p.llmVisibleInboundEdges(doc.Path)
	if err != nil {
		return "", err
	}
	siblings, err := scanner.SiblingFiles(p.c, doc.Path)
	if err != nil {
		return "", err
	}
	_, siblingPaths := siblingContext(siblings, content)
	_, entityPaths := entityEvidenceContext(p.c, ranked)
	return withOwnEvidenceProjection(marshalAnalysisEvidence(ranked, inbound, siblingPaths, mergeBodies, entityPaths, frontmatterContext(doc, fm, p.knownDocs)), doc, fm), nil
}
