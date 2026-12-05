package canvasstore

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/fileutil"
	"github.com/ur-wesley/fabrik/cli/internal/store"
)

// Portable canvas snapshot record kinds.
const (
	canvasSyncKindBoard   = "board"
	canvasSyncKindBranch  = "branch"
	canvasSyncKindThought = "thought"
	canvasSyncKindEdge    = "edge"
	canvasSyncKindDrop    = "drop"
	canvasSyncKindOutcome = "outcome"
	canvasSyncKindImprove = "improve"
)

// portableRepoKey is the placeholder written for the current repo path in
// repo-scoped snapshots so bytes stay identical across clones.
const portableRepoKey = "repo"

// canvasSyncLayout is a thought's viewport coordinate.
type canvasSyncLayout struct {
	UpdatedAt string  `json:"updated_at,omitempty"`
	X         float64 `json:"x"`
	Y         float64 `json:"y"`
}

// canvasSyncDecision bundles the decision record carried by a thought.
type canvasSyncDecision struct {
	SelectedBranchID     *string `json:"selected_branch_id,omitempty"`
	DecidedAt            *string `json:"decided_at,omitempty"`
	Reversibility        string  `json:"reversibility,omitempty"`
	WorkingBackwardsJSON string  `json:"working_backwards_json,omitempty"`
	CriteriaJSON         string  `json:"criteria_json,omitempty"`
	OptionsJSON          string  `json:"options_json,omitempty"`
	DisagreeAndCommit    string  `json:"disagree_and_commit,omitempty"`
	DecidedBy            string  `json:"decided_by,omitempty"`
	UpdatedAt            string  `json:"updated_at,omitempty"`
	InfoConfidence       int     `json:"info_confidence,omitempty"`
}

// canvasSyncRecord is one typed JSONL line. The Kind field selects which
// subset of fields applies; unused fields are omitted so the encoding is
// stable and compact.
type canvasSyncRecord struct {
	IssueID         *string             `json:"issue_id,omitempty"`
	Decision        *canvasSyncDecision `json:"decision,omitempty"`
	Layout          *canvasSyncLayout   `json:"layout,omitempty"`
	RootThought     *string             `json:"root_thought_id,omitempty"`
	MemObsID        *string             `json:"mem_obs_id,omitempty"`
	ThoughtID       *string             `json:"thought_id,omitempty"`
	TargetThoughtID *string             `json:"target_thought_id,omitempty"`
	ParentBranchID  *string             `json:"parent_branch_id,omitempty"`
	BranchID        *string             `json:"branch_id,omitempty"`
	EdgeKind        string              `json:"edge_kind,omitempty"`
	Source          string              `json:"source,omitempty"`
	CommitRationale string              `json:"commit_rationale,omitempty"`
	ThoughtKind     string              `json:"thought_kind,omitempty"`
	Title           string              `json:"title,omitempty"`
	Body            string              `json:"body,omitempty"`
	Name            string              `json:"name,omitempty"`
	IssueRepo       string              `json:"issue_repo,omitempty"`
	FileRefsJSON    string              `json:"file_refs_json,omitempty"`
	MetaJSON        string              `json:"meta_json,omitempty"`
	ArchivedAt      string              `json:"archived_at,omitempty"`
	FromID          string              `json:"from_id,omitempty"`
	ToID            string              `json:"to_id,omitempty"`
	Kind            string              `json:"kind"`
	DeletedAt       string              `json:"deleted_at,omitempty"`
	UpdatedAt       string              `json:"updated_at,omitempty"`
	DropKind        string              `json:"drop_kind,omitempty"`
	Status          string              `json:"status,omitempty"`
	TagsJSON        string              `json:"tags_json,omitempty"`
	BoardID         string              `json:"board_id,omitempty"`
	RepoPath        string              `json:"repo_path,omitempty"`
	Summary         string              `json:"summary,omitempty"`
	ProjectTitle    string              `json:"project_title,omitempty"`
	Category        string              `json:"category,omitempty"`
	Rationale       string              `json:"rationale,omitempty"`
	FilePath        string              `json:"file_path,omitempty"`
	CreatedAt       string              `json:"created_at,omitempty"`
	ID              string              `json:"id"`
	CodeSnippet     string              `json:"code_snippet,omitempty"`
	ProjectKey      string              `json:"project_key,omitempty"`
	ProjectID       string              `json:"project_id,omitempty"`
	LineEnd         int                 `json:"line_end,omitempty"`
	LineStart       int                 `json:"line_start,omitempty"`
	Confidence      float64             `json:"confidence,omitempty"`
	AutoLinked      bool                `json:"auto_linked,omitempty"`
}

// ExportRepoCanvas writes <repoRoot>/.fabrik/export/canvas.jsonl with the
// repo's shareable canvas records, sorted deterministically and with local
// paths rewritten to the portable "repo" key.
func ExportRepoCanvas(ctx context.Context, repoRoot string) (int, error) {
	root := strings.TrimSpace(repoRoot)
	if root == "" {
		return 0, errors.New("fabrik: repo root is required")
	}
	if abs, err := filepath.Abs(root); err == nil {
		root = filepath.Clean(abs)
	}
	return ExportRepoCanvasTo(ctx, root, filepath.Join(root, ".fabrik", "export", "canvas.jsonl"))
}

// ExportRepoCanvasTo writes the repo-scoped canvas snapshot to an explicit
// path (used by orphan sync-branch worktrees).
func ExportRepoCanvasTo(ctx context.Context, repoRoot, path string) (int, error) {
	root := strings.TrimSpace(repoRoot)
	if root == "" {
		return 0, errors.New("fabrik: repo root is required")
	}
	if abs, err := filepath.Abs(root); err == nil {
		root = filepath.Clean(abs)
	}
	records, err := collectCanvasRecords(ctx, root)
	if err != nil {
		return 0, err
	}
	writeErr := writeCanvasRecords(path, records)
	if writeErr != nil {
		return 0, writeErr
	}
	return len(records), nil
}

// ExportGlobalCanvas writes every project (including virtual boards) to path.
func ExportGlobalCanvas(ctx context.Context, path string) (int, error) {
	records, err := collectCanvasRecords(ctx, "")
	if err != nil {
		return 0, err
	}
	if werr := writeCanvasRecords(path, records); werr != nil {
		return 0, werr
	}
	return len(records), nil
}

// ImportRepoCanvas merges a repo-scoped canvas snapshot into the global canvas
// DB, mapping portable "repo" paths back to repoRoot.
func ImportRepoCanvas(ctx context.Context, path, repoRoot string) (int, error) {
	if strings.TrimSpace(repoRoot) == "" {
		return 0, errors.New("fabrik: repo root is required")
	}
	root := repoRoot
	if abs, err := filepath.Abs(root); err == nil {
		root = filepath.Clean(abs)
	}
	records, err := readCanvasRecords(path)
	if err != nil {
		return 0, err
	}
	return applyCanvasRecords(ctx, records, root)
}

// ImportGlobalCanvas merges a global canvas snapshot into the global canvas DB.
func ImportGlobalCanvas(ctx context.Context, path string) (int, error) {
	records, err := readCanvasRecords(path)
	if err != nil {
		return 0, err
	}
	return applyCanvasRecords(ctx, records, "")
}

// GetCanvasSyncHash returns the recorded SHA-256 for sourceKey, or "" when
// absent.
func GetCanvasSyncHash(ctx context.Context, sourceKey string) (string, error) {
	db, err := ensureDB(ctx)
	if err != nil {
		return "", err
	}
	defer releaseDB(db)
	var sum string
	scanErr := db.QueryRowContext(ctx,
		`SELECT sha256 FROM canvas_sync_state WHERE source_key = ?`, strings.TrimSpace(sourceKey),
	).Scan(&sum)
	if errors.Is(scanErr, sql.ErrNoRows) {
		return "", nil
	}
	if scanErr != nil {
		return "", scanErr
	}
	return sum, nil
}

// SetCanvasSyncHash records the SHA-256 of the last imported sourceKey snapshot.
func SetCanvasSyncHash(ctx context.Context, sourceKey, sha256Hex string) error {
	db, err := ensureDB(ctx)
	if err != nil {
		return err
	}
	defer releaseDB(db)
	_, err = db.ExecContext(ctx, `
		INSERT INTO canvas_sync_state (source_key, sha256, imported_at) VALUES (?, ?, ?)
		ON CONFLICT(source_key) DO UPDATE SET
		  sha256 = excluded.sha256, imported_at = excluded.imported_at`,
		strings.TrimSpace(sourceKey), sha256Hex, nowRFC3339(),
	)
	return err
}

// collectCanvasRecords reads the shareable tables. repoRoot empty exports all
// projects; otherwise only projects whose repo_path matches repoRoot.
func collectCanvasRecords(ctx context.Context, repoRoot string) ([]canvasSyncRecord, error) {
	db, _, err := openDB(ctx, false)
	if err != nil {
		return nil, err
	}
	if db == nil {
		return []canvasSyncRecord{}, nil
	}
	defer releaseDB(db)

	projects, err := loadSyncProjects(ctx, db)
	if err != nil {
		return nil, err
	}
	scoped := make(map[string]canvasProjectRow)
	for _, p := range projects {
		if repoRoot == "" || sameRepoPath(p.RepoPath, repoRoot) {
			scoped[p.ID] = p
		}
	}
	if repoRoot != "" && len(scoped) == 0 {
		return []canvasSyncRecord{}, nil
	}
	includeAll := repoRoot == ""

	records, err := collectCanvasStructural(ctx, db, scoped, repoRoot)
	if err != nil {
		return nil, err
	}
	leaves, err := collectCanvasLeaves(ctx, db, scoped, repoRoot, includeAll)
	if err != nil {
		return nil, err
	}
	records = append(records, leaves...)
	sortCanvasRecords(records)
	return records, nil
}

type canvasProjectRow struct {
	ID       string
	Title    string
	RepoPath string
	Key      string
	Created  string
}

func loadSyncProjects(ctx context.Context, db *sql.DB) ([]canvasProjectRow, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT id, title, COALESCE(repo_path, ''), project_key, created_at
		FROM canvas_projects ORDER BY id ASC`)
	if err != nil {
		return nil, err
	}
	defer closeQuiet(rows)
	var out []canvasProjectRow
	for rows.Next() {
		var p canvasProjectRow
		if scanErr := rows.Scan(&p.ID, &p.Title, &p.RepoPath, &p.Key, &p.Created); scanErr != nil {
			return nil, scanErr
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func collectCanvasStructural(
	ctx context.Context, db *sql.DB, projects map[string]canvasProjectRow, repoRoot string,
) ([]canvasSyncRecord, error) {
	boards, err := loadSyncBoards(ctx, db)
	if err != nil {
		return nil, err
	}
	boardScope := make(map[string]string)
	var records []canvasSyncRecord
	for _, b := range boards {
		project, ok := projects[b.ProjectID]
		if !ok {
			continue
		}
		boardScope[b.ID] = b.ProjectID
		rec := canvasSyncRecord{
			Kind: canvasSyncKindBoard, ID: b.ID,
			ProjectID: b.ProjectID, ProjectKey: canvasProjectKey(ctx, project, repoRoot),
			ProjectTitle: project.Title, RepoPath: canvasProjectRepoPath(project, repoRoot),
			Title: b.Title, CreatedAt: b.CreatedAt, UpdatedAt: b.UpdatedAt, DeletedAt: b.DeletedAt,
		}
		records = append(records, rec)
	}

	branches, err := loadSyncBranches(ctx, db)
	if err != nil {
		return nil, err
	}
	for _, br := range branches {
		if _, ok := boardScope[br.BoardID]; !ok {
			continue
		}
		records = append(records, canvasSyncRecord{
			Kind: canvasSyncKindBranch, ID: br.ID, BoardID: br.BoardID,
			ParentBranchID: br.ParentBranchID, Name: br.Name, Status: br.Status,
			CommitRationale: br.CommitRationale, CreatedAt: br.CreatedAt,
			UpdatedAt: br.UpdatedAt, DeletedAt: br.DeletedAt,
		})
	}

	layouts, err := loadSyncLayouts(ctx, db)
	if err != nil {
		return nil, err
	}
	decisions, err := loadSyncDecisions(ctx, db)
	if err != nil {
		return nil, err
	}
	thoughts, err := loadSyncThoughts(ctx, db)
	if err != nil {
		return nil, err
	}
	for _, t := range thoughts {
		if _, ok := boardScope[t.BoardID]; !ok {
			continue
		}
		rec := canvasSyncRecord{
			Kind: canvasSyncKindThought, ID: t.ID, BoardID: t.BoardID,
			BranchID: t.BranchID, ThoughtKind: t.Kind, Title: t.Title, Body: t.Body,
			IssueID: t.IssueID, IssueRepo: portableIssueRepo(t.IssueRepo, repoRoot),
			FileRefsJSON: t.FileRefsJSON, MetaJSON: t.MetaJSON, ArchivedAt: t.ArchivedAt,
			CreatedAt: t.CreatedAt, UpdatedAt: t.UpdatedAt, DeletedAt: t.DeletedAt,
		}
		if l, ok := layouts[t.ID]; ok {
			rec.Layout = l
		}
		if d, ok := decisions[t.ID]; ok {
			rec.Decision = d
		}
		records = append(records, rec)
	}

	edges, err := loadSyncEdges(ctx, db)
	if err != nil {
		return nil, err
	}
	for _, e := range edges {
		if _, ok := boardScope[e.BoardID]; !ok {
			continue
		}
		records = append(records, canvasSyncRecord{
			Kind: canvasSyncKindEdge, ID: e.ID, BoardID: e.BoardID,
			FromID: e.FromID, ToID: e.ToID, EdgeKind: e.Kind,
			AutoLinked: e.AutoLinked, Confidence: e.Confidence,
			CreatedAt: e.CreatedAt, DeletedAt: e.DeletedAt,
		})
	}
	return records, nil
}

func collectCanvasLeaves(
	ctx context.Context, db *sql.DB, projects map[string]canvasProjectRow,
	repoRoot string, includeAll bool,
) ([]canvasSyncRecord, error) {
	boardIDs, err := scopedBoardIDs(ctx, db, projects)
	if err != nil {
		return nil, err
	}
	var records []canvasSyncRecord

	drops, err := loadSyncDrops(ctx, db)
	if err != nil {
		return nil, err
	}
	for _, d := range drops {
		if !includeAll {
			if _, ok := projects[d.ProjectID]; !ok {
				continue
			}
		}
		rec := canvasSyncRecord{
			Kind: canvasSyncKindDrop, ID: d.ID, ProjectID: d.ProjectID,
			BoardID: d.BoardID, Body: d.Body, DropKind: d.Kind, Source: d.Source,
			TagsJSON: d.TagsJSON, Status: d.Status, TargetThoughtID: d.TargetThoughtID,
			CreatedAt: d.CreatedAt, UpdatedAt: d.UpdatedAt, DeletedAt: d.DeletedAt,
		}
		if p, ok := projects[d.ProjectID]; ok {
			rec.ProjectKey = canvasProjectKey(ctx, p, repoRoot)
			rec.ProjectTitle = p.Title
			rec.RepoPath = canvasProjectRepoPath(p, repoRoot)
		}
		records = append(records, rec)
	}

	outcomes, err := loadSyncOutcomes(ctx, db)
	if err != nil {
		return nil, err
	}
	for _, o := range outcomes {
		if !includeAll {
			if _, ok := boardIDs[o.BoardID]; !ok {
				continue
			}
		}
		records = append(records, canvasSyncRecord{
			Kind: canvasSyncKindOutcome, ID: o.ID, BoardID: o.BoardID,
			ThoughtID: o.ThoughtID, Summary: o.Summary, Status: o.Status,
			TargetThoughtID: o.TargetThoughtID, MemObsID: o.MemObsID,
			CreatedAt: o.CreatedAt, UpdatedAt: o.UpdatedAt, DeletedAt: o.DeletedAt,
		})
	}

	improves, err := loadSyncImproveItems(ctx, db)
	if err != nil {
		return nil, err
	}
	for _, it := range improves {
		if !includeAll {
			if _, ok := boardIDs[it.BoardID]; !ok {
				continue
			}
		}
		records = append(records, canvasSyncRecord{
			Kind: canvasSyncKindImprove, ID: it.ID, BoardID: it.BoardID,
			RepoPath: portableIssueRepo(it.RepoPath, repoRoot), Category: it.Category,
			Title: it.Title, Rationale: it.Rationale, FilePath: it.FilePath,
			LineStart: it.LineStart, LineEnd: it.LineEnd, CodeSnippet: it.CodeSnippet,
			Status: it.Status, RootThought: it.RootThoughtID, IssueID: it.IssueID,
			CreatedAt: it.CreatedAt, UpdatedAt: it.UpdatedAt, DeletedAt: it.DeletedAt,
		})
	}
	return records, nil
}

func scopedBoardIDs(
	ctx context.Context, db *sql.DB, projects map[string]canvasProjectRow,
) (map[string]bool, error) {
	boards, err := loadSyncBoards(ctx, db)
	if err != nil {
		return nil, err
	}
	out := make(map[string]bool)
	for _, b := range boards {
		if _, ok := projects[b.ProjectID]; ok {
			out[b.ID] = true
		}
	}
	return out, nil
}

func canvasProjectKey(ctx context.Context, p canvasProjectRow, repoRoot string) string {
	if repoRoot != "" {
		return portableRepoKey
	}
	if strings.TrimSpace(p.Key) != "" {
		return p.Key
	}
	if strings.TrimSpace(p.RepoPath) == "" {
		return "virtual:" + p.ID
	}
	identity := store.ResolveProjectIdentity(ctx, p.RepoPath)
	if identity.Remote != "" {
		return identity.Remote
	}
	if identity.Slug != "" {
		return identity.Slug
	}
	return p.RepoPath
}

func canvasProjectRepoPath(p canvasProjectRow, repoRoot string) string {
	if repoRoot != "" {
		return portableRepoKey
	}
	return p.RepoPath
}

func portableIssueRepo(value, repoRoot string) string {
	if repoRoot == "" {
		return value
	}
	v := strings.TrimSpace(value)
	if v == "" {
		return ""
	}
	if sameRepoPath(v, repoRoot) {
		return portableRepoKey
	}
	return value
}

func sameRepoPath(a, b string) bool {
	return normalizeSyncPath(a) == normalizeSyncPath(b) && normalizeSyncPath(a) != ""
}

func normalizeSyncPath(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	isUNC := strings.HasPrefix(s, `\\`) || strings.HasPrefix(s, "//")
	s = strings.ReplaceAll(s, `\`, "/")
	s = filepath.ToSlash(filepath.Clean(filepath.FromSlash(s)))
	if isUNC && !strings.HasPrefix(s, "//") {
		s = "/" + s
	}
	if isUNC || (len(s) >= 2 && s[1] == ':') {
		s = strings.ToLower(s)
	}
	return s
}

func sortCanvasRecords(records []canvasSyncRecord) {
	rank := func(kind string) int {
		switch kind {
		case canvasSyncKindBoard:
			return 0
		case canvasSyncKindBranch:
			return 1
		case canvasSyncKindThought:
			return 2
		case canvasSyncKindEdge:
			return 3
		case canvasSyncKindDrop:
			return 4
		case canvasSyncKindOutcome:
			return 5
		case canvasSyncKindImprove:
			return 6
		default:
			return 7
		}
	}
	sort.SliceStable(records, func(i, j int) bool {
		ri, rj := rank(records[i].Kind), rank(records[j].Kind)
		if ri != rj {
			return ri < rj
		}
		if records[i].CreatedAt != records[j].CreatedAt {
			return records[i].CreatedAt < records[j].CreatedAt
		}
		return records[i].ID < records[j].ID
	})
}

func writeCanvasRecords(path string, records []canvasSyncRecord) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, fileutil.DirPerm); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".canvas-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			//nolint:errcheck // best-effort temp cleanup; the encode/rename error already carries the failure.
			_ = os.Remove(tmpName)
		}
	}()

	enc := json.NewEncoder(tmp)
	for i := range records {
		if encErr := enc.Encode(records[i]); encErr != nil {
			//nolint:errcheck // return the encode error; it is the root cause.
			_ = tmp.Close()
			return encErr
		}
	}
	if closeErr := tmp.Close(); closeErr != nil {
		return closeErr
	}
	if renameErr := os.Rename(tmpName, filepath.Clean(path)); renameErr != nil {
		return renameErr
	}
	cleanup = false
	return nil
}

func readCanvasRecords(path string) ([]canvasSyncRecord, error) {
	//nolint:gosec // G304: path is our own export snapshot or a caller-provided import file.
	f, err := os.Open(filepath.Clean(path))
	if err != nil {
		return nil, err
	}
	defer closeQuiet(f)

	var records []canvasSyncRecord
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1024*1024), 16*1024*1024)
	line := 0
	for sc.Scan() {
		line++
		raw := strings.TrimSpace(sc.Text())
		if raw == "" {
			continue
		}
		var rec canvasSyncRecord
		if uerr := json.Unmarshal([]byte(raw), &rec); uerr != nil {
			return nil, fmt.Errorf("fabrik: import %s line %d: %w", path, line, uerr)
		}
		if strings.TrimSpace(rec.Kind) == "" || strings.TrimSpace(rec.ID) == "" {
			return nil, fmt.Errorf("fabrik: import %s line %d: record without kind/id", path, line)
		}
		records = append(records, rec)
	}
	if serr := sc.Err(); serr != nil {
		return nil, serr
	}
	return records, nil
}

// applyCanvasRecords merges decoded records. repoRoot non-empty means a
// repo-scoped import: "repo" paths become repoRoot.
func applyCanvasRecords(
	ctx context.Context, records []canvasSyncRecord, repoRoot string,
) (int, error) {
	if len(records) == 0 {
		return 0, nil
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return 0, err
	}
	defer releaseDB(db)

	tx, cleanup, err := beginWriteTx(ctx, db)
	if err != nil {
		return 0, err
	}
	defer cleanup()

	projectMap := make(map[string]string)
	for i := range records {
		if records[i].ProjectID == "" {
			continue
		}
		local, perr := ensureCanvasProject(ctx, tx, records[i], repoRoot)
		if perr != nil {
			return 0, perr
		}
		projectMap[records[i].ProjectID] = local
	}

	appliedBranches, applied, structuralErr := importCanvasStructural(
		ctx, tx, records, projectMap, repoRoot,
	)
	if structuralErr != nil {
		return 0, structuralErr
	}
	if len(appliedBranches) > 0 {
		if perr := applyBranchParents(ctx, tx, appliedBranches); perr != nil {
			return 0, perr
		}
	}
	leafCount, err := importCanvasLeaves(ctx, tx, records, projectMap, repoRoot)
	if err != nil {
		return 0, err
	}
	if commitErr := commitWriteTx(tx, cleanup); commitErr != nil {
		return 0, commitErr
	}
	return applied + leafCount, nil
}

func importCanvasStructural(
	ctx context.Context, tx *sql.Tx, records []canvasSyncRecord,
	projectMap map[string]string, repoRoot string,
) ([]canvasSyncRecord, int, error) {
	var branches []canvasSyncRecord
	applied := 0
	for i := range records {
		rec := records[i]
		var ok bool
		var err error
		switch rec.Kind {
		case canvasSyncKindBoard:
			ok, err = upsertCanvasBoard(ctx, tx, rec, projectMap)
		case canvasSyncKindBranch:
			ok, err = upsertCanvasBranch(ctx, tx, rec)
		case canvasSyncKindThought:
			ok, err = upsertCanvasThought(ctx, tx, rec, repoRoot)
		case canvasSyncKindEdge:
			ok, err = unionCanvasEdge(ctx, tx, rec)
		default:
			continue
		}
		if err != nil {
			return branches, applied, err
		}
		if ok {
			applied++
			if rec.Kind == canvasSyncKindBranch {
				branches = append(branches, rec)
			}
		}
	}
	return branches, applied, nil
}

func importCanvasLeaves(
	ctx context.Context, tx *sql.Tx, records []canvasSyncRecord,
	projectMap map[string]string, repoRoot string,
) (int, error) {
	applied := 0
	for i := range records {
		rec := records[i]
		var ok bool
		var err error
		switch rec.Kind {
		case canvasSyncKindDrop:
			ok, err = upsertCanvasDrop(ctx, tx, rec, projectMap)
		case canvasSyncKindOutcome:
			ok, err = upsertCanvasOutcome(ctx, tx, rec)
		case canvasSyncKindImprove:
			ok, err = upsertCanvasImprove(ctx, tx, rec, repoRoot)
		default:
			continue
		}
		if err != nil {
			return applied, err
		}
		if ok {
			applied++
		}
	}
	return applied, nil
}

func ensureCanvasProject(
	ctx context.Context, tx *sql.Tx, rec canvasSyncRecord, repoRoot string,
) (string, error) {
	desiredRepo := rec.RepoPath
	desiredKey := rec.ProjectKey
	if repoRoot != "" {
		desiredRepo = repoRoot
		desiredKey = portableRepoKey
	}

	if rec.ProjectID != "" {
		var existingRepo string
		scanErr := tx.QueryRowContext(ctx,
			`SELECT COALESCE(repo_path, '') FROM canvas_projects WHERE id = ?`, rec.ProjectID,
		).Scan(&existingRepo)
		if scanErr == nil {
			if perr := updateCanvasProject(ctx, tx, rec.ProjectID, rec.ProjectTitle,
				desiredRepo, desiredKey, existingRepo); perr != nil {
				return "", perr
			}
			return rec.ProjectID, nil
		}
		if !errors.Is(scanErr, sql.ErrNoRows) {
			return "", scanErr
		}
	}

	if desiredKey != "" {
		var id string
		scanErr := tx.QueryRowContext(ctx,
			`SELECT id FROM canvas_projects WHERE project_key = ? LIMIT 1`, desiredKey,
		).Scan(&id)
		if scanErr == nil {
			if perr := updateCanvasProject(ctx, tx, id, rec.ProjectTitle,
				desiredRepo, desiredKey, ""); perr != nil {
				return "", perr
			}
			return id, nil
		}
		if !errors.Is(scanErr, sql.ErrNoRows) {
			return "", scanErr
		}
	}

	if desiredRepo != "" && desiredRepo != portableRepoKey {
		var id string
		scanErr := tx.QueryRowContext(ctx,
			`SELECT id FROM canvas_projects WHERE repo_path = ? LIMIT 1`, desiredRepo,
		).Scan(&id)
		if scanErr == nil {
			if perr := updateCanvasProject(ctx, tx, id, rec.ProjectTitle,
				desiredRepo, desiredKey, ""); perr != nil {
				return "", perr
			}
			return id, nil
		}
		if !errors.Is(scanErr, sql.ErrNoRows) {
			return "", scanErr
		}
	}

	id := rec.ProjectID
	if id == "" {
		newID, iderr := store.NewHashID("cp-")
		if iderr != nil {
			return "", iderr
		}
		id = newID
	}
	ts := rec.CreatedAt
	if ts == "" {
		ts = nowRFC3339()
	}
	title := rec.ProjectTitle
	if strings.TrimSpace(title) == "" {
		title = rec.ID
	}
	if _, perr := tx.ExecContext(ctx, `
		INSERT INTO canvas_projects
		  (id, title, repo_path, last_opened_at, created_at, project_key)
		VALUES (?, ?, ?, ?, ?, ?)`,
		id, title, nullIfEmpty(desiredRepo), ts, ts, desiredKey,
	); perr != nil {
		return "", fmt.Errorf("fabrik: import canvas project %s: %w", id, perr)
	}
	return id, nil
}

func updateCanvasProject(
	ctx context.Context, tx *sql.Tx, id, title, desiredRepo, desiredKey, existingRepo string,
) error {
	// Repo-scoped imports always relink to this clone's path. Global imports
	// only fill a missing repo_path so another machine's path cannot clobber it.
	if desiredRepo != "" && (desiredKey == portableRepoKey || existingRepo == "") {
		if _, err := tx.ExecContext(ctx, `
			UPDATE canvas_projects SET repo_path = ? WHERE id = ?`, desiredRepo, id,
		); err != nil {
			return err
		}
	}
	if desiredKey != "" {
		if _, err := tx.ExecContext(ctx, `
			UPDATE canvas_projects SET project_key = ?
			WHERE id = ? AND (project_key = '' OR project_key = ?)`,
			desiredKey, id, desiredKey,
		); err != nil {
			return err
		}
	}
	if strings.TrimSpace(title) != "" {
		if _, err := tx.ExecContext(ctx, `
			UPDATE canvas_projects SET title = ? WHERE id = ? AND title = ''`, title, id,
		); err != nil {
			return err
		}
	}
	return nil
}

func lwwShouldApply(
	ctx context.Context, tx *sql.Tx, table, id string, rec canvasSyncRecord,
) (found, apply bool, err error) {
	switch table {
	case "canvas_boards", "canvas_branches", "canvas_thoughts",
		"canvas_drop_items", "canvas_outcomes", "canvas_improve_items":
	default:
		return false, false, fmt.Errorf("fabrik: unsupported sync table %q", table)
	}
	var haveUpdated, haveDeleted, haveCreated string
	scanErr := tx.QueryRowContext(ctx, //nolint:gosec // table name allowlisted above.
		`SELECT updated_at, COALESCE(deleted_at, ''), created_at FROM `+table+` WHERE id = ?`, id,
	).Scan(&haveUpdated, &haveDeleted, &haveCreated)
	if errors.Is(scanErr, sql.ErrNoRows) {
		return false, true, nil
	}
	if scanErr != nil {
		return false, false, scanErr
	}
	incoming := maxCanvasTimestamp(rec.UpdatedAt, rec.DeletedAt, rec.CreatedAt)
	existing := maxCanvasTimestamp(haveUpdated, haveDeleted, haveCreated)
	return true, canvasTimestampAfter(incoming, existing), nil
}

func upsertCanvasBoard(
	ctx context.Context, tx *sql.Tx, rec canvasSyncRecord, projectMap map[string]string,
) (bool, error) {
	projectID := projectMap[rec.ProjectID]
	if projectID == "" {
		projectID = rec.ProjectID
	}
	if projectID == "" {
		return false, nil
	}
	found, apply, err := lwwShouldApply(ctx, tx, "canvas_boards", rec.ID, rec)
	if err != nil || !apply {
		return false, err
	}
	deleted := nullIfEmpty(rec.DeletedAt)
	if !found {
		_, err = tx.ExecContext(ctx, `
			INSERT INTO canvas_boards
			  (id, project_id, title, created_at, updated_at, deleted_at)
			VALUES (?, ?, ?, ?, ?, ?)`,
			rec.ID, projectID, rec.Title, rec.CreatedAt, canvasUpdatedAt(rec), deleted)
		return true, err
	}
	_, err = tx.ExecContext(ctx, `
		UPDATE canvas_boards SET project_id = ?, title = ?, created_at = ?,
		  updated_at = ?, deleted_at = ? WHERE id = ?`,
		projectID, rec.Title, rec.CreatedAt, canvasUpdatedAt(rec), deleted, rec.ID)
	return true, err
}

func upsertCanvasBranch(ctx context.Context, tx *sql.Tx, rec canvasSyncRecord) (bool, error) {
	found, apply, err := lwwShouldApply(ctx, tx, "canvas_branches", rec.ID, rec)
	if err != nil || !apply {
		return false, err
	}
	deleted := nullIfEmpty(rec.DeletedAt)
	if !found {
		_, err = tx.ExecContext(ctx, `
			INSERT INTO canvas_branches
			  (id, board_id, parent_branch_id, name, status, commit_rationale,
			   created_at, updated_at, deleted_at)
			VALUES (?, ?, NULL, ?, ?, ?, ?, ?, ?)`,
			rec.ID, rec.BoardID, rec.Name, rec.Status, rec.CommitRationale,
			rec.CreatedAt, canvasUpdatedAt(rec), deleted)
		return true, err
	}
	_, err = tx.ExecContext(ctx, `
		UPDATE canvas_branches SET board_id = ?, name = ?, status = ?,
		  commit_rationale = ?, created_at = ?, updated_at = ?, deleted_at = ?
		WHERE id = ?`,
		rec.BoardID, rec.Name, rec.Status, rec.CommitRationale,
		rec.CreatedAt, canvasUpdatedAt(rec), deleted, rec.ID)
	return true, err
}

func applyBranchParents(ctx context.Context, tx *sql.Tx, branches []canvasSyncRecord) error {
	for _, rec := range branches {
		if rec.ParentBranchID == nil || strings.TrimSpace(*rec.ParentBranchID) == "" {
			continue
		}
		var n int
		if err := tx.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM canvas_branches WHERE id = ?`, *rec.ParentBranchID,
		).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			continue
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE canvas_branches SET parent_branch_id = ? WHERE id = ?`,
			*rec.ParentBranchID, rec.ID,
		); err != nil {
			return err
		}
	}
	return nil
}

func upsertCanvasThought(
	ctx context.Context, tx *sql.Tx, rec canvasSyncRecord, repoRoot string,
) (bool, error) {
	found, apply, err := lwwShouldApply(ctx, tx, "canvas_thoughts", rec.ID, rec)
	if err != nil {
		return false, err
	}
	if apply {
		deleted := nullIfEmpty(rec.DeletedAt)
		issueRepo := restoreIssueRepo(rec.IssueRepo, repoRoot)
		if !found {
			_, err = tx.ExecContext(ctx, `
				INSERT INTO canvas_thoughts
				  (id, board_id, branch_id, kind, title, body, issue_id, issue_repo,
				   file_refs_json, meta_json, archived_at, created_at, updated_at, deleted_at)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				rec.ID, rec.BoardID, rec.BranchID, rec.ThoughtKind, rec.Title, rec.Body,
				rec.IssueID, nullIfEmpty(issueRepo), emptyJSON(rec.FileRefsJSON, "[]"),
				emptyJSON(rec.MetaJSON, "{}"), rec.ArchivedAt, rec.CreatedAt,
				canvasUpdatedAt(rec), deleted)
		} else {
			_, err = tx.ExecContext(ctx, `
				UPDATE canvas_thoughts SET board_id = ?, branch_id = ?, kind = ?,
				  title = ?, body = ?, issue_id = ?, issue_repo = ?, file_refs_json = ?,
				  meta_json = ?, archived_at = ?, created_at = ?, updated_at = ?, deleted_at = ?
				WHERE id = ?`,
				rec.BoardID, rec.BranchID, rec.ThoughtKind, rec.Title, rec.Body,
				rec.IssueID, nullIfEmpty(issueRepo), emptyJSON(rec.FileRefsJSON, "[]"),
				emptyJSON(rec.MetaJSON, "{}"), rec.ArchivedAt, rec.CreatedAt,
				canvasUpdatedAt(rec), deleted, rec.ID)
		}
		if err != nil {
			return false, err
		}
	}
	if rec.Layout != nil {
		if lerr := upsertCanvasLayout(ctx, tx, rec.ID, *rec.Layout); lerr != nil {
			return false, lerr
		}
	}
	if rec.Decision != nil {
		if derr := upsertCanvasDecision(ctx, tx, rec.ID, *rec.Decision); derr != nil {
			return false, derr
		}
	}
	return apply, nil
}

func upsertCanvasLayout(ctx context.Context, tx *sql.Tx, thoughtID string, l canvasSyncLayout) error {
	var have string
	scanErr := tx.QueryRowContext(ctx,
		`SELECT updated_at FROM canvas_layout WHERE thought_id = ?`, thoughtID,
	).Scan(&have)
	if errors.Is(scanErr, sql.ErrNoRows) {
		_, err := tx.ExecContext(ctx, `
			INSERT INTO canvas_layout (thought_id, x, y, updated_at) VALUES (?, ?, ?, ?)`,
			thoughtID, l.X, l.Y, l.UpdatedAt)
		return err
	}
	if scanErr != nil {
		return scanErr
	}
	if !canvasTimestampAfter(l.UpdatedAt, have) {
		return nil
	}
	_, err := tx.ExecContext(ctx, `
		UPDATE canvas_layout SET x = ?, y = ?, updated_at = ? WHERE thought_id = ?`,
		l.X, l.Y, l.UpdatedAt, thoughtID)
	return err
}

func upsertCanvasDecision(ctx context.Context, tx *sql.Tx, thoughtID string, d canvasSyncDecision) error {
	var have string
	scanErr := tx.QueryRowContext(ctx,
		`SELECT updated_at FROM canvas_decisions WHERE thought_id = ?`, thoughtID,
	).Scan(&have)
	if scanErr == nil && !canvasTimestampAfter(d.UpdatedAt, have) {
		return nil
	}
	if scanErr != nil && !errors.Is(scanErr, sql.ErrNoRows) {
		return scanErr
	}
	var selected, decidedAt sql.NullString
	if d.SelectedBranchID != nil {
		selected = sql.NullString{String: *d.SelectedBranchID, Valid: true}
	}
	if d.DecidedAt != nil {
		decidedAt = sql.NullString{String: *d.DecidedAt, Valid: true}
	}
	_, err := tx.ExecContext(ctx, `
		INSERT INTO canvas_decisions
		  (thought_id, reversibility, info_confidence, working_backwards_json,
		   criteria_json, options_json, selected_branch_id, disagree_and_commit,
		   decided_by, decided_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(thought_id) DO UPDATE SET
		  reversibility = excluded.reversibility,
		  info_confidence = excluded.info_confidence,
		  working_backwards_json = excluded.working_backwards_json,
		  criteria_json = excluded.criteria_json,
		  options_json = excluded.options_json,
		  selected_branch_id = excluded.selected_branch_id,
		  disagree_and_commit = excluded.disagree_and_commit,
		  decided_by = excluded.decided_by,
		  decided_at = excluded.decided_at,
		  updated_at = excluded.updated_at`,
		thoughtID, d.Reversibility, d.InfoConfidence,
		emptyJSON(d.WorkingBackwardsJSON, "{}"), emptyJSON(d.CriteriaJSON, "[]"),
		emptyJSON(d.OptionsJSON, "[]"), selected, d.DisagreeAndCommit,
		d.DecidedBy, decidedAt, d.UpdatedAt)
	return err
}

func unionCanvasEdge(ctx context.Context, tx *sql.Tx, rec canvasSyncRecord) (bool, error) {
	var existingDeleted sql.NullString
	scanErr := tx.QueryRowContext(ctx,
		`SELECT deleted_at FROM canvas_edges WHERE id = ?`, rec.ID,
	).Scan(&existingDeleted)
	if scanErr == nil {
		if strings.TrimSpace(rec.DeletedAt) == "" || existingDeleted.Valid {
			return false, nil
		}
		_, err := tx.ExecContext(ctx, `
			UPDATE canvas_edges SET deleted_at = ? WHERE id = ?`, rec.DeletedAt, rec.ID)
		return true, err
	}
	if !errors.Is(scanErr, sql.ErrNoRows) {
		return false, scanErr
	}

	var same int
	if err := tx.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM canvas_edges
		WHERE board_id = ? AND from_id = ? AND to_id = ? AND kind = ?`,
		rec.BoardID, rec.FromID, rec.ToID, rec.EdgeKind,
	).Scan(&same); err != nil {
		return false, err
	}
	if same > 0 {
		return false, nil
	}
	if !canvasRefExists(ctx, tx, "canvas_boards", rec.BoardID) ||
		!canvasRefExists(ctx, tx, "canvas_thoughts", rec.FromID) ||
		!canvasRefExists(ctx, tx, "canvas_thoughts", rec.ToID) {
		return false, nil
	}
	var deleted sql.NullString
	if strings.TrimSpace(rec.DeletedAt) != "" {
		deleted = sql.NullString{String: rec.DeletedAt, Valid: true}
	}
	_, err := tx.ExecContext(ctx, `
		INSERT INTO canvas_edges
		  (id, board_id, from_id, to_id, kind, auto_linked, confidence, created_at, deleted_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		rec.ID, rec.BoardID, rec.FromID, rec.ToID, rec.EdgeKind,
		boolToInt(rec.AutoLinked), rec.Confidence, rec.CreatedAt, deleted)
	return true, err
}

func upsertCanvasDrop(
	ctx context.Context, tx *sql.Tx, rec canvasSyncRecord, projectMap map[string]string,
) (bool, error) {
	found, apply, err := lwwShouldApply(ctx, tx, "canvas_drop_items", rec.ID, rec)
	if err != nil || !apply {
		return false, err
	}
	projectID := projectMap[rec.ProjectID]
	if projectID == "" {
		projectID = rec.ProjectID
	}
	deleted := nullIfEmpty(rec.DeletedAt)
	if !found {
		_, err = tx.ExecContext(ctx, `
			INSERT INTO canvas_drop_items
			  (id, project_id, board_id, body, kind, source, tags_json, status,
			   target_thought_id, created_at, updated_at, deleted_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			rec.ID, nullIfEmpty(projectID), nullIfEmpty(rec.BoardID), rec.Body,
			rec.DropKind, rec.Source, emptyJSON(rec.TagsJSON, "[]"), rec.Status,
			rec.TargetThoughtID, rec.CreatedAt, canvasUpdatedAt(rec), deleted)
		return true, err
	}
	_, err = tx.ExecContext(ctx, `
		UPDATE canvas_drop_items SET project_id = ?, board_id = ?, body = ?, kind = ?,
		  source = ?, tags_json = ?, status = ?, target_thought_id = ?,
		  created_at = ?, updated_at = ?, deleted_at = ?
		WHERE id = ?`,
		nullIfEmpty(projectID), nullIfEmpty(rec.BoardID), rec.Body, rec.DropKind,
		rec.Source, emptyJSON(rec.TagsJSON, "[]"), rec.Status, rec.TargetThoughtID,
		rec.CreatedAt, canvasUpdatedAt(rec), deleted, rec.ID)
	return true, err
}

func upsertCanvasOutcome(ctx context.Context, tx *sql.Tx, rec canvasSyncRecord) (bool, error) {
	found, apply, err := lwwShouldApply(ctx, tx, "canvas_outcomes", rec.ID, rec)
	if err != nil || !apply {
		return false, err
	}
	if !canvasRefExists(ctx, tx, "canvas_boards", rec.BoardID) {
		return false, nil
	}
	deleted := nullIfEmpty(rec.DeletedAt)
	if !found {
		_, err = tx.ExecContext(ctx, `
			INSERT INTO canvas_outcomes
			  (id, board_id, thought_id, session_id, summary, status,
			   target_thought_id, mem_obs_id, created_at, updated_at, deleted_at)
			VALUES (?, ?, ?, NULL, ?, ?, ?, ?, ?, ?, ?)`,
			rec.ID, rec.BoardID, rec.ThoughtID, rec.Summary, rec.Status,
			rec.TargetThoughtID, rec.MemObsID, rec.CreatedAt, canvasUpdatedAt(rec), deleted)
		return true, err
	}
	_, err = tx.ExecContext(ctx, `
		UPDATE canvas_outcomes SET board_id = ?, thought_id = ?, session_id = NULL,
		  summary = ?, status = ?, target_thought_id = ?, mem_obs_id = ?,
		  created_at = ?, updated_at = ?, deleted_at = ?
		WHERE id = ?`,
		rec.BoardID, rec.ThoughtID, rec.Summary, rec.Status, rec.TargetThoughtID,
		rec.MemObsID, rec.CreatedAt, canvasUpdatedAt(rec), deleted, rec.ID)
	return true, err
}

func upsertCanvasImprove(
	ctx context.Context, tx *sql.Tx, rec canvasSyncRecord, repoRoot string,
) (bool, error) {
	found, apply, err := lwwShouldApply(ctx, tx, "canvas_improve_items", rec.ID, rec)
	if err != nil || !apply {
		return false, err
	}
	if !canvasRefExists(ctx, tx, "canvas_boards", rec.BoardID) {
		return false, nil
	}
	deleted := nullIfEmpty(rec.DeletedAt)
	repoPath := restoreIssueRepo(rec.RepoPath, repoRoot)
	if !found {
		_, err = tx.ExecContext(ctx, `
			INSERT INTO canvas_improve_items
			  (id, board_id, repo_path, category, title, rationale, file_path,
			   line_start, line_end, code_snippet, status, root_thought_id, issue_id,
			   created_at, updated_at, deleted_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			rec.ID, rec.BoardID, repoPath, rec.Category, rec.Title, rec.Rationale,
			rec.FilePath, rec.LineStart, rec.LineEnd, rec.CodeSnippet, rec.Status,
			rec.RootThought, rec.IssueID, rec.CreatedAt, canvasUpdatedAt(rec), deleted)
		return true, err
	}
	_, err = tx.ExecContext(ctx, `
		UPDATE canvas_improve_items SET board_id = ?, repo_path = ?, category = ?,
		  title = ?, rationale = ?, file_path = ?, line_start = ?, line_end = ?,
		  code_snippet = ?, status = ?, root_thought_id = ?, issue_id = ?,
		  created_at = ?, updated_at = ?, deleted_at = ?
		WHERE id = ?`,
		rec.BoardID, repoPath, rec.Category, rec.Title, rec.Rationale, rec.FilePath,
		rec.LineStart, rec.LineEnd, rec.CodeSnippet, rec.Status, rec.RootThought,
		rec.IssueID, rec.CreatedAt, canvasUpdatedAt(rec), deleted, rec.ID)
	return true, err
}

func canvasRefExists(ctx context.Context, q sqlQuerier, table, id string) bool {
	switch table {
	case "canvas_boards", "canvas_thoughts":
	default:
		return false
	}
	if strings.TrimSpace(id) == "" {
		return false
	}
	var n int
	if err := q.QueryRowContext(ctx, //nolint:gosec // table name allowlisted above.
		`SELECT COUNT(*) FROM `+table+` WHERE id = ?`, id,
	).Scan(&n); err != nil {
		return false
	}
	return n > 0
}

func restoreIssueRepo(value, repoRoot string) string {
	if repoRoot == "" || value != portableRepoKey {
		return value
	}
	return repoRoot
}

func canvasUpdatedAt(rec canvasSyncRecord) string {
	if strings.TrimSpace(rec.UpdatedAt) != "" {
		return rec.UpdatedAt
	}
	return rec.CreatedAt
}

func maxCanvasTimestamp(values ...string) string {
	best := ""
	for _, v := range values {
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		if best == "" || canvasTimestampAfter(v, best) {
			best = v
		}
	}
	return best
}

func canvasTimestampAfter(a, b string) bool {
	a = strings.TrimSpace(a)
	b = strings.TrimSpace(b)
	if a == "" {
		return false
	}
	if b == "" {
		return true
	}
	ta, ea := time.Parse(time.RFC3339, a)
	tb, eb := time.Parse(time.RFC3339, b)
	if ea == nil && eb == nil {
		return ta.After(tb)
	}
	return a > b
}

func emptyJSON(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}

// --- raw table loaders -----------------------------------------------------

type syncBoardRow struct {
	ID, ProjectID, Title, CreatedAt, UpdatedAt, DeletedAt string
}

func loadSyncBoards(ctx context.Context, db *sql.DB) ([]syncBoardRow, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT id, project_id, title, created_at, updated_at, COALESCE(deleted_at, '')
		FROM canvas_boards ORDER BY created_at ASC, id ASC`)
	if err != nil {
		return nil, err
	}
	defer closeQuiet(rows)
	var out []syncBoardRow
	for rows.Next() {
		var r syncBoardRow
		if scanErr := rows.Scan(&r.ID, &r.ProjectID, &r.Title, &r.CreatedAt, &r.UpdatedAt, &r.DeletedAt); scanErr != nil {
			return nil, scanErr
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

type syncBranchRow struct {
	ParentBranchID  *string
	ID              string
	BoardID         string
	Name            string
	Status          string
	CommitRationale string
	CreatedAt       string
	UpdatedAt       string
	DeletedAt       string
}

func loadSyncBranches(ctx context.Context, db *sql.DB) ([]syncBranchRow, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT id, board_id, parent_branch_id, name, status, commit_rationale,
		       created_at, updated_at, COALESCE(deleted_at, '')
		FROM canvas_branches ORDER BY created_at ASC, id ASC`)
	if err != nil {
		return nil, err
	}
	defer closeQuiet(rows)
	var out []syncBranchRow
	for rows.Next() {
		var r syncBranchRow
		var parent sql.NullString
		if scanErr := rows.Scan(&r.ID, &r.BoardID, &parent, &r.Name, &r.Status,
			&r.CommitRationale, &r.CreatedAt, &r.UpdatedAt, &r.DeletedAt); scanErr != nil {
			return nil, scanErr
		}
		r.ParentBranchID = optStr(parent)
		out = append(out, r)
	}
	return out, rows.Err()
}

type syncThoughtRow struct {
	BranchID     *string
	IssueID      *string
	FileRefsJSON string
	Title        string
	Body         string
	IssueRepo    string
	ID           string
	MetaJSON     string
	ArchivedAt   string
	CreatedAt    string
	UpdatedAt    string
	DeletedAt    string
	Kind         string
	BoardID      string
}

func loadSyncThoughts(ctx context.Context, db *sql.DB) ([]syncThoughtRow, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT id, board_id, branch_id, kind, title, body, issue_id,
		       COALESCE(issue_repo, ''), file_refs_json, meta_json, archived_at,
		       created_at, updated_at, COALESCE(deleted_at, '')
		FROM canvas_thoughts ORDER BY created_at ASC, id ASC`)
	if err != nil {
		return nil, err
	}
	defer closeQuiet(rows)
	var out []syncThoughtRow
	for rows.Next() {
		var r syncThoughtRow
		var branch, issue sql.NullString
		if scanErr := rows.Scan(&r.ID, &r.BoardID, &branch, &r.Kind, &r.Title, &r.Body,
			&issue, &r.IssueRepo, &r.FileRefsJSON, &r.MetaJSON, &r.ArchivedAt,
			&r.CreatedAt, &r.UpdatedAt, &r.DeletedAt); scanErr != nil {
			return nil, scanErr
		}
		r.BranchID = optStr(branch)
		r.IssueID = optStr(issue)
		out = append(out, r)
	}
	return out, rows.Err()
}

func loadSyncLayouts(ctx context.Context, db *sql.DB) (map[string]*canvasSyncLayout, error) {
	rows, err := db.QueryContext(ctx,
		`SELECT thought_id, x, y, updated_at FROM canvas_layout ORDER BY thought_id ASC`)
	if err != nil {
		return nil, err
	}
	defer closeQuiet(rows)
	out := make(map[string]*canvasSyncLayout)
	for rows.Next() {
		var id string
		var l canvasSyncLayout
		if scanErr := rows.Scan(&id, &l.X, &l.Y, &l.UpdatedAt); scanErr != nil {
			return nil, scanErr
		}
		c := l
		out[id] = &c
	}
	return out, rows.Err()
}

func loadSyncDecisions(ctx context.Context, db *sql.DB) (map[string]*canvasSyncDecision, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT thought_id, reversibility, info_confidence, working_backwards_json,
		       criteria_json, options_json, selected_branch_id, disagree_and_commit,
		       decided_by, decided_at, updated_at
		FROM canvas_decisions ORDER BY thought_id ASC`)
	if err != nil {
		return nil, err
	}
	defer closeQuiet(rows)
	out := make(map[string]*canvasSyncDecision)
	for rows.Next() {
		var id string
		var selected, decidedAt sql.NullString
		var d canvasSyncDecision
		if scanErr := rows.Scan(&id, &d.Reversibility, &d.InfoConfidence,
			&d.WorkingBackwardsJSON, &d.CriteriaJSON, &d.OptionsJSON, &selected,
			&d.DisagreeAndCommit, &d.DecidedBy, &decidedAt, &d.UpdatedAt); scanErr != nil {
			return nil, scanErr
		}
		d.SelectedBranchID = optStr(selected)
		d.DecidedAt = optStr(decidedAt)
		c := d
		out[id] = &c
	}
	return out, rows.Err()
}

type syncEdgeRow struct {
	ID, BoardID, FromID, ToID, Kind, CreatedAt, DeletedAt string
	Confidence                                            float64
	AutoLinked                                            bool
}

func loadSyncEdges(ctx context.Context, db *sql.DB) ([]syncEdgeRow, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT id, board_id, from_id, to_id, kind, auto_linked, confidence,
		       created_at, COALESCE(deleted_at, '')
		FROM canvas_edges ORDER BY created_at ASC, id ASC`)
	if err != nil {
		return nil, err
	}
	defer closeQuiet(rows)
	var out []syncEdgeRow
	for rows.Next() {
		var r syncEdgeRow
		var auto int
		if scanErr := rows.Scan(&r.ID, &r.BoardID, &r.FromID, &r.ToID, &r.Kind,
			&auto, &r.Confidence, &r.CreatedAt, &r.DeletedAt); scanErr != nil {
			return nil, scanErr
		}
		r.AutoLinked = auto == 1
		out = append(out, r)
	}
	return out, rows.Err()
}

type syncDropRow struct {
	TargetThoughtID *string
	ID              string
	ProjectID       string
	BoardID         string
	Body            string
	Kind            string
	Source          string
	TagsJSON        string
	Status          string
	CreatedAt       string
	UpdatedAt       string
	DeletedAt       string
}

func loadSyncDrops(ctx context.Context, db *sql.DB) ([]syncDropRow, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT id, COALESCE(project_id, ''), COALESCE(board_id, ''), body, kind,
		       source, tags_json, status, target_thought_id, created_at, updated_at,
		       COALESCE(deleted_at, '')
		FROM canvas_drop_items ORDER BY created_at ASC, id ASC`)
	if err != nil {
		return nil, err
	}
	defer closeQuiet(rows)
	var out []syncDropRow
	for rows.Next() {
		var r syncDropRow
		var target sql.NullString
		if scanErr := rows.Scan(&r.ID, &r.ProjectID, &r.BoardID, &r.Body, &r.Kind,
			&r.Source, &r.TagsJSON, &r.Status, &target, &r.CreatedAt, &r.UpdatedAt,
			&r.DeletedAt); scanErr != nil {
			return nil, scanErr
		}
		r.TargetThoughtID = optStr(target)
		out = append(out, r)
	}
	return out, rows.Err()
}

type syncOutcomeRow struct {
	ThoughtID       *string
	SessionID       *string
	TargetThoughtID *string
	MemObsID        *string
	ID              string
	BoardID         string
	Summary         string
	Status          string
	CreatedAt       string
	UpdatedAt       string
	DeletedAt       string
}

func loadSyncOutcomes(ctx context.Context, db *sql.DB) ([]syncOutcomeRow, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT id, board_id, thought_id, session_id, summary, status,
		       target_thought_id, mem_obs_id, created_at, updated_at, COALESCE(deleted_at, '')
		FROM canvas_outcomes ORDER BY created_at ASC, id ASC`)
	if err != nil {
		return nil, err
	}
	defer closeQuiet(rows)
	var out []syncOutcomeRow
	for rows.Next() {
		var r syncOutcomeRow
		var thought, session, target, memObs sql.NullString
		if scanErr := rows.Scan(&r.ID, &r.BoardID, &thought, &session, &r.Summary,
			&r.Status, &target, &memObs, &r.CreatedAt, &r.UpdatedAt, &r.DeletedAt); scanErr != nil {
			return nil, scanErr
		}
		r.ThoughtID = optStr(thought)
		r.SessionID = optStr(session)
		r.TargetThoughtID = optStr(target)
		r.MemObsID = optStr(memObs)
		out = append(out, r)
	}
	return out, rows.Err()
}

type syncImproveRow struct {
	RootThoughtID *string
	IssueID       *string
	Title         string
	CreatedAt     string
	ID            string
	Rationale     string
	FilePath      string
	CodeSnippet   string
	Status        string
	Category      string
	UpdatedAt     string
	DeletedAt     string
	RepoPath      string
	BoardID       string
	LineStart     int
	LineEnd       int
}

func loadSyncImproveItems(ctx context.Context, db *sql.DB) ([]syncImproveRow, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT id, board_id, repo_path, category, title, rationale, file_path,
		       line_start, line_end, code_snippet, status, root_thought_id, issue_id,
		       created_at, updated_at, COALESCE(deleted_at, '')
		FROM canvas_improve_items ORDER BY created_at ASC, id ASC`)
	if err != nil {
		return nil, err
	}
	defer closeQuiet(rows)
	var out []syncImproveRow
	for rows.Next() {
		var r syncImproveRow
		var root, issue sql.NullString
		if scanErr := rows.Scan(&r.ID, &r.BoardID, &r.RepoPath, &r.Category, &r.Title,
			&r.Rationale, &r.FilePath, &r.LineStart, &r.LineEnd, &r.CodeSnippet,
			&r.Status, &root, &issue, &r.CreatedAt, &r.UpdatedAt, &r.DeletedAt); scanErr != nil {
			return nil, scanErr
		}
		r.RootThoughtID = optStr(root)
		r.IssueID = optStr(issue)
		out = append(out, r)
	}
	return out, rows.Err()
}
