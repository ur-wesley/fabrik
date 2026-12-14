package canvasstore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/store"
)

// Project is a canvas project. RepoPath nil => virtual (no directory yet).
type Project struct {
	ID           string  `json:"id"`
	Title        string  `json:"title"`
	RepoPath     *string `json:"repo_path,omitempty"`
	LastOpenedAt string  `json:"last_opened_at"`
	CreatedAt    string  `json:"created_at"`
}

func nowRFC3339() string {
	return time.Now().UTC().Format("2006-01-02T15:04:05.000000000Z")
}

func scanProject(row *sql.Row) (Project, error) {
	var p Project
	var repo sql.NullString
	if err := row.Scan(&p.ID, &p.Title, &repo, &p.LastOpenedAt, &p.CreatedAt); err != nil {
		return Project{}, err
	}
	if repo.Valid {
		p.RepoPath = &repo.String
	}
	return p, nil
}

func scanProjectRows(rows *sql.Rows) ([]Project, error) {
	defer closeQuiet(rows)
	var out []Project
	for rows.Next() {
		var p Project
		var repo sql.NullString
		if err := rows.Scan(&p.ID, &p.Title, &repo, &p.LastOpenedAt, &p.CreatedAt); err != nil {
			return nil, err
		}
		if repo.Valid {
			v := repo.String
			p.RepoPath = &v
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// CreateProject inserts a canvas project. repoPath empty => virtual project (NULL).
func CreateProject(ctx context.Context, title, repoPath string) (Project, error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return Project{}, errors.New("fabrik: --title is required")
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return Project{}, err
	}
	defer releaseDB(db)

	id, err := store.NewHashID("cp-")
	if err != nil {
		return Project{}, err
	}
	ts := nowRFC3339()
	var repo sql.NullString
	if strings.TrimSpace(repoPath) != "" {
		repo = sql.NullString{String: strings.TrimSpace(repoPath), Valid: true}
	}
	if _, err := execWrite(ctx, db, `
		INSERT INTO canvas_projects (id, title, repo_path, last_opened_at, created_at)
		VALUES (?, ?, ?, ?, ?)`, id, title, repo, ts, ts); err != nil {
		return Project{}, err
	}
	var p Project
	if repo.Valid {
		p.RepoPath = &repo.String
	}
	p.ID = id
	p.Title = title
	p.LastOpenedAt = ts
	p.CreatedAt = ts
	return p, nil
}

// GetProject fetches a project by id.
func GetProject(ctx context.Context, id string) (Project, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return Project{}, errors.New("fabrik: id is required")
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return Project{}, err
	}
	defer releaseDB(db)
	return getProjectWithDB(ctx, db, id)
}

func getProjectWithDB(ctx context.Context, db *sql.DB, id string) (Project, error) {
	p, err := scanProject(db.QueryRowContext(ctx, `
		SELECT id, title, repo_path, last_opened_at, created_at
		FROM canvas_projects WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Project{}, fmt.Errorf("fabrik: canvas project %s not found", id)
	}
	return p, err
}

// ListProjects returns all projects ordered by last_opened_at DESC (fast switching).
func ListProjects(ctx context.Context) ([]Project, error) {
	db, err := ensureDB(ctx)
	if err != nil {
		return nil, err
	}
	defer releaseDB(db)

	rows, err := db.QueryContext(ctx, `
		SELECT id, title, repo_path, last_opened_at, created_at
		FROM canvas_projects ORDER BY last_opened_at DESC, created_at DESC`)
	if err != nil {
		return nil, err
	}
	out, err := scanProjectRows(rows)
	if err != nil {
		return nil, err
	}
	if out == nil {
		out = []Project{}
	}
	return out, nil
}

// MostRecentProject returns the project with the newest last_opened_at, if any.
func MostRecentProject(ctx context.Context) (*Project, error) {
	db, err := ensureDB(ctx)
	if err != nil {
		return nil, err
	}
	defer releaseDB(db)

	p, err := scanProject(db.QueryRowContext(ctx, `
		SELECT id, title, repo_path, last_opened_at, created_at
		FROM canvas_projects ORDER BY last_opened_at DESC, created_at DESC LIMIT 1`))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

// TouchProject updates last_opened_at to now.
func TouchProject(ctx context.Context, id string) (Project, error) {
	if strings.TrimSpace(id) == "" {
		return Project{}, errors.New("fabrik: id is required")
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return Project{}, err
	}
	defer releaseDB(db)

	ts := nowRFC3339()
	res, err := execWrite(ctx, db, `
		UPDATE canvas_projects SET last_opened_at = ? WHERE id = ?`,
		ts, strings.TrimSpace(id))
	if err != nil {
		return Project{}, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return Project{}, err
	}
	if n == 0 {
		return Project{}, fmt.Errorf("fabrik: canvas project %s not found", id)
	}
	return getProjectWithDB(ctx, db, strings.TrimSpace(id))
}

// RenameProject updates the project title.
func RenameProject(ctx context.Context, id, title string) (Project, error) {
	title = strings.TrimSpace(title)
	if strings.TrimSpace(id) == "" {
		return Project{}, errors.New("fabrik: id is required")
	}
	if title == "" {
		return Project{}, errors.New("fabrik: --title is required")
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return Project{}, err
	}
	defer releaseDB(db)

	res, err := execWrite(ctx, db, `
		UPDATE canvas_projects SET title = ? WHERE id = ?`,
		title, strings.TrimSpace(id))
	if err != nil {
		return Project{}, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return Project{}, err
	}
	if n == 0 {
		return Project{}, fmt.Errorf("fabrik: canvas project %s not found", id)
	}
	return getProjectWithDB(ctx, db, strings.TrimSpace(id))
}

// ValidateRepoPath trims/cleans repoPath, requires it to be an existing directory,
// and returns the absolute path for storage.
func ValidateRepoPath(repoPath string) (string, error) {
	cleaned := strings.TrimSpace(repoPath)
	if cleaned == "" {
		return "", errors.New("fabrik: --repo is required")
	}
	abs, err := filepath.Abs(cleaned)
	if err != nil {
		return "", fmt.Errorf("fabrik: invalid repo path %q: %w", cleaned, err)
	}
	info, err := os.Stat(abs)
	if err != nil {
		if os.IsNotExist(err) {
			return "", fmt.Errorf("fabrik: repo path %q does not exist", cleaned)
		}
		return "", fmt.Errorf("fabrik: repo path %q unreadable: %w", cleaned, err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("fabrik: repo path %q is not a directory", cleaned)
	}
	return abs, nil
}

// EnsureProjectBoardForRepo returns the project linked to repoPath (creating it
// when none matches) and that project's first board (creating "Main" when none
// exists). title defaults to the repo folder name for a new project.
func EnsureProjectBoardForRepo(ctx context.Context, title, repoPath string) (Project, Board, error) {
	abs, err := ValidateRepoPath(repoPath)
	if err != nil {
		return Project{}, Board{}, err
	}
	projects, err := ListProjects(ctx)
	if err != nil {
		return Project{}, Board{}, err
	}
	var proj *Project
	for i := range projects {
		if projects[i].RepoPath != nil && sameRepoPath(*projects[i].RepoPath, abs) {
			p := projects[i]
			proj = &p
			break
		}
	}
	if proj == nil {
		effectiveTitle := strings.TrimSpace(title)
		if effectiveTitle == "" {
			effectiveTitle = filepath.Base(abs)
		}
		created, cerr := CreateProject(ctx, effectiveTitle, abs)
		if cerr != nil {
			return Project{}, Board{}, cerr
		}
		proj = &created
	}
	boards, err := ListBoards(ctx, proj.ID)
	if err != nil {
		return Project{}, Board{}, err
	}
	if len(boards) > 0 {
		return *proj, boards[0], nil
	}
	board, err := CreateBoard(ctx, proj.ID, "Main")
	if err != nil {
		return Project{}, Board{}, err
	}
	return *proj, board, nil
}

// IsVirtual reports whether a project has no linked repo (repo_path NULL).
// Virtual projects get no graph grounding and no promote until linked (G03/P01).
func IsVirtual(p Project) bool {
	return p.RepoPath == nil || strings.TrimSpace(*p.RepoPath) == ""
}

// RequireRepo fails on virtual projects with a clear link-first message.
// P01 (promote) and graph grounding call this before touching a repo.
func RequireRepo(p Project) error {
	if IsVirtual(p) {
		return fmt.Errorf("fabrik: virtual project - link repo first (project %s has no repo_path; "+
			"no graph grounding, no promote on virtual projects)", strings.TrimSpace(p.ID))
	}
	return nil
}

// RequireLinked is an alias of RequireRepo for canvasthink callers.
func RequireLinked(p Project) error {
	return RequireRepo(p)
}

// LinkRepo validates repoPath is an existing directory and stores it on the project.
func LinkRepo(ctx context.Context, id, repoPath string) (Project, error) {
	if strings.TrimSpace(id) == "" {
		return Project{}, errors.New("fabrik: id is required")
	}
	abs, err := ValidateRepoPath(repoPath)
	if err != nil {
		return Project{}, err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return Project{}, err
	}
	defer releaseDB(db)

	res, err := execWrite(ctx, db, `
		UPDATE canvas_projects SET repo_path = ? WHERE id = ?`,
		abs, strings.TrimSpace(id))
	if err != nil {
		return Project{}, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return Project{}, err
	}
	if n == 0 {
		return Project{}, fmt.Errorf("fabrik: canvas project %s not found", id)
	}
	return getProjectWithDB(ctx, db, strings.TrimSpace(id))
}

// UnlinkRepo clears repo_path (NULL = virtual project).
func UnlinkRepo(ctx context.Context, id string) (Project, error) {
	if strings.TrimSpace(id) == "" {
		return Project{}, errors.New("fabrik: id is required")
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return Project{}, err
	}
	defer releaseDB(db)

	res, err := execWrite(ctx, db, `
		UPDATE canvas_projects SET repo_path = NULL WHERE id = ?`,
		strings.TrimSpace(id))
	if err != nil {
		return Project{}, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return Project{}, err
	}
	if n == 0 {
		return Project{}, fmt.Errorf("fabrik: canvas project %s not found", id)
	}
	return getProjectWithDB(ctx, db, strings.TrimSpace(id))
}

// DeleteProject removes a project (boards/thoughts cascade via FK).
func DeleteProject(ctx context.Context, id string) error {
	if strings.TrimSpace(id) == "" {
		return errors.New("fabrik: id is required")
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return err
	}
	defer releaseDB(db)

	res, err := execWrite(ctx, db, `DELETE FROM canvas_projects WHERE id = ?`, strings.TrimSpace(id))
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("fabrik: canvas project %s not found", id)
	}
	return nil
}

// TableExists reports whether a canvas table exists (used by tests).
func TableExists(ctx context.Context, table string) (bool, error) {
	db, err := ensureDB(ctx)
	if err != nil {
		return false, err
	}
	defer releaseDB(db)
	var n int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?`, table).Scan(&n); err != nil {
		return false, err
	}
	return n == 1, nil
}
