package canvasstore

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/store"
)

// Skill file/size caps.
const (
	SkillMaxFileBytes = 1 << 20 // 1 MiB UTF-8 per file
	SkillMaxFiles     = 512
	SkillMaxTotal     = 8 << 20 // 8 MiB total per skill
)

// Skill is a reusable prompt bundle stored in canvas_skills.
type Skill struct {
	ID          string `json:"id"`
	Slug        string `json:"slug"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Content     string `json:"content"`
	SourceKind  string `json:"source_kind"`
	SourceURL   string `json:"source_url"`
	Revision    string `json:"revision"`
	CreatedAt   string `json:"created_at"`
	UpdatedAt   string `json:"updated_at"`
}

// SkillFile is one supporting file of a skill.
type SkillFile struct {
	ID        string `json:"id"`
	SkillID   string `json:"skill_id"`
	RelPath   string `json:"rel_path"`
	Content   string `json:"content"`
	SHA256    string `json:"sha256"`
	UpdatedAt string `json:"updated_at"`
}

// AgentSkillBinding links an agent to a skill with an enabled flag.
type AgentSkillBinding struct {
	AgentID string `json:"agent_id"`
	SkillID string `json:"skill_id"`
	Enabled bool   `json:"enabled"`
}

// SkillInput carries create/update fields.
type SkillInput struct {
	Slug        string
	Name        string
	Description string
	Content     string
	SourceKind  string
	SourceURL   string
	Revision    string
}

func normalizeSkillSlug(s string) (string, error) {
	v := strings.ToLower(strings.TrimSpace(s))
	if v == "" {
		return "", errors.New("fabrik: skill slug is required")
	}
	for _, r := range v {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			continue
		}
		return "", fmt.Errorf("fabrik: invalid skill slug %q (want [a-z0-9-_])", s)
	}
	return v, nil
}

func normalizeSkillSource(s string) (string, error) {
	v := strings.ToLower(strings.TrimSpace(s))
	if v == "" {
		return "manual", nil
	}
	switch v {
	case "manual", "local", "url", "embedded":
		return v, nil
	default:
		return "", fmt.Errorf("fabrik: invalid skill source %q (want manual|local|url|embedded)", s)
	}
}

func scanSkill(row *sql.Row) (Skill, error) {
	var s Skill
	if err := row.Scan(&s.ID, &s.Slug, &s.Name, &s.Description, &s.Content,
		&s.SourceKind, &s.SourceURL, &s.Revision, &s.CreatedAt, &s.UpdatedAt); err != nil {
		return Skill{}, err
	}
	return s, nil
}

// CreateSkill inserts a skill.
func CreateSkill(ctx context.Context, in SkillInput) (Skill, error) {
	slug, err := normalizeSkillSlug(in.Slug)
	if err != nil {
		return Skill{}, err
	}
	kind, err := normalizeSkillSource(in.SourceKind)
	if err != nil {
		return Skill{}, err
	}
	if len(in.Content) > SkillMaxTotal {
		return Skill{}, fmt.Errorf("fabrik: skill content exceeds %d bytes", SkillMaxTotal)
	}
	id, err := store.NewHashID("csk-")
	if err != nil {
		return Skill{}, err
	}
	ts := nowRFC3339()
	db, err := ensureDB(ctx)
	if err != nil {
		return Skill{}, err
	}
	defer releaseDB(db)
	if _, err := execWrite(ctx, db, `
		INSERT INTO canvas_skills (id, slug, name, description, content, source_kind, source_url,
			revision, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, slug, strings.TrimSpace(in.Name), strings.TrimSpace(in.Description), in.Content,
		kind, strings.TrimSpace(in.SourceURL), strings.TrimSpace(in.Revision), ts, ts); err != nil {
		return Skill{}, err
	}
	return GetSkill(ctx, id)
}

// GetSkill fetches a skill by id.
func GetSkill(ctx context.Context, id string) (Skill, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return Skill{}, errors.New("fabrik: skill id is required")
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return Skill{}, err
	}
	defer releaseDB(db)
	s, err := scanSkill(db.QueryRowContext(ctx, `
		SELECT id, slug, name, description, content, source_kind, source_url, revision, created_at, updated_at
		FROM canvas_skills WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Skill{}, fmt.Errorf("fabrik: skill %s not found", id)
	}
	return s, err
}

// GetSkillBySlug fetches a skill by slug.
func GetSkillBySlug(ctx context.Context, slug string) (Skill, error) {
	slug = strings.ToLower(strings.TrimSpace(slug))
	if slug == "" {
		return Skill{}, errors.New("fabrik: skill slug is required")
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return Skill{}, err
	}
	defer releaseDB(db)
	s, err := scanSkill(db.QueryRowContext(ctx, `
		SELECT id, slug, name, description, content, source_kind, source_url, revision, created_at, updated_at
		FROM canvas_skills WHERE slug = ?`, slug))
	if errors.Is(err, sql.ErrNoRows) {
		return Skill{}, fmt.Errorf("fabrik: skill %q not found", slug)
	}
	return s, err
}

// ListSkills returns all skills ordered by slug.
func ListSkills(ctx context.Context) ([]Skill, error) {
	db, err := ensureDB(ctx)
	if err != nil {
		return nil, err
	}
	defer releaseDB(db)
	rows, err := db.QueryContext(ctx, `
		SELECT id, slug, name, description, content, source_kind, source_url, revision, created_at, updated_at
		FROM canvas_skills ORDER BY slug`)
	if err != nil {
		return nil, err
	}
	defer closeQuiet(rows)
	var out []Skill
	for rows.Next() {
		var s Skill
		if err := rows.Scan(&s.ID, &s.Slug, &s.Name, &s.Description, &s.Content,
			&s.SourceKind, &s.SourceURL, &s.Revision, &s.CreatedAt, &s.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	if out == nil {
		out = []Skill{}
	}
	return out, rows.Err()
}

// UpdateSkill replaces mutable fields (slug immutable).
func UpdateSkill(ctx context.Context, id string, in SkillInput) (Skill, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return Skill{}, errors.New("fabrik: skill id is required")
	}
	existing, err := GetSkill(ctx, id)
	if err != nil {
		return Skill{}, err
	}
	kind := existing.SourceKind
	if strings.TrimSpace(in.SourceKind) != "" {
		if kind, err = normalizeSkillSource(in.SourceKind); err != nil {
			return Skill{}, err
		}
	}
	content := orDefault(in.Content, existing.Content)
	if in.Content != "" && len(in.Content) > SkillMaxTotal {
		return Skill{}, fmt.Errorf("fabrik: skill content exceeds %d bytes", SkillMaxTotal)
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return Skill{}, err
	}
	defer releaseDB(db)
	ts := nowRFC3339()
	if _, err := execWrite(ctx, db, `
		UPDATE canvas_skills SET name = ?, description = ?, content = ?, source_kind = ?,
		  source_url = ?, revision = ?, updated_at = ? WHERE id = ?`,
		orDefault(strings.TrimSpace(in.Name), existing.Name),
		orDefault(strings.TrimSpace(in.Description), existing.Description),
		content, kind,
		orDefault(strings.TrimSpace(in.SourceURL), existing.SourceURL),
		orDefault(strings.TrimSpace(in.Revision), existing.Revision),
		ts, id); err != nil {
		return Skill{}, err
	}
	return GetSkill(ctx, id)
}

// DeleteSkill removes a skill and its files/bindings.
func DeleteSkill(ctx context.Context, id string) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return errors.New("fabrik: skill id is required")
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return err
	}
	defer releaseDB(db)
	res, err := execWrite(ctx, db, `DELETE FROM canvas_skills WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("fabrik: skill %s not found", id)
	}
	return nil
}

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func cleanRelPath(p string) (string, error) {
	p = strings.TrimSpace(p)
	if p == "" {
		return "", errors.New("fabrik: skill file path is required")
	}
	p = filepath.ToSlash(p)
	p = strings.TrimPrefix(p, "./")
	if strings.HasPrefix(p, "/") || strings.HasPrefix(p, "../") || strings.Contains(p, "/../") {
		return "", fmt.Errorf("fabrik: invalid skill file path %q", p)
	}
	cleaned := filepath.ToSlash(filepath.Clean(p))
	if cleaned == "." || strings.HasPrefix(cleaned, "../") {
		return "", fmt.Errorf("fabrik: invalid skill file path %q", p)
	}
	return cleaned, nil
}

// UpsertSkillFile validates caps and inserts/replaces one supporting file.
func UpsertSkillFile(ctx context.Context, skillID, relPath, content string) (SkillFile, error) {
	skillID = strings.TrimSpace(skillID)
	if skillID == "" {
		return SkillFile{}, errors.New("fabrik: skill id is required")
	}
	rel, err := cleanRelPath(relPath)
	if err != nil {
		return SkillFile{}, err
	}
	if len(content) > SkillMaxFileBytes {
		return SkillFile{}, fmt.Errorf("fabrik: skill file %q exceeds 1 MiB", rel)
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return SkillFile{}, err
	}
	defer releaseDB(db)
	var count int
	var total int
	rows, err := db.QueryContext(ctx, `SELECT rel_path, LENGTH(content) FROM canvas_skill_files WHERE skill_id = ?`,
		skillID)
	if err != nil {
		return SkillFile{}, err
	}
	exists := false
	for rows.Next() {
		var rp string
		var ln int
		if err3 := rows.Scan(&rp, &ln); err3 != nil {
			closeQuiet(rows)
			return SkillFile{}, err3
		}
		if rp == rel {
			exists = true
			continue
		}
		count++
		total += ln
	}
	if rerr := rows.Err(); rerr != nil {
		return SkillFile{}, rerr
	}
	closeQuiet(rows)
	if !exists {
		count++
	}
	if count > SkillMaxFiles {
		return SkillFile{}, fmt.Errorf("fabrik: skill exceeds %d files", SkillMaxFiles)
	}
	if total+len(content) > SkillMaxTotal {
		return SkillFile{}, fmt.Errorf("fabrik: skill exceeds 8 MiB total")
	}
	id, err := store.NewHashID("csf-")
	if err != nil {
		return SkillFile{}, err
	}
	ts := nowRFC3339()
	if _, err2 := execWrite(ctx, db, `
		INSERT INTO canvas_skill_files (id, skill_id, rel_path, content, sha256, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(skill_id,
			rel_path) DO UPDATE SET content = excluded.content, sha256 = excluded.sha256, updated_at = excluded.updated_at`,
		id, skillID, rel, content, sha256Hex(content), ts); err2 != nil {
		return SkillFile{}, err2
	}
	var out SkillFile
	err = db.QueryRowContext(ctx, `
		SELECT id, skill_id, rel_path, content, sha256, updated_at
		FROM canvas_skill_files WHERE skill_id = ? AND rel_path = ?`, skillID, rel).Scan(
		&out.ID, &out.SkillID, &out.RelPath, &out.Content, &out.SHA256, &out.UpdatedAt)
	return out, err
}

// ListSkillFiles returns supporting files for a skill.
func ListSkillFiles(ctx context.Context, skillID string) ([]SkillFile, error) {
	db, err := ensureDB(ctx)
	if err != nil {
		return nil, err
	}
	defer releaseDB(db)
	rows, err := db.QueryContext(ctx, `
		SELECT id, skill_id, rel_path, content, sha256, updated_at
		FROM canvas_skill_files WHERE skill_id = ? ORDER BY rel_path`, strings.TrimSpace(skillID))
	if err != nil {
		return nil, err
	}
	defer closeQuiet(rows)
	var out []SkillFile
	for rows.Next() {
		var f SkillFile
		if err := rows.Scan(&f.ID, &f.SkillID, &f.RelPath, &f.Content, &f.SHA256, &f.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	if out == nil {
		out = []SkillFile{}
	}
	return out, rows.Err()
}

// DeleteSkillFile removes one supporting file.
func DeleteSkillFile(ctx context.Context, skillID, relPath string) error {
	rel, err := cleanRelPath(relPath)
	if err != nil {
		return err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return err
	}
	defer releaseDB(db)
	_, err = execWrite(ctx, db, `DELETE FROM canvas_skill_files WHERE skill_id = ? AND rel_path = ?`,
		strings.TrimSpace(skillID), rel)
	return err
}

// SetAgentSkillEnabled binds/unbinds a skill to an agent.
func SetAgentSkillEnabled(ctx context.Context, agentID, skillID string, enabled bool) error {
	agentID = strings.TrimSpace(agentID)
	skillID = strings.TrimSpace(skillID)
	if agentID == "" || skillID == "" {
		return errors.New("fabrik: agent id and skill id are required")
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return err
	}
	defer releaseDB(db)
	en := 0
	if enabled {
		en = 1
	}
	_, err = execWrite(ctx, db, `
		INSERT INTO canvas_agent_skills (agent_id, skill_id, enabled) VALUES (?, ?, ?)
		ON CONFLICT(agent_id, skill_id) DO UPDATE SET enabled = excluded.enabled`,
		agentID, skillID, en)
	return err
}

// ListAgentSkills returns skill bindings for an agent.
func ListAgentSkills(ctx context.Context, agentID string) ([]AgentSkillBinding, error) {
	db, err := ensureDB(ctx)
	if err != nil {
		return nil, err
	}
	defer releaseDB(db)
	rows, err := db.QueryContext(ctx, `
		SELECT agent_id, skill_id, enabled FROM canvas_agent_skills WHERE agent_id = ?`, strings.TrimSpace(agentID))
	if err != nil {
		return nil, err
	}
	defer closeQuiet(rows)
	var out []AgentSkillBinding
	for rows.Next() {
		var b AgentSkillBinding
		var en int
		if err := rows.Scan(&b.AgentID, &b.SkillID, &en); err != nil {
			return nil, err
		}
		b.Enabled = en == 1
		out = append(out, b)
	}
	if out == nil {
		out = []AgentSkillBinding{}
	}
	return out, rows.Err()
}

// ListSkillAgents returns agent bindings for a skill.
func ListSkillAgents(ctx context.Context, skillID string) ([]AgentSkillBinding, error) {
	db, err := ensureDB(ctx)
	if err != nil {
		return nil, err
	}
	defer releaseDB(db)
	rows, err := db.QueryContext(ctx, `
		SELECT agent_id, skill_id, enabled FROM canvas_agent_skills WHERE skill_id = ?`, strings.TrimSpace(skillID))
	if err != nil {
		return nil, err
	}
	defer closeQuiet(rows)
	var out []AgentSkillBinding
	for rows.Next() {
		var b AgentSkillBinding
		var en int
		if err := rows.Scan(&b.AgentID, &b.SkillID, &en); err != nil {
			return nil, err
		}
		b.Enabled = en == 1
		out = append(out, b)
	}
	if out == nil {
		out = []AgentSkillBinding{}
	}
	return out, rows.Err()
}

// getWithContext issues a GET bound to ctx, so an import or refresh never outlives
// the caller's request.
func getWithContext(ctx context.Context, client *http.Client, url string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	return client.Do(req) //nolint:gosec // G107: URL comes from an explicit user import request.
}

// refreshImportedLocalSkill handles the "slug is already imported" case: reuse the
// stored skill and refresh its content instead of failing the import.
func refreshImportedLocalSkill(ctx context.Context, slug, dir, content string, createErr error) (Skill, error) {
	existing, gerr := GetSkillBySlug(ctx, slug)
	if gerr != nil {
		return Skill{}, createErr
	}
	in := SkillInput{Content: content, SourceKind: "local", SourceURL: dir}
	if _, uerr := UpdateSkill(ctx, existing.ID, in); uerr != nil {
		return Skill{}, uerr
	}
	return GetSkill(ctx, existing.ID)
}

// ImportLocalSkillDir imports a directory containing SKILL.md + supporting files.
func ImportLocalSkillDir(ctx context.Context, dir, slug string) (Skill, error) {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return Skill{}, errors.New("fabrik: skill dir is required")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return Skill{}, err
	}
	raw, err := os.ReadFile(filepath.Join(dir, "SKILL.md")) //nolint:gosec // G304: caller-supplied skill dir.
	if err != nil {
		return Skill{}, fmt.Errorf("fabrik: skill dir needs SKILL.md: %w", err)
	}
	s, err := CreateSkill(ctx, SkillInput{Slug: slug, Name: slug, Content: string(raw), SourceKind: "local",
		SourceURL: dir})
	if err != nil {
		s, err = refreshImportedLocalSkill(ctx, slug, dir, string(raw), err)
		if err != nil {
			return Skill{}, err
		}
	}
	for _, e := range entries {
		if e.IsDir() || e.Name() == "SKILL.md" {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name())) //nolint:gosec // G304: entry of the skill dir.
		if err != nil {
			return Skill{}, err
		}
		if _, err := UpsertSkillFile(ctx, s.ID, e.Name(), string(b)); err != nil {
			return Skill{}, err
		}
	}
	// Recurse one level for subdirs (bounded).
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		sub := filepath.Join(dir, e.Name())
		subEntries, err := os.ReadDir(sub)
		if err != nil {
			continue
		}
		for _, se := range subEntries {
			if se.IsDir() {
				continue
			}
			b, err := os.ReadFile(filepath.Join(sub, se.Name())) //nolint:gosec // G304: entry of the skill dir.
			if err != nil {
				continue
			}
			if _, err := UpsertSkillFile(ctx, s.ID, e.Name()+"/"+se.Name(), string(b)); err != nil {
				return Skill{}, err
			}
		}
	}
	return GetSkill(ctx, s.ID)
}

// ImportSkillZip imports a .zip bundle with SKILL.md at root.
func ImportSkillZip(ctx context.Context, zipPath, slug string) (Skill, error) {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return Skill{}, err
	}
	defer closeQuiet(r)
	var main string
	files := map[string]string{}
	for _, f := range r.File {
		if f.FileInfo().IsDir() {
			continue
		}
		rc, err4 := f.Open()
		if err4 != nil {
			return Skill{}, err4
		}
		b, err4 := io.ReadAll(io.LimitReader(rc, SkillMaxTotal+1))
		closeQuiet(rc)
		if err4 != nil {
			return Skill{}, err4
		}
		name := strings.TrimPrefix(filepath.ToSlash(f.Name), "./")
		if name == "SKILL.md" || strings.HasSuffix(name, "/SKILL.md") {
			main = string(b)
		} else {
			files[name] = string(b)
		}
	}
	if strings.TrimSpace(main) == "" {
		return Skill{}, errors.New("fabrik: skill zip needs SKILL.md")
	}
	s, err := CreateSkill(ctx, SkillInput{Slug: slug, Name: slug, Content: main, SourceKind: "local", SourceURL: zipPath})
	if err != nil {
		return Skill{}, err
	}
	for name, body := range files {
		if _, err := UpsertSkillFile(ctx, s.ID, name, body); err != nil {
			return Skill{}, err
		}
	}
	return GetSkill(ctx, s.ID)
}

// ImportSkillURL fetches SKILL.md content from a URL and stores it as a skill.
func ImportSkillURL(ctx context.Context, url, slug string) (Skill, error) {
	url = strings.TrimSpace(url)
	if url == "" {
		return Skill{}, errors.New("fabrik: skill url is required")
	}
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := getWithContext(ctx, client, url)
	if err != nil {
		return Skill{}, err
	}
	defer closeQuiet(resp.Body)
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return Skill{}, fmt.Errorf("fabrik: skill url returned %s", resp.Status)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, SkillMaxTotal+1))
	if err != nil {
		return Skill{}, err
	}
	if len(b) > SkillMaxTotal {
		return Skill{}, fmt.Errorf("fabrik: skill url body exceeds %d bytes", SkillMaxTotal)
	}
	return CreateSkill(ctx, SkillInput{Slug: slug, Name: slug, Content: string(b), SourceKind: "url", SourceURL: url})
}

// RefreshSkillFromSource re-reads a local dir or URL source.
func RefreshSkillFromSource(ctx context.Context, skillID string) (Skill, error) {
	s, err := GetSkill(ctx, skillID)
	if err != nil {
		return Skill{}, err
	}
	switch s.SourceKind {
	case "local":
		if strings.TrimSpace(s.SourceURL) == "" {
			return Skill{}, errors.New("fabrik: skill has no local source to refresh")
		}
		info, err := os.Stat(s.SourceURL)
		if err != nil {
			return Skill{}, err
		}
		if info.IsDir() {
			raw, err4 := os.ReadFile(filepath.Join(s.SourceURL, "SKILL.md"))
			if err4 != nil {
				return Skill{}, err4
			}
			return UpdateSkill(ctx, s.ID, SkillInput{Content: string(raw), Revision: time.Now().UTC().Format(time.RFC3339)})
		}
		raw, err := os.ReadFile(s.SourceURL)
		if err != nil {
			return Skill{}, err
		}
		return UpdateSkill(ctx, s.ID, SkillInput{Content: string(raw), Revision: time.Now().UTC().Format(time.RFC3339)})
	case "url":
		client := &http.Client{Timeout: 30 * time.Second}
		resp, err := getWithContext(ctx, client, s.SourceURL)
		if err != nil {
			return Skill{}, err
		}
		defer closeQuiet(resp.Body)
		b, err := io.ReadAll(io.LimitReader(resp.Body, SkillMaxTotal+1))
		if err != nil {
			return Skill{}, err
		}
		return UpdateSkill(ctx, s.ID, SkillInput{Content: string(b), Revision: time.Now().UTC().Format(time.RFC3339)})
	default:
		return Skill{}, fmt.Errorf("fabrik: skill source %q is not refreshable", s.SourceKind)
	}
}

// ScanLocalRuntimeSkills lists skill dirs under well-known runtime roots without importing.
func ScanLocalRuntimeSkills() []string {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil
	}
	roots := []string{
		filepath.Join(home, ".claude", "skills"),
		filepath.Join(home, ".agents", "skills"),
		filepath.Join(home, ".config", "opencode", "skills"),
	}
	var out []string
	for _, root := range roots {
		entries, err := os.ReadDir(root)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			out = append(out, filepath.Join(root, e.Name()))
		}
	}
	return out
}

var _ = json.Marshal
