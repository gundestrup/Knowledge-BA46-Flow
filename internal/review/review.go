// Package review handles the human decision step (list/interactive review/
// accept/reject) and applies accepted suggestions to the filesystem.
package review

import (
	"bufio"
	"cmp"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"knowledge-ba46-flow/internal/config"
	"knowledge-ba46-flow/internal/database"
	"knowledge-ba46-flow/internal/frontmatter"
	"knowledge-ba46-flow/internal/mcppolicy"
	"knowledge-ba46-flow/internal/paths"
	"knowledge-ba46-flow/internal/proposal"
	"knowledge-ba46-flow/internal/scanner"
	"knowledge-ba46-flow/internal/serverimpact"
)

// List prints pending suggestions non-interactively (id, action, confidence,
// source file, target, reason).
func List(ctx context.Context, db *database.DB) error {
	sugs, err := db.PendingSuggestions(ctx)
	if err != nil {
		return err
	}
	if len(sugs) == 0 {
		fmt.Println("No pending suggestions.")
		return nil
	}
	for _, s := range sugs {
		fmt.Printf("\n#%d [%s %.0f%%]\n  file: %s\n  target: %s\n  reason: %s\n",
			s.ID, s.Action, s.Confidence*100, s.DocumentPath, cmp.Or(s.TargetPath, "-"), s.Reason)
	}
	return nil
}

// Interactive walks each pending suggestion and prompts per item:
// y/yes = accept, n/no = reject, q = quit, anything else = skip
// (leaves it pending for next time).
func Interactive(ctx context.Context, db *database.DB) error {
	return interactive(ctx, db, db.Decide)
}

func interactive(ctx context.Context, db *database.DB, decide func(context.Context, int64, string, string) error) error {
	sugs, err := db.PendingSuggestions(ctx)
	if err != nil {
		return err
	}
	in := bufio.NewScanner(os.Stdin)
	for _, s := range sugs {
		fmt.Printf("\n#%d [%s %.0f%%]\nfile: %s\ntarget: %s\nreason: %s\nAccept [y], reject [n], skip [s], quit [q]: ",
			s.ID, s.Action, s.Confidence*100, s.DocumentPath, cmp.Or(s.TargetPath, "-"), s.Reason)
		if !in.Scan() {
			break
		}
		switch strings.ToLower(strings.TrimSpace(in.Text())) {
		case "y", "yes":
			if err = decide(ctx, s.ID, "accepted", ""); err != nil {
				return err
			}
		case "n", "no":
			fmt.Print("Why? (optional — shown back to the model on later runs): ")
			note := ""
			if in.Scan() {
				note = in.Text()
			}
			if err = decide(ctx, s.ID, "rejected", note); err != nil {
				return err
			}
		case "q":
			return nil
		}
	}
	return in.Err()
}

// Decide is the non-interactive variant behind `KBM-flow accept ID` /
// `KBM-flow reject ID`. note carries the reviewer's optional "why" — kept for
// prompt feedback on rejected proposals.
func Decide(ctx context.Context, db *database.DB, idText, status, note string) error {
	id, err := strconv.ParseInt(idText, 10, 64)
	if err != nil {
		return fmt.Errorf("invalid id: %w", err)
	}
	return db.Decide(ctx, id, status, note)
}

// ApplyResult reports the outcome of one applied suggestion: Applied means the
// filesystem operation succeeded; Error carries either that failure or a
// failure to record the outcome in SQLite.
type ApplyResult struct {
	ID           int64  `json:"id"`
	Action       string `json:"action"`
	Status       string `json:"status"` // applied | failed | superseded
	Applied      bool   `json:"applied"`
	Error        string `json:"error,omitempty"`
	DocumentPath string `json:"document_path,omitempty"`
	BatchID      string `json:"apply_batch_id,omitempty"`
	AttemptedAt  string `json:"apply_attempted_at,omitempty"`
	// ServerImpact says whether the MCP server re-embeds the written file
	// ("reembed") or sees only free metadata ("free"). Empty when nothing was
	// applied. Advisory: the reindex trigger fires either way.
	ServerImpact string `json:"server_impact,omitempty"`
}

// ApplyOption configures post-apply restamping. The optional evidence callback
// lives here rather than importing analyzer so the review package can stay
// independent of analysis internals.
type ApplyOption func(*applyOptions)

type applyOptions struct {
	restampEvidence func(context.Context, config.Config, *database.DB, []string) error
}

// WithEvidenceRestamp rebuilds deterministic evidence for frontmatter-only
// applied paths after scanner.RestampApplied reports them. Callers wire the
// analyzer helper explicitly to avoid a package import cycle.
func WithEvidenceRestamp(fn func(context.Context, config.Config, *database.DB, []string) error) ApplyOption {
	return func(o *applyOptions) { o.restampEvidence = fn }
}

// Apply executes every accepted suggestion whose source still matches the hash
// analyzed by the LLM, and returns a per-suggestion result. Stale suggestions
// become superseded; other failures are marked failed and do not stop the loop.
func Apply(ctx context.Context, c config.Config, db *database.DB, options ...ApplyOption) ([]ApplyResult, error) {
	var opts applyOptions
	for _, option := range options {
		if option != nil {
			option(&opts)
		}
	}
	sugs, err := db.Accepted(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]ApplyResult, 0, len(sugs))
	applied := 0
	restamp := map[string]bool{}
	var merges []database.Suggestion
	batch := rand.Text()
	for _, s := range sugs {
		at := time.Now().UTC().Format(time.RFC3339Nano)
		if err := db.RecordApplyAttempt(ctx, s.ID, batch, at); err != nil {
			out = append(out, ApplyResult{ID: s.ID, Action: s.Action, DocumentPath: s.DocumentPath,
				Status: "failed", Error: "could not record apply attempt: " + err.Error(), BatchID: batch, AttemptedAt: at})
			continue
		}
		r := applySuggestion(ctx, c, db, s)
		r.DocumentPath, r.BatchID, r.AttemptedAt = s.DocumentPath, batch, at
		if r.Applied {
			applied++
			// Frontmatter-level writes equal the pipeline's own output —
			// restamp so they don't re-pend or seed dependents. Body/path
			// writers leave real new content a full analysis should see —
			// except merge, which records a rename so inbound links and
			// evidence retarget to the merged note deterministically.
			switch s.Action {
			case "merge":
				merges = append(merges, s)
			case "move", "delete":
			default:
				restamp[s.DocumentPath] = true
			}
		}
		out = append(out, r)
	}
	for _, s := range merges {
		if err := db.RecordMergeRename(ctx, s.DocumentPath, s.TargetPath, time.Now().UTC().Format(time.RFC3339Nano)); err != nil {
			out = append(out, ApplyResult{ID: s.ID, Action: s.Action, DocumentPath: s.DocumentPath, Status: "warning", Error: "merge rename record: " + err.Error(), BatchID: batch})
		}
	}
	if len(restamp) > 0 {
		var paths []string
		for p := range restamp {
			paths = append(paths, p)
		}
		slices.Sort(paths)
		restamped, err := scanner.RestampApplied(ctx, c, db, paths)
		if err != nil {
			out = append(out, ApplyResult{Status: "warning", Error: "post-apply restamp: " + err.Error(), BatchID: batch})
		}
		if opts.restampEvidence != nil && len(restamped) > 0 {
			if err := opts.restampEvidence(ctx, c, db, restamped); err != nil {
				out = append(out, ApplyResult{Status: "warning", Error: "post-apply evidence restamp: " + err.Error(), BatchID: batch})
			}
		}
	}
	if applied > 0 && c.ReindexTriggerPath != "" {
		trigger := touchReindexTrigger(c)
		trigger.BatchID = batch
		out = append(out, trigger)
	}
	return out, nil
}

// touchReindexTrigger truncates the configured trigger file so its mtime
// signals "content changed" to the MCP server's reindex watcher. It stays
// inside the repository jail (the path was validated repo-relative at Load)
// and is reported as a result row so a failure surfaces in the apply output
// rather than silently leaving a stale index.
func touchReindexTrigger(c config.Config) ApplyResult {
	r := ApplyResult{Action: "reindex-trigger", Status: "failed"}
	rel, err := paths.CleanRelative(c.ReindexTriggerPath)
	if err != nil {
		r.Error = err.Error()
		return r
	}
	root, err := os.OpenRoot(c.RepositoryPath)
	if err != nil {
		r.Error = err.Error()
		return r
	}
	defer root.Close()
	f, err := root.OpenFile(rel, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0644)
	if err != nil {
		r.Error = err.Error()
		return r
	}
	if err := f.Close(); err != nil {
		r.Error = err.Error()
		return r
	}
	r.Status = "applied"
	r.Applied = true
	return r
}

// applySuggestion verifies and executes one accepted suggestion, recording the
// outcome in SQLite. Stale sources become superseded; failures are reported
// in the result and do not stop the apply loop.
func applySuggestion(ctx context.Context, c config.Config, db *database.DB, s database.Suggestion) ApplyResult {
	r := ApplyResult{ID: s.ID, Action: s.Action, Status: "failed"}
	current, err := db.Suggestion(ctx, s.ID)
	if err != nil {
		r.Error = err.Error()
		return r
	}
	if current.Status == "superseded" {
		r.Status, r.Error = "superseded", current.Error
		return r
	}
	if current.Status != "accepted" {
		r.Error = "suggestion is no longer accepted"
		return r
	}
	sourceHash, err := hashSource(c.RepositoryPath, s.DocumentPath)
	if err != nil {
		// A vanished source is stale context, not a broken suggestion —
		// supersede it like a changed-hash row rather than recording 'failed'.
		// A vanished repository root is an environment error instead.
		if _, statErr := os.Stat(c.RepositoryPath); os.IsNotExist(err) && statErr == nil {
			r.Status = "superseded"
			r.Error = "source document no longer exists; suggestion marked superseded"
			if merr := db.MarkSuperseded(ctx, s.ID, r.Error); merr != nil {
				r.Error += "; also failed to mark superseded: " + merr.Error()
			}
			return r
		}
		r.Error = markApplyFailed(ctx, db, s.ID, err)
		return r
	}
	if sourceHash != s.SourceSHA256 {
		r.Status = "superseded"
		r.Error = fmt.Sprintf("source document changed after analysis (expected %s, current %s); review a new proposal", s.SourceSHA256, sourceHash)
		if merr := db.MarkSuperseded(ctx, s.ID, r.Error); merr != nil {
			r.Error += "; also failed to mark superseded: " + merr.Error()
		}
		return r
	}
	// Expand rewrites the source; merge rewrites its target and trashes the
	// source. Moves change path identity, so their inbound delta stays
	// conservative rather than being treated as a pure edge addition.
	edgeSourcePath := ""
	switch s.Action {
	case "expand":
		edgeSourcePath = s.DocumentPath
	case "merge":
		edgeSourcePath = s.TargetPath
	}
	beforeContent := readRepoDoc(c, edgeSourcePath)
	beforeEdges := graphEdgesByKind(beforeContent)
	var applyErr error
	if s.Origin == "identity" {
		applyErr = validateForReview(ctx, c, db, s)
	}
	if applyErr == nil {
		applyErr = applyOneValidated(c, s, suggestionValidator(ctx, c, db, s))
	}
	if err := applyErr; err != nil {
		if errors.Is(err, proposal.ErrWriteScope) || errors.Is(err, ErrReviewBlocked) || errors.Is(err, mcppolicy.ErrDenied) {
			r.Status, r.Error = "blocked", err.Error()
			if _, recordErr := db.ExecContext(ctx, `UPDATE suggestions SET error=? WHERE id=? AND status='accepted'`, r.Error, s.ID); recordErr != nil {
				r.Error += "; could not record block: " + recordErr.Error()
			}
			return r
		}
		r.Error = markApplyFailed(ctx, db, s.ID, err)
		return r
	}
	r.Status = "applied"
	r.Applied = true
	r.ServerImpact = serverImpact(c, s.Action, edgeSourcePath, beforeContent)
	currentHash, hashErr := hashSource(c.RepositoryPath, s.DocumentPath)
	if hashErr != nil && !errors.Is(hashErr, os.ErrNotExist) {
		r.Error = "applied on disk but could not read updated source: " + hashErr.Error()
	}
	if err := db.MarkAppliedAndSupersede(ctx, s, currentHash); err != nil {
		r.Error = "applied on disk but could not be marked in database: " + err.Error()
	}
	if edgeSourcePath != "" {
		if err := recordAppliedGraphEdges(ctx, c, db, edgeSourcePath, beforeEdges); err != nil {
			message := "applied on disk but could not record edge provenance: " + err.Error()
			if r.Error == "" {
				r.Error = message
			} else {
				r.Error += "; " + message
			}
		}
	}
	return r
}

// serverImpact classifies an applied edit for the MCP server's index. Moves,
// deletions and merges change which files exist, so they always re-embed;
// an expand rewrites one file and is free only when the server-hashed parts
// (body and lifted frontmatter) are unchanged.
func serverImpact(c config.Config, action, editedPath, before string) string {
	if action != "expand" || editedPath == "" {
		return serverimpact.Reembed
	}
	return serverimpact.Classify(before, readRepoDoc(c, editedPath))
}

// readRepoDoc returns a repository document's raw content, "" when unreadable.
func readRepoDoc(c config.Config, rel string) string {
	content, err := scanner.ReadDocument(c, rel)
	if err != nil {
		return ""
	}
	return content
}

// graphEdgesByKind returns the declared graph targets of a document grouped
// by edge kind — the before/after basis for applied-edge provenance.
func graphEdgesByKind(content string) map[string]map[string]bool {
	fields, _, err := frontmatter.Parse(content)
	if err != nil || fields == nil {
		return nil
	}
	out := map[string]map[string]bool{}
	for _, kind := range frontmatter.GraphLinkKeys {
		for _, target := range frontmatter.StringList(fields, kind) {
			t := filepath.ToSlash(strings.TrimSpace(target))
			if t == "" {
				continue
			}
			if out[kind] == nil {
				out[kind] = map[string]bool{}
			}
			out[kind][t] = true
		}
	}
	return out
}

// recordAppliedGraphEdges persists the graph edges an apply added to docPath.
// The source hash ties provenance to the exact written version; a failure here
// can cost an extra analysis but never changes the applied file.
func recordAppliedGraphEdges(ctx context.Context, c config.Config, db *database.DB, docPath string, before map[string]map[string]bool) error {
	after := graphEdgesByKind(readRepoDoc(c, docPath))
	added := map[string][]string{}
	for kind, targets := range after {
		for target := range targets {
			if !before[kind][target] {
				added[kind] = append(added[kind], target)
			}
		}
	}
	if len(added) == 0 {
		return nil
	}
	sourceHash, err := hashSource(c.RepositoryPath, docPath)
	if err != nil {
		return err
	}
	return db.RecordAppliedEdges(ctx, docPath, sourceHash, added)
}

// markApplyFailed records err for the suggestion and returns the message to
// surface, extended when the status update itself fails.
func markApplyFailed(ctx context.Context, db *database.DB, id int64, err error) string {
	msg := err.Error()
	if merr := db.MarkApplyFailed(ctx, id, msg); merr != nil {
		msg += "; also failed to mark in database: " + merr.Error()
	}
	return msg
}

// applyOne performs the filesystem operation for a single suggestion:
//
//	move   - rename source to target_path; refuses to overwrite existing files
//	delete - rename into <repo>/<trash_dir>/<timestamp>/ — never a hard delete
//	expand - atomically overwrite the document with proposed_content
//	merge  - atomically write proposed_content to the existing target, then trash the source
//
// All file operations are rooted with os.Root so both lexical traversal and
// symlinks pointing outside the repository are rejected by the OS boundary.
func applyOne(c config.Config, s database.Suggestion) error {
	return applyOneValidated(c, s, suggestionValidator(context.Background(), c, nil, s))
}

func applyOneValidated(c config.Config, s database.Suggestion, validate contentValidator) error {
	if err := proposal.ValidateAction(c.EffectiveWriteScope(), s.Action); err != nil {
		return err
	}
	src, err := paths.CleanRelative(s.DocumentPath)
	if err != nil {
		return err
	}
	trashDir, err := cleanTrashDir(c.TrashDirectory)
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(c.RepositoryPath)
	if err != nil {
		return err
	}
	defer root.Close()

	switch s.Action {
	case "move":
		if s.ProposedContent != "" {
			return fmt.Errorf("move must not contain proposed_content")
		}
		return applyMove(root, src, s.TargetPath)
	case "delete":
		if s.TargetPath != "" || s.ProposedContent != "" {
			return fmt.Errorf("delete must not contain a target or proposed_content")
		}
		return applyDelete(root, trashDir, src)
	case "expand":
		if s.TargetPath != "" {
			return fmt.Errorf("expand must have an empty target_path")
		}
		return applyExpand(root, src, s.ProposedContent, c, validate)
	case "merge":
		return applyMerge(root, trashDir, src, s.TargetPath, s.ProposedContent, c)
	default:
		return fmt.Errorf("action cannot be applied: %s", s.Action)
	}
}

// cleanTrashDir validates the configured trash directory, defaulting to
// .kbm-trash when unset.
func cleanTrashDir(dir string) (string, error) {
	if dir == "" {
		dir = ".kbm-trash"
	}
	cleaned, err := paths.CleanRelative(dir)
	if err != nil {
		return "", fmt.Errorf("invalid trash_directory: %w", err)
	}
	return cleaned, nil
}

// applyMove renames src to the suggestion's target, refusing to overwrite.
func applyMove(root *os.Root, src, target string) error {
	if err := proposal.ValidateMove(src, target); err != nil {
		return err
	}
	dst, err := paths.CleanRelative(target)
	if err != nil {
		return err
	}
	if err := mcppolicy.AssertMutationAllowed(root, src, dst); err != nil {
		return err
	}
	if err := requireAbsent(root, dst, fmt.Sprintf("target already exists: %s", target)); err != nil {
		return err
	}
	if err = makeParent(root, dst); err != nil {
		return err
	}
	return root.Rename(src, dst)
}

// applyDelete renames src into the timestamped trash directory — never a
// hard delete.
func applyDelete(root *os.Root, trashDir, src string) error {
	if err := mcppolicy.AssertMutationAllowed(root, src); err != nil {
		return err
	}
	dst := trashPath(trashDir, src)
	if err := makeParent(root, dst); err != nil {
		return err
	}
	return root.Rename(src, dst)
}

// applyExpand atomically overwrites the source with the proposed content.
func applyExpand(root *os.Root, src, proposed string, c config.Config, validate contentValidator) error {
	if err := mcppolicy.AssertMutationAllowed(root, src); err != nil {
		return err
	}
	if strings.TrimSpace(proposed) == "" {
		return fmt.Errorf("missing proposed_content")
	}
	proposed, err := prepareProposedContent(root, src, proposed, c, validate)
	if err != nil {
		return err
	}
	return paths.AtomicWrite(root, src, []byte(proposed))
}

// applyMerge atomically writes the proposed content to the existing target,
// then moves the source into the trash.
func applyMerge(root *os.Root, trashDir, src, target, proposed string, c config.Config) error {
	if strings.TrimSpace(target) == "" || strings.TrimSpace(proposed) == "" {
		return fmt.Errorf("merge requires target_path and proposed_content")
	}
	dst, err := paths.CleanRelative(target)
	if err != nil {
		return err
	}
	if src == dst {
		return fmt.Errorf("source and merge target paths are the same")
	}
	if err := mcppolicy.AssertMutationAllowed(root, src, dst); err != nil {
		return err
	}
	if _, err = root.Lstat(dst); err != nil {
		return fmt.Errorf("merge target does not exist: %w", err)
	}
	for _, original := range []string{src, dst} {
		prepared, err := prepareProposedContent(root, original, proposed, c, proposal.ValidateRewrite)
		if err != nil {
			return err
		}
		if original == dst {
			proposed = prepared
		}
	}
	trash := trashPath(trashDir, src)
	if err = makeParent(root, trash); err != nil {
		return err
	}
	if err := requireAbsent(root, trash, fmt.Sprintf("trash target already exists: %s", trash)); err != nil {
		return err
	}
	if err = paths.AtomicWrite(root, dst, []byte(proposed)); err != nil {
		return err
	}
	return root.Rename(src, trash)
}

// requireAbsent fails with existsError when path is already taken inside root;
// missing paths are fine and other stat errors propagate.
func requireAbsent(root *os.Root, path, existsError string) error {
	if _, err := root.Lstat(path); err == nil {
		return errors.New(existsError)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// trashPath returns the repository-relative destination for a delete or merge
// source. trashDir has already passed cleanRelative.
func trashPath(trashDir, source string) string {
	return filepath.Join(trashDir, time.Now().UTC().Format("20060102T150405.000000000Z"), source)
}

// hashSource verifies that an accepted suggestion still describes the current
// source file. The read is rooted to the repository so this check cannot follow
// an external symlink.
func hashSource(repositoryPath, rel string) (string, error) {
	local, err := paths.CleanRelative(rel)
	if err != nil {
		return "", err
	}
	root, err := os.OpenRoot(repositoryPath)
	if err != nil {
		return "", err
	}
	defer root.Close()
	file, err := root.Open(local)
	if err != nil {
		return "", err
	}
	defer file.Close()
	raw, err := io.ReadAll(file)
	if err != nil {
		return "", err
	}
	// Canonical content: the tool-owned kbm block does not invalidate a
	// suggestion the way real content edits do.
	hash := sha256.New()
	hash.Write([]byte(frontmatter.Canonical(string(raw))))
	return hex.EncodeToString(hash.Sum(nil)), nil
}

// safePath is retained for path validation callers/tests. Filesystem mutations
// must use os.Root via applyOne, not this joined path alone.
func safePath(root, rel string) (string, error) {
	local, err := paths.CleanRelative(rel)
	if err != nil {
		return "", err
	}
	return filepath.Join(root, local), nil
}

func makeParent(root *os.Root, path string) error {
	parent := filepath.Dir(path)
	if parent == "." {
		return nil
	}
	return root.MkdirAll(parent, 0755)
}

// PurgeTrash permanently deletes trash entries — the timestamped directories
// left by delete/merge applies — whose modification time predates `cutoff`.
// Listing and deletion stay confined to the repository via os.Root, so a
// symlinked trash entry cannot escape. A missing trash directory is fine.
func PurgeTrash(c config.Config, cutoff time.Time) (int, error) {
	trashDir := c.TrashDirectory
	if trashDir == "" {
		trashDir = ".kbm-trash"
	}
	trashDir, err := paths.CleanRelative(trashDir)
	if err != nil {
		return 0, fmt.Errorf("invalid trash_directory: %w", err)
	}
	root, err := os.OpenRoot(c.RepositoryPath)
	if err != nil {
		return 0, err
	}
	defer root.Close()
	entries, err := fs.ReadDir(root.FS(), filepath.ToSlash(trashDir))
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	removed := 0
	for _, e := range entries {
		info, err := e.Info()
		if err != nil {
			return removed, err
		}
		if !info.ModTime().Before(cutoff) {
			continue
		}
		if err := root.RemoveAll(filepath.Join(trashDir, e.Name())); err != nil {
			return removed, err
		}
		removed++
	}
	return removed, nil
}
