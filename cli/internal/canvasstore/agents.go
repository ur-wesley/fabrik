package canvasstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/agentdef"
	"github.com/ur-wesley/fabrik/cli/internal/store"
)

// AgentRole values for canvas_agents.role.
const (
	AgentRoleTeammate = "teammate"
	AgentRoleLead     = "lead"
	AgentRoleSystem   = "system"
)

// AgentProfile is one first-class teammate/lead agent stored in canvas_agents.
type AgentProfile struct { //nolint:govet // fieldalignment: JSON shape mirrors the API; order is documented.
	ID                   string            `json:"id"`
	Slug                 string            `json:"slug"`
	Name                 string            `json:"name"`
	Avatar               string            `json:"avatar"`
	Description          string            `json:"description"`
	Instructions         string            `json:"instructions"`
	ConversationStarters []string          `json:"conversation_starters"`
	Role                 string            `json:"role"`
	BuiltinTemplate      string            `json:"builtin_template"`
	Provider             string            `json:"provider"`
	Model                string            `json:"model"`
	ThinkingLevel        string            `json:"thinking_level"`
	AccessMode           string            `json:"access_mode"`
	MaxConcurrentRuns    int               `json:"max_concurrent_runs"`
	CustomEnv            map[string]string `json:"custom_env,omitempty"`
	ExtraArgs            []string          `json:"extra_args,omitempty"`
	MCPOverrides         map[string]bool   `json:"mcp_overrides,omitempty"`
	DisabledLocalSkills  []string          `json:"disabled_local_skills,omitempty"`
	ArchivedAt           string            `json:"archived_at,omitempty"`
	CreatedAt            string            `json:"created_at"`
	UpdatedAt            string            `json:"updated_at"`
}

// AgentInput carries create/update fields for an agent profile.
type AgentInput struct { //nolint:govet // fieldalignment: mirrors AgentProfile; layout churn not worth it.
	Slug                 string
	Name                 string
	Avatar               string
	Description          string
	Instructions         string
	ConversationStarters []string
	Role                 string
	BuiltinTemplate      string
	Provider             string
	Model                string
	ThinkingLevel        string
	AccessMode           string
	MaxConcurrentRuns    int
	CustomEnv            map[string]string
	ExtraArgs            []string
	MCPOverrides         map[string]bool
	DisabledLocalSkills  []string
}

func normalizeAgentSlug(s string) (string, error) {
	v := strings.ToLower(strings.TrimSpace(s))
	if v == "" {
		return "", errors.New("fabrik: agent slug is required")
	}
	for _, r := range v {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			continue
		}
		return "", fmt.Errorf("fabrik: invalid agent slug %q (want [a-z0-9-_])", s)
	}
	return v, nil
}

func normalizeAgentRole(s string) (string, error) {
	v := strings.ToLower(strings.TrimSpace(s))
	if v == "" {
		return AgentRoleTeammate, nil
	}
	switch v {
	case AgentRoleTeammate, AgentRoleLead, AgentRoleSystem:
		return v, nil
	default:
		return "", fmt.Errorf("fabrik: invalid agent role %q (want teammate|lead|system)", s)
	}
}

func scanAgent(row *sql.Row) (AgentProfile, error) {
	var a AgentProfile
	var starters, customEnv, extraArgs, mcpOv, disabled string
	var maxRuns int
	if err := row.Scan(&a.ID, &a.Slug, &a.Name, &a.Avatar, &a.Description,
		&a.Instructions, &starters, &a.Role, &a.BuiltinTemplate, &a.Provider,
		&a.Model, &a.ThinkingLevel, &a.AccessMode, &maxRuns,
		&customEnv, &extraArgs, &mcpOv, &disabled,
		&a.ArchivedAt, &a.CreatedAt, &a.UpdatedAt); err != nil {
		return AgentProfile{}, err
	}
	a.MaxConcurrentRuns = maxRuns
	unmarshalQuiet(starters, &a.ConversationStarters)
	if a.ConversationStarters == nil {
		a.ConversationStarters = []string{}
	}
	unmarshalQuiet(customEnv, &a.CustomEnv)
	unmarshalQuiet(extraArgs, &a.ExtraArgs)
	unmarshalQuiet(mcpOv, &a.MCPOverrides)
	unmarshalQuiet(disabled, &a.DisabledLocalSkills)
	if a.ExtraArgs == nil {
		a.ExtraArgs = []string{}
	}
	if a.DisabledLocalSkills == nil {
		a.DisabledLocalSkills = []string{}
	}
	return a, nil
}

func scanAgentRows(rows *sql.Rows) ([]AgentProfile, error) {
	defer closeQuiet(rows)
	var out []AgentProfile
	for rows.Next() {
		var a AgentProfile
		var starters, customEnv, extraArgs, mcpOv, disabled string
		var maxRuns int
		if err := rows.Scan(&a.ID, &a.Slug, &a.Name, &a.Avatar, &a.Description,
			&a.Instructions, &starters, &a.Role, &a.BuiltinTemplate, &a.Provider,
			&a.Model, &a.ThinkingLevel, &a.AccessMode, &maxRuns,
			&customEnv, &extraArgs, &mcpOv, &disabled,
			&a.ArchivedAt, &a.CreatedAt, &a.UpdatedAt); err != nil {
			return nil, err
		}
		a.MaxConcurrentRuns = maxRuns
		unmarshalQuiet(starters, &a.ConversationStarters)
		if a.ConversationStarters == nil {
			a.ConversationStarters = []string{}
		}
		unmarshalQuiet(customEnv, &a.CustomEnv)
		unmarshalQuiet(extraArgs, &a.ExtraArgs)
		unmarshalQuiet(mcpOv, &a.MCPOverrides)
		unmarshalQuiet(disabled, &a.DisabledLocalSkills)
		if a.ExtraArgs == nil {
			a.ExtraArgs = []string{}
		}
		if a.DisabledLocalSkills == nil {
			a.DisabledLocalSkills = []string{}
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func marshalAgentJSON(v any, fallback string) string {
	if v == nil {
		return fallback
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return fallback
	}
	return string(raw)
}

func applyAgentInput(in AgentInput) (slug, role, thinking, access string, maxRuns int, err error) {
	slug, err = normalizeAgentSlug(in.Slug)
	if err != nil {
		return "", "", "", "", 0, err
	}
	role, err = normalizeAgentRole(in.Role)
	if err != nil {
		return "", "", "", "", 0, err
	}
	thinking = strings.ToLower(strings.TrimSpace(in.ThinkingLevel))
	if thinking == "" {
		thinking = ThinkingAuto
	} else if _, nerr := NormalizeThinkingLevel(thinking); nerr != nil {
		return "", "", "", "", 0, nerr
	}
	access = strings.TrimSpace(in.AccessMode)
	if access == "" {
		access = AccessModeFull
	} else if _, nerr := NormalizeAccessMode(access); nerr != nil {
		return "", "", "", "", 0, nerr
	}
	maxRuns = in.MaxConcurrentRuns
	if maxRuns <= 0 {
		maxRuns = 1
	}
	if in.Provider != "" {
		if _, nerr := NormalizeACPProvider(in.Provider); nerr != nil {
			return "", "", "", "", 0, nerr
		}
	}
	if len(in.ConversationStarters) > 3 {
		return "", "", "", "", 0, fmt.Errorf("fabrik: at most 3 conversation starters allowed")
	}
	return slug, role, thinking, access, maxRuns, nil
}

// CreateAgent inserts a new agent profile.
func CreateAgent(ctx context.Context, in AgentInput) (AgentProfile, error) {
	slug, role, thinking, access, maxRuns, err := applyAgentInput(in)
	if err != nil {
		return AgentProfile{}, err
	}
	starters := in.ConversationStarters
	if starters == nil {
		starters = []string{}
	}
	id, err := store.NewHashID("cag-")
	if err != nil {
		return AgentProfile{}, err
	}
	ts := nowRFC3339()
	db, err := ensureDB(ctx)
	if err != nil {
		return AgentProfile{}, err
	}
	defer releaseDB(db)
	if _, err := execWrite(ctx, db, `
		INSERT INTO canvas_agents (id, slug, name, avatar, description, instructions,
		  conversation_starters_json, role, builtin_template, provider, model,
		  thinking_level, access_mode, max_concurrent_runs, custom_env_json,
		  extra_args_json, mcp_overrides_json, disabled_local_skills_json,
		  archived_at, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, '', ?, ?)`,
		id, slug, strings.TrimSpace(in.Name), strings.TrimSpace(in.Avatar),
		strings.TrimSpace(in.Description), in.Instructions,
		marshalAgentJSON(starters, "[]"), role, strings.TrimSpace(in.BuiltinTemplate),
		strings.ToLower(strings.TrimSpace(in.Provider)), strings.TrimSpace(in.Model),
		thinking, access, maxRuns,
		marshalAgentJSON(in.CustomEnv, "{}"), marshalAgentJSON(in.ExtraArgs, "[]"),
		marshalAgentJSON(in.MCPOverrides, "{}"), marshalAgentJSON(in.DisabledLocalSkills, "[]"),
		ts, ts); err != nil {
		return AgentProfile{}, err
	}
	return GetAgent(ctx, id)
}

// GetAgent fetches an agent by id.
func GetAgent(ctx context.Context, id string) (AgentProfile, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return AgentProfile{}, errors.New("fabrik: agent id is required")
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return AgentProfile{}, err
	}
	defer releaseDB(db)
	a, err := scanAgent(db.QueryRowContext(ctx, `
		SELECT id, slug, name, avatar, description, instructions,
		  conversation_starters_json, role, builtin_template, provider, model,
		  thinking_level, access_mode, max_concurrent_runs, custom_env_json,
		  extra_args_json, mcp_overrides_json, disabled_local_skills_json,
		  archived_at, created_at, updated_at
		FROM canvas_agents WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return AgentProfile{}, fmt.Errorf("fabrik: agent %s not found", id)
	}
	return a, err
}

// GetAgentBySlug fetches an agent by slug.
func GetAgentBySlug(ctx context.Context, slug string) (AgentProfile, error) {
	slug = strings.ToLower(strings.TrimSpace(slug))
	if slug == "" {
		return AgentProfile{}, errors.New("fabrik: agent slug is required")
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return AgentProfile{}, err
	}
	defer releaseDB(db)
	a, err := scanAgent(db.QueryRowContext(ctx, `
		SELECT id, slug, name, avatar, description, instructions,
		  conversation_starters_json, role, builtin_template, provider, model,
		  thinking_level, access_mode, max_concurrent_runs, custom_env_json,
		  extra_args_json, mcp_overrides_json, disabled_local_skills_json,
		  archived_at, created_at, updated_at
		FROM canvas_agents WHERE slug = ?`, slug))
	if errors.Is(err, sql.ErrNoRows) {
		return AgentProfile{}, fmt.Errorf("fabrik: agent %q not found", slug)
	}
	return a, err
}

// ListAgents returns agents ordered by slug; includeArchived adds archived rows.
func ListAgents(ctx context.Context, includeArchived bool) ([]AgentProfile, error) {
	db, err := ensureDB(ctx)
	if err != nil {
		return nil, err
	}
	defer releaseDB(db)
	q := `
		SELECT id, slug, name, avatar, description, instructions,
		  conversation_starters_json, role, builtin_template, provider, model,
		  thinking_level, access_mode, max_concurrent_runs, custom_env_json,
		  extra_args_json, mcp_overrides_json, disabled_local_skills_json,
		  archived_at, created_at, updated_at
		FROM canvas_agents`
	if !includeArchived {
		q += ` WHERE archived_at = ''`
	}
	q += ` ORDER BY slug`
	rows, err := db.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	out, err := scanAgentRows(rows)
	if err != nil {
		return nil, err
	}
	if out == nil {
		out = []AgentProfile{}
	}
	return out, nil
}

// UpdateAgent replaces mutable fields of an agent profile (slug immutable).
func UpdateAgent(ctx context.Context, id string, in AgentInput) (AgentProfile, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return AgentProfile{}, errors.New("fabrik: agent id is required")
	}
	existing, err := GetAgent(ctx, id)
	if err != nil {
		return AgentProfile{}, err
	}
	resolved, err := mergeAgentInput(existing, in)
	if err != nil {
		return AgentProfile{}, err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return AgentProfile{}, err
	}
	defer releaseDB(db)
	ts := nowRFC3339()
	if _, err := execWrite(ctx, db, `
		UPDATE canvas_agents SET name = ?, avatar = ?, description = ?, instructions = ?,
		  conversation_starters_json = ?, role = ?, builtin_template = ?, provider = ?,
		  model = ?, thinking_level = ?, access_mode = ?, max_concurrent_runs = ?,
		  custom_env_json = ?, extra_args_json = ?, mcp_overrides_json = ?,
		  disabled_local_skills_json = ?, updated_at = ? WHERE id = ?`,
		resolved.Name, resolved.Avatar, resolved.Description, resolved.Instructions,
		marshalAgentJSON(resolved.ConversationStarters, "[]"), resolved.Role, resolved.BuiltinTemplate,
		resolved.Provider,
		resolved.Model, resolved.ThinkingLevel, resolved.AccessMode, resolved.MaxConcurrentRuns,
		marshalAgentJSON(resolved.CustomEnv, "{}"), marshalAgentJSON(resolved.ExtraArgs, "[]"),
		marshalAgentJSON(resolved.MCPOverrides, "{}"), marshalAgentJSON(resolved.DisabledLocalSkills, "[]"),
		ts, id); err != nil {
		return AgentProfile{}, err
	}
	return GetAgent(ctx, id)
}

// mergeAgentInput validates in and fills every field left blank from existing, so
// a partial update keeps the stored profile. It answers "what should be written".
func mergeAgentInput(existing AgentProfile, in AgentInput) (AgentInput, error) {
	role, err := normalizeAgentRole(orDefault(in.Role, existing.Role))
	if err != nil {
		return AgentInput{}, err
	}
	thinking := strings.ToLower(strings.TrimSpace(in.ThinkingLevel))
	if thinking == "" {
		thinking = existing.ThinkingLevel
	} else if _, terr := NormalizeThinkingLevel(thinking); terr != nil {
		return AgentInput{}, terr
	}
	access := strings.TrimSpace(in.AccessMode)
	if access == "" {
		access = existing.AccessMode
	} else if _, aerr := NormalizeAccessMode(access); aerr != nil {
		return AgentInput{}, aerr
	}
	provider := existing.Provider
	if strings.TrimSpace(in.Provider) != "" {
		if _, perr := NormalizeACPProvider(in.Provider); perr != nil {
			return AgentInput{}, perr
		}
		provider = strings.ToLower(strings.TrimSpace(in.Provider))
	}
	maxRuns := in.MaxConcurrentRuns
	if maxRuns <= 0 {
		maxRuns = existing.MaxConcurrentRuns
		if maxRuns <= 0 {
			maxRuns = 1
		}
	}
	starters := in.ConversationStarters
	if starters == nil {
		starters = existing.ConversationStarters
	}
	if len(starters) > 3 {
		return AgentInput{}, fmt.Errorf("fabrik: at most 3 conversation starters allowed")
	}
	name := orDefault(strings.TrimSpace(in.Name), existing.Name)
	avatar := in.Avatar
	if strings.TrimSpace(in.Avatar) == "" && existing.Avatar != "" && in.Avatar == "" && name == existing.Name {
		avatar = existing.Avatar
	}
	return AgentInput{
		Slug:                 in.Slug,
		Name:                 name,
		Avatar:               avatar,
		Description:          orDefault(in.Description, existing.Description),
		Instructions:         orDefault(in.Instructions, existing.Instructions),
		ConversationStarters: starters,
		Role:                 role,
		BuiltinTemplate:      orDefault(strings.TrimSpace(in.BuiltinTemplate), existing.BuiltinTemplate),
		Provider:             provider,
		Model:                orDefault(in.Model, existing.Model),
		ThinkingLevel:        thinking,
		AccessMode:           access,
		MaxConcurrentRuns:    maxRuns,
		CustomEnv:            orNilMap(in.CustomEnv, existing.CustomEnv),
		ExtraArgs:            orNilSlice(in.ExtraArgs, existing.ExtraArgs),
		MCPOverrides:         orNilMap(in.MCPOverrides, existing.MCPOverrides),
		DisabledLocalSkills:  orNilSlice(in.DisabledLocalSkills, existing.DisabledLocalSkills),
	}, nil
}

func orNilMap[V any](next, fallback map[string]V) map[string]V {
	if next == nil {
		return fallback
	}
	return next
}

func orNilSlice(next, fallback []string) []string {
	if next == nil {
		return fallback
	}
	return next
}

func orDefault(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

// DuplicateAgent copies an agent profile under a new slug.
func DuplicateAgent(ctx context.Context, id, newSlug string) (AgentProfile, error) {
	src, err := GetAgent(ctx, id)
	if err != nil {
		return AgentProfile{}, err
	}
	slug, err := normalizeAgentSlug(newSlug)
	if err != nil {
		return AgentProfile{}, err
	}
	return CreateAgent(ctx, AgentInput{
		Slug: slug, Name: src.Name, Avatar: src.Avatar, Description: src.Description,
		Instructions: src.Instructions, ConversationStarters: src.ConversationStarters,
		Role: src.Role, BuiltinTemplate: src.BuiltinTemplate, Provider: src.Provider,
		Model: src.Model, ThinkingLevel: src.ThinkingLevel, AccessMode: src.AccessMode,
		MaxConcurrentRuns: src.MaxConcurrentRuns, CustomEnv: src.CustomEnv,
		ExtraArgs: src.ExtraArgs, MCPOverrides: src.MCPOverrides,
		DisabledLocalSkills: src.DisabledLocalSkills,
	})
}

// ArchiveAgent marks an agent archived. It fails when the agent is currently the
// leader of an active (non-archived) squad.
func ArchiveAgent(ctx context.Context, id string) (AgentProfile, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return AgentProfile{}, errors.New("fabrik: agent id is required")
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return AgentProfile{}, err
	}
	defer releaseDB(db)
	var slug string
	if err := db.QueryRowContext(ctx, `SELECT slug FROM canvas_agents WHERE id = ?`, id).Scan(&slug); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return AgentProfile{}, fmt.Errorf("fabrik: agent %s not found", id)
		}
		return AgentProfile{}, err
	}
	var n int
	if err := db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM canvas_squads WHERE leader_id = ? AND archived_at = ''`, id).Scan(&n); err != nil {
		return AgentProfile{}, err
	}
	if n > 0 {
		var squadSlug string
		//nolint:errcheck // a failed read only leaves the squad slug blank in the message.
		_ = db.QueryRowContext(ctx,
			`SELECT slug FROM canvas_squads WHERE leader_id = ? AND archived_at = '' LIMIT 1`,
			id).Scan(&squadSlug)
		return AgentProfile{}, fmt.Errorf(
			"fabrik: cannot archive agent %q: it is the leader of active squad %q (reassign the squad's lead first)",
			slug, squadSlug)
	}
	ts := nowRFC3339()
	update := `UPDATE canvas_agents SET archived_at = ?, updated_at = ? WHERE id = ?`
	if _, err := execWrite(ctx, db, update, ts, ts, id); err != nil {
		return AgentProfile{}, err
	}
	return GetAgent(ctx, id)
}

// RestoreAgent clears the archived flag.
func RestoreAgent(ctx context.Context, id string) (AgentProfile, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return AgentProfile{}, errors.New("fabrik: agent id is required")
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return AgentProfile{}, err
	}
	defer releaseDB(db)
	ts := nowRFC3339()
	res, err := execWrite(ctx, db, `UPDATE canvas_agents SET archived_at = '', updated_at = ? WHERE id = ?`, ts, id)
	if err != nil {
		return AgentProfile{}, err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return AgentProfile{}, err
	}
	if n == 0 {
		return AgentProfile{}, fmt.Errorf("fabrik: agent %s not found", id)
	}
	return GetAgent(ctx, id)
}

type defaultAgentSeed struct {
	Slug            string
	Name            string
	Description     string
	Role            string
	BuiltinTemplate string
	Provider        string
}

// EnsureDefaultAgentsAndSquads idempotently seeds built-in agent profiles and one
// default delivery squad without overwriting user edits.
func EnsureDefaultAgentsAndSquads(ctx context.Context) error {
	if err := seedDefaultAgents(ctx); err != nil {
		return err
	}
	return seedDefaultSquad(ctx)
}

// seedDefaultAgents inserts the built-in profiles whose slug is not stored yet.
func seedDefaultAgents(ctx context.Context) error {
	db, err := ensureDB(ctx)
	if err != nil {
		return err
	}
	defer releaseDB(db)
	tx, cleanup, err := beginWriteTx(ctx, db)
	if err != nil {
		return err
	}
	defer cleanup()
	seeds := []defaultAgentSeed{
		{
			Slug: "lead", Name: "Lead", Description: "Delivery squad lead orchestrator",
			Role: AgentRoleLead, BuiltinTemplate: "orchestrator", Provider: "opencode",
		},
		{
			Slug: "orchestrator", Name: "Orchestrator", Description: "Build orchestrator",
			Role: AgentRoleSystem, BuiltinTemplate: "orchestrator", Provider: "opencode",
		},
		{
			Slug: "plan", Name: "Plan", Description: "Planning specialist",
			Role: AgentRoleTeammate, BuiltinTemplate: "plan", Provider: "opencode",
		},
		{
			Slug: "explore", Name: "Explore", Description: "Codebase explorer",
			Role: AgentRoleTeammate, BuiltinTemplate: "explore", Provider: "opencode",
		},
		{
			Slug: "builder", Name: "Builder", Description: "Implementation specialist",
			Role: AgentRoleTeammate, BuiltinTemplate: "builder", Provider: "opencode",
		},
		{
			Slug: "tester", Name: "Tester", Description: "Test specialist",
			Role: AgentRoleTeammate, BuiltinTemplate: "tester", Provider: "opencode",
		},
		{
			Slug: "reviewer", Name: "Reviewer", Description: "Code reviewer",
			Role: AgentRoleTeammate, BuiltinTemplate: "reviewer", Provider: "opencode",
		},
		{
			Slug: "security", Name: "Security", Description: "Security reviewer",
			Role: AgentRoleTeammate, BuiltinTemplate: "security", Provider: "opencode",
		},
		{
			Slug: "researcher", Name: "Researcher", Description: "Research specialist",
			Role: AgentRoleTeammate, BuiltinTemplate: "researcher", Provider: "opencode",
		},
	}
	for _, s := range seeds {
		instructions := ""
		if d, lerr := agentdef.Load(s.BuiltinTemplate); lerr == nil {
			instructions = d.Prompt()
		}
		ts := nowRFC3339()
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO canvas_agents (id, slug, name, description, instructions,
			  conversation_starters_json, role, builtin_template, provider, model,
			  thinking_level, access_mode, max_concurrent_runs, custom_env_json,
			  extra_args_json, mcp_overrides_json, disabled_local_skills_json,
			  archived_at, created_at, updated_at)
			SELECT ?, ?, ?, ?, ?, '[]', ?, ?, ?, '', 'auto', 'full', 1, '{}', '[]', '{}', '[]', '', ?, ?
			WHERE NOT EXISTS (SELECT 1 FROM canvas_agents WHERE slug = ?)`,
			"seed-"+s.Slug, s.Slug, s.Name, s.Description, instructions,
			s.Role, s.BuiltinTemplate, s.Provider, ts, ts, s.Slug); err != nil {
			return err
		}
	}
	return commitWriteTx(tx, cleanup)
}

// seedDefaultSquad creates the delivery squad and its default members when missing.
func seedDefaultSquad(ctx context.Context) error {
	lead, err := GetAgentBySlug(ctx, "lead")
	if err != nil {
		return err
	}
	db, err := ensureDB(ctx)
	if err != nil {
		return err
	}
	defer releaseDB(db)
	tx, cleanup, err := beginWriteTx(ctx, db)
	if err != nil {
		return err
	}
	defer cleanup()
	ts := nowRFC3339()
	var squadID string
	err = tx.QueryRowContext(ctx, `SELECT id FROM canvas_squads WHERE slug = 'delivery-squad'`).Scan(&squadID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if errors.Is(err, sql.ErrNoRows) {
		if squadID, err = store.NewHashID("csq-"); err != nil {
			return err
		}
		if _, xerr := tx.ExecContext(ctx, `
			INSERT INTO canvas_squads (id, slug, name, description, leader_id, instructions,
			  handoff_mode, archived_at, created_at, updated_at)
			VALUES (?, 'delivery-squad', 'Delivery Squad', 'Default delivery squad', ?,
			  '', 'leader', '', ?, ?)`,
			squadID, lead.ID, ts, ts); xerr != nil {
			return xerr
		}
	}
	for _, memberSlug := range []string{"lead", "explore", "builder", "tester", "reviewer"} {
		var memberID string
		lookup := tx.QueryRowContext(ctx, `SELECT id FROM canvas_agents WHERE slug = ?`, memberSlug)
		if merr := lookup.Scan(&memberID); merr != nil {
			continue
		}
		mid, merr := store.NewHashID("csm-")
		if merr != nil {
			return merr
		}
		if _, xerr := tx.ExecContext(ctx, `
			INSERT INTO canvas_squad_members (id, squad_id, member_type, member_id, role)
			SELECT ?, ?, 'agent', ?, '' WHERE NOT EXISTS (
			  SELECT 1 FROM canvas_squad_members WHERE squad_id = ? AND member_type = 'agent' AND member_id = ?)`,
			mid, squadID, memberID, squadID, memberID); xerr != nil {
			return xerr
		}
	}
	return commitWriteTx(tx, cleanup)
}
