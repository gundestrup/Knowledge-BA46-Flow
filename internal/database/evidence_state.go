// The evidence-state table carries the monotonic removal/reference-topology
// generation that the dependents sweep acknowledges per lane. Deletions and
// link-graph changes bump it; analysis lanes stamp the generation they saw.
package database

import (
	"context"
	"database/sql"
	"encoding/json"
)

// bumpEvidenceGeneration advances the shared evidence generation inside an
// existing transaction — one event per batch of missing docs, reference
// topology changes, or rename retargets.
func bumpEvidenceGeneration(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, `UPDATE evidence_state SET removal_generation=removal_generation+1 WHERE id=1`)
	return err
}

// MissingDocument is a tombstone with the monotonic generation at which it
// disappeared. The generation survives repeated scans and clock adjustments.
type MissingDocument struct {
	Path       string
	Generation int64
}

// MissingDocuments returns all currently missing paths with a removal event.
// Consumers compare each event's generation with their own lane's last
// completed sweep, making deletion propagation idempotent and retryable.
func (d *DB) MissingDocuments(ctx context.Context) ([]MissingDocument, error) {
	rows, err := d.QueryContext(ctx, `SELECT path,missing_generation FROM documents WHERE status='missing' AND missing_generation>0`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MissingDocument
	for rows.Next() {
		var doc MissingDocument
		if err := rows.Scan(&doc.Path, &doc.Generation); err != nil {
			return nil, err
		}
		out = append(out, doc)
	}
	return out, rows.Err()
}

// RemovalGeneration returns the latest monotonic evidence-event generation.
// The SQLite column name is historical; it advances for deletions and
// reference-topology changes.
func (d *DB) RemovalGeneration(ctx context.Context) (int64, error) {
	var generation int64
	err := d.QueryRowContext(ctx, `SELECT removal_generation FROM evidence_state WHERE id=1`).Scan(&generation)
	return generation, err
}

// NeedsRemovalSweep reports whether a visible document in the selected
// analysis lane has not yet checked evidence events through the current
// generation.
func (d *DB) NeedsRemovalSweep(ctx context.Context, external bool) (bool, error) {
	seenCol := "seen_removal_generation"
	if external {
		seenCol = "seen_external_removal_generation"
	}
	var needed bool
	err := d.QueryRowContext(ctx, `SELECT EXISTS(
SELECT 1 FROM documents d CROSS JOIN evidence_state s
WHERE d.status<>'missing' AND d.`+seenCol+`<s.removal_generation
)`).Scan(&needed) // #nosec G202 -- seenCol is selected from fixed internal column names only.
	return needed, err
}

// MarkRemovalChecked advances one document's lane-local evidence sweep without
// touching its analysis stamp. It is only used after proving the document did
// not consume evidence affected by the new generation.
func (d *DB) MarkRemovalChecked(ctx context.Context, path string, external bool, generation int64) error {
	seenCol := "seen_removal_generation"
	if external {
		seenCol = "seen_external_removal_generation"
	}
	_, err := d.ExecContext(ctx, `UPDATE documents SET `+seenCol+`=MAX(`+seenCol+`,?) WHERE path=?`, generation, path) // #nosec G202 -- seenCol is selected from fixed internal column names only.
	return err
}

// RestampEvidence writes a reconstructed v2 evidence record and acknowledges
// the current removal generation in one update — the no-LLM migration for
// rows analyzed before evidence recording existed.
func (d *DB) RestampEvidence(ctx context.Context, path string, external bool, evidence string, generation int64) error {
	col, genCol := "analysis_evidence_json", "seen_removal_generation"
	if external {
		col, genCol = "external_analysis_evidence_json", "seen_external_removal_generation"
	}
	_, err := d.ExecContext(ctx, `UPDATE documents SET `+col+`=?,`+genCol+`=? WHERE path=?`, evidence, generation, path) // #nosec G202 NOSONAR -- lane columns are fixed strings, values bound
	return err
}

// MarkAppliedCurrent stamps a just-applied document as analyzed at its
// post-apply fingerprints: the file on disk equals the pipeline's product,
// so it must not re-pend, and its fm drift must not seed dependents. It
// reports whether the analysis lineage was restamped (the body was unchanged).
func (d *DB) MarkAppliedCurrent(ctx context.Context, path string) (bool, error) {
	tx, err := d.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	// seen_fm always follows the applied write (fm drift was ours — never a
	// dependent seed). Normal analysis stores the raw canonical frontmatter
	// hash, so keep the same representation here.
	if _, err := tx.ExecContext(ctx, `UPDATE documents SET seen_fm_sha256=fm_sha256 WHERE path=?`, path); err != nil {
		return false, err
	}
	// analyzed/seen_body only catch up when the raw body is unchanged — a body
	// edit is real new content that stays pending. Compare raw body hashes to
	// match SaveAnalysis's stored seen_body_sha256 representation.
	result, err := tx.ExecContext(ctx, `UPDATE documents SET analyzed_sha256=analysis_input_sha256,
		analyzed_semantic_sha256=semantic_sha256, seen_body_sha256=body_sha256,
		status='analyzed', last_error=''
		WHERE path=? AND seen_body_sha256=body_sha256`, path)
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	current := n > 0
	// Reflect applied metadata in the stored display fields when the
	// frontmatter carries values; do not erase model-derived summary when the
	// applied file has no summary field.
	var fmJSON string
	if err := tx.QueryRowContext(ctx, `SELECT frontmatter_json FROM documents WHERE path=?`, path).Scan(&fmJSON); err == nil && fmJSON != "" {
		var fields map[string]any
		if json.Unmarshal([]byte(fmJSON), &fields) == nil {
			if title, ok := fields["title"].(string); ok {
				if _, err := tx.ExecContext(ctx, `UPDATE documents SET title=? WHERE path=?`, title, path); err != nil {
					return false, err
				}
			}
			if summary, ok := fields["summary"].(string); ok {
				if _, err := tx.ExecContext(ctx, `UPDATE documents SET summary=? WHERE path=?`, summary, path); err != nil {
					return false, err
				}
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	return current, nil
}
