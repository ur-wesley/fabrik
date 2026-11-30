// Beads detection and JSON/JSONL normalization for `fabrik migrate`.
//
// Beads issue ids (e.g. cli-hrq) do not fit the Fabrik id shape
// (^f-[0-9a-f]{8,32}$), so imports get deterministic f- ids derived from the
// Beads id: re-running an import reuses the same ids and skips rows that
// already exist. The target is the SQLite .fabrik/issues.db store.
package migrater

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	iexec "github.com/ur-wesley/fabrik/cli/internal/exec"
)

// beadsIssue is a Beads issue normalized to Fabrik issue columns, plus its
// dependency edges and notes for the Fabrik issue_deps / issue_notes tables.
type beadsIssue struct {
	Kind       string
	StartedAt  string
	Body       string
	Acceptance string
	Status     string
	Assignee   string
	CreatedAt  string
	ClosedAt   string
	Title      string
	UpdatedAt  string
	ID         string
	Deps       []beadsDep
	Notes      []beadsNote
	Priority   int
}

// beadsDep is a normalized Beads dependency edge. Beads stores the edge on
// the depending issue (issue_id depends on depends_on_id); Fabrik stores
// (blocker_id, blocked_id, kind) with kind blocks|relates.
type beadsDep struct {
	BlockerBeadsID string
	BlockedBeadsID string
	Kind           string // blocks | relates
}

// beadsNote is one note for Fabrik issue_notes: a Beads comment, the issue's
// notes string, or its close reason.
type beadsNote struct {
	Body      string
	CreatedAt string
}

// beadsDepJSON decodes one Beads dependency object (`bd export` shape, also
// present in `bd list --json` when non-empty).
type beadsDepJSON struct {
	IssueID     string `json:"issue_id"`
	DependsOnID string `json:"depends_on_id"`
	Type        string `json:"type"`
}

// beadsCommentJSON decodes one Beads comment (`bd export` shape only;
// `bd list --json` omits comments, so imports from the `bd list` fallback
// carry deps and notes but no comments).
type beadsCommentJSON struct {
	ID        any    `json:"id"`
	CreatedAt any    `json:"created_at"`
	Author    any    `json:"author"`
	Text      string `json:"text"`
	Body      string `json:"body"`
	Content   string `json:"content"`
}

// beadsJSON decodes one Beads issue object tolerantly: field names cover
// `bd list --json` (description, issue_type, acceptance_criteria) and JSONL
// exports (body, kind, acceptance), plus `bd export` extras (design,
// close_reason, dependencies, comments, notes).
type beadsJSON struct {
	ID                 string             `json:"id"`
	Title              string             `json:"title"`
	Description        string             `json:"description"`
	Body               string             `json:"body"`
	Design             string             `json:"design"`
	Acceptance         string             `json:"acceptance"`
	AcceptanceCriteria string             `json:"acceptance_criteria"`
	CloseReason        string             `json:"close_reason"`
	Notes              any                `json:"notes"`
	Status             string             `json:"status"`
	Priority           any                `json:"priority"`
	IssueType          string             `json:"issue_type"`
	Kind               string             `json:"kind"`
	Type               string             `json:"type"`
	Assignee           any                `json:"assignee"`
	CreatedAt          any                `json:"created_at"`
	UpdatedAt          any                `json:"updated_at"`
	StartedAt          any                `json:"started_at"`
	ClosedAt           any                `json:"closed_at"`
	Dependencies       []beadsDepJSON     `json:"dependencies"`
	Comments           []beadsCommentJSON `json:"comments"`
}

func strOf(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case json.Number:
		return t.String()
	case float64:
		if t == float64(int64(t)) {
			return strconv.FormatInt(int64(t), 10)
		}
		return strconv.FormatFloat(t, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(t)
	default:
		return fmt.Sprintf("%v", t)
	}
}

func priorityOf(v any) int {
	switch t := v.(type) {
	case nil:
		return 2
	case float64:
		return clampPriority(int(t))
	case string:
		if n, err := strconv.Atoi(strings.TrimSpace(t)); err == nil {
			return clampPriority(n)
		}
		return 2
	default:
		if n, err := strconv.Atoi(strOf(v)); err == nil {
			return clampPriority(n)
		}
		return 2
	}
}

func clampPriority(n int) int {
	if n < 0 {
		return 0
	}
	if n > 4 {
		return 4
	}
	return n
}

// mapBeadsStatus maps Beads operational states onto Fabrik issue statuses
// (open/active/done; blocked is derived by Fabrik itself).
func mapBeadsStatus(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "open":
		return "open"
	case "in_progress", "active":
		return "active"
	case "closed", "done":
		return "done"
	default:
		return "open"
	}
}

func mapBeadsKind(raw beadsJSON) string {
	for _, k := range []string{raw.Kind, raw.IssueType, raw.Type} {
		switch strings.ToLower(strings.TrimSpace(k)) {
		case "task", "bug", "feature", "epic", "chore":
			return strings.ToLower(strings.TrimSpace(k))
		}
	}
	return "task"
}

func mapBeadsDepKind(t string) string {
	// Only an explicit blocks edge carries Fabrik ordering semantics
	// (blocked waits until every blocker is done). Every other Beads edge
	// type (relates-to, discovered-from, ...) is provenance, not ordering,
	// so it maps to relates, which never changes status or ready.
	if strings.ToLower(strings.TrimSpace(t)) == "blocks" {
		return "blocks"
	}
	return "relates"
}

// normalizeBeadsDep normalizes one Beads dependency row. Direction comes from
// the row itself (issue_id depends on depends_on_id); rows with an empty
// side or a self-edge are skipped.
func normalizeBeadsDep(dep beadsDepJSON) (beadsDep, bool) {
	owner := strings.TrimSpace(dep.IssueID)
	target := strings.TrimSpace(dep.DependsOnID)
	if owner == "" || target == "" || owner == target {
		return beadsDep{}, false
	}
	return beadsDep{
		BlockedBeadsID: owner,
		BlockerBeadsID: target,
		Kind:           mapBeadsDepKind(dep.Type),
	}, true
}

// beadsNoteID derives a stable Fabrik note id from a Beads issue id plus the
// note's position and content, so repeated imports reuse rows instead of
// duplicating them.
func beadsNoteID(beadsID string, idx int, body, created string) string {
	sum := sha256.Sum256([]byte("fabrik-migrate-note-v1:" + beadsID + "\x00" + strconv.Itoa(idx) + "\x00" + body +
		"\x00" + created))
	return "n-" + hex.EncodeToString(sum[:4])
}

func normalizeBeadsIssue(raw beadsJSON, origin string, line int) (beadsIssue, error) {
	where := origin
	if line > 0 {
		where = fmt.Sprintf("%s: line %d", origin, line)
	}
	id := strings.TrimSpace(raw.ID)
	if id == "" {
		return beadsIssue{}, fmt.Errorf("%s: issue without id", where)
	}
	title := strings.TrimSpace(raw.Title)
	if title == "" {
		return beadsIssue{}, fmt.Errorf("%s: issue %s without title", origin, id)
	}
	body := firstNonEmpty(raw.Description, raw.Body)
	if design := strings.TrimSpace(raw.Design); design != "" {
		if strings.TrimSpace(body) != "" {
			body += "\n\n"
		}
		body += "## Design\n" + design
	}
	acceptance := firstNonEmpty(raw.Acceptance, raw.AcceptanceCriteria)
	now := time.Now().UTC().Format(time.RFC3339)
	created := firstNonEmpty(strOf(raw.CreatedAt), now)
	updated := firstNonEmpty(strOf(raw.UpdatedAt), created)
	closed := strOf(raw.ClosedAt)
	out := beadsIssue{
		ID:         id,
		Title:      title,
		Body:       body,
		Acceptance: acceptance,
		Status:     mapBeadsStatus(raw.Status),
		Priority:   priorityOf(raw.Priority),
		Kind:       mapBeadsKind(raw),
		Assignee:   strings.TrimSpace(strOf(raw.Assignee)),
		CreatedAt:  created,
		UpdatedAt:  updated,
		StartedAt:  strOf(raw.StartedAt),
		ClosedAt:   closed,
	}
	for _, dep := range raw.Dependencies {
		if d, ok := normalizeBeadsDep(dep); ok {
			out.Deps = append(out.Deps, d)
		}
	}
	appendBeadsNotes(&out, raw, updated, closed)
	return out, nil
}

func appendBeadsNotes(out *beadsIssue, raw beadsJSON, updated, closed string) {
	for _, c := range raw.Comments {
		text := strings.TrimSpace(firstNonEmpty(c.Text, c.Body, c.Content))
		if text == "" {
			continue
		}
		if author := strings.TrimSpace(strOf(c.Author)); author != "" {
			text = author + ": " + text
		}
		when := firstNonEmpty(strings.TrimSpace(strOf(c.CreatedAt)), updated)
		out.Notes = append(out.Notes, beadsNote{Body: text, CreatedAt: when})
	}
	// `bd note` appends to a single newline-joined notes string; the join is
	// lossy, so the whole string imports as one note to preserve text exactly.
	if n := strings.TrimSpace(strOf(raw.Notes)); n != "" {
		out.Notes = append(out.Notes, beadsNote{Body: n, CreatedAt: updated})
	}
	if cr := strings.TrimSpace(raw.CloseReason); cr != "" {
		when := firstNonEmpty(closed, updated)
		out.Notes = append(out.Notes, beadsNote{Body: "Close reason: " + cr, CreatedAt: when})
	}
}

func firstNonEmpty(ss ...string) string {
	for _, s := range ss {
		if strings.TrimSpace(s) != "" {
			return s
		}
	}
	return ""
}

// parseBeadsBytes accepts either a JSON array (`bd list --json`) or
// line-delimited JSON objects (.beads/issues.jsonl).
func parseBeadsBytes(data []byte, origin string) ([]beadsIssue, error) {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return nil, nil
	}
	if trimmed[0] == '[' {
		var arr []beadsJSON
		dec := json.NewDecoder(bytes.NewReader(trimmed))
		dec.UseNumber()
		if err := dec.Decode(&arr); err != nil {
			return nil, fmt.Errorf("%s: %w", origin, err)
		}
		out := make([]beadsIssue, 0, len(arr))
		for i, raw := range arr {
			n, err := normalizeBeadsIssue(raw, origin, i+1)
			if err != nil {
				return nil, err
			}
			out = append(out, n)
		}
		return out, nil
	}
	var out []beadsIssue
	for i, line := range bytes.Split(trimmed, []byte("\n")) {
		line = bytes.TrimSpace(line)
		if len(line) == 0 {
			continue
		}
		var raw beadsJSON
		dec := json.NewDecoder(bytes.NewReader(line))
		dec.UseNumber()
		if err := dec.Decode(&raw); err != nil {
			return nil, fmt.Errorf("%s: line %d: %w", origin, i+1, err)
		}
		n, err := normalizeBeadsIssue(raw, origin, i+1)
		if err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, nil
}

// defaultBDList shells out to `bd list --all --json` scoped to repo.
// --all matters: bare `bd list` hides closed issues, but migration must see
// everything. Best-effort: callers turn failures into skip notices, never
// hard errors.
func defaultBDList(ctx context.Context, repo string) ([]byte, error) {
	path, err := exec.LookPath("bd")
	if err != nil {
		return nil, fmt.Errorf("bd not on PATH")
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, "list", "--all", "--json") //nolint:gosec // G204: bd via LookPath, fixed args.
	iexec.HideWindow(cmd)
	cmd.Dir = repo
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("bd list --all --json: %s", msg)
	}
	return stdout.Bytes(), nil
}

// detectBeads finds readable Beads issues: .beads/issues.jsonl first, else
// `bd list --json` when .beads/ exists. An embedded store with no readable
// export yields a skip notice, never an error.
func detectBeads(ctx context.Context, abs string, d *Deps) (issues []beadsIssue, from, notice string, err error) {
	//nolint:gosec // G304: fixed .beads/issues.jsonl joined to the repo root, never user input.
	if raw, rerr := os.ReadFile(filepath.Join(abs, ".beads", "issues.jsonl")); rerr == nil {
		issues, err := parseBeadsBytes(raw, ".beads/issues.jsonl")
		if err != nil {
			return nil, "", "", err
		}
		return issues, ".beads/issues.jsonl", "", nil
	}
	if st, serr := os.Stat(filepath.Join(abs, ".beads")); serr != nil || !st.IsDir() {
		return nil, "", "", nil //nolint:nilerr // absent .beads means no beads import, not a migration failure.
	}
	bdList := d.BDList
	if bdList == nil {
		bdList = defaultBDList
	}
	out, berr := bdList(ctx, abs)
	if berr == nil {
		issues, perr := parseBeadsBytes(out, "bd list --all --json")
		if perr != nil {
			return nil, "", "", perr
		}
		return issues, "bd list --all --json", "", nil
	}
	if st, serr := os.Stat(filepath.Join(abs, ".beads", "embeddeddolt")); serr == nil && st.IsDir() {
		return nil, "", fmt.Sprintf(
			"beads: .beads/embeddeddolt present but no readable issues export (%s) — skipped", berr), nil
	}
	return nil, "", fmt.Sprintf("beads: .beads/ present but no readable issues export (%s) — skipped", berr), nil
}
