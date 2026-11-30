package quickreach

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

// ListStacks returns all WorkspaceLauncher stacks ordered by sort_order.
func (s *Store) ListStacks(ctx context.Context) ([]Stack, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, name, description, icon, color, project_key, sort_order, created_at, updated_at
		FROM launcher_stacks ORDER BY sort_order ASC, created_at ASC`)
	if err != nil {
		return nil, err
	}
	defer closeQuiet(rows)
	out := make([]Stack, 0)
	for rows.Next() {
		var st Stack
		if err := rows.Scan(
			&st.ID, &st.Name, &st.Description, &st.Icon, &st.Color, &st.ProjectKey, &st.SortOrder, &st.CreatedAt,
			&st.UpdatedAt,
		); err != nil {
			return nil, err
		}
		out = append(out, st)
	}
	return out, rows.Err()
}

// GetStack returns one stack by ID.
func (s *Store) GetStack(ctx context.Context, stackID string) (*Stack, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var st Stack
	err := s.db.QueryRowContext(ctx, `
		SELECT id, name, description, icon, color, project_key, sort_order, created_at, updated_at
		FROM launcher_stacks WHERE id = ?`, stackID).Scan(
		&st.ID, &st.Name, &st.Description, &st.Icon, &st.Color, &st.ProjectKey, &st.SortOrder, &st.CreatedAt, &st.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &st, nil
}

// UpsertStack inserts or updates a WorkspaceLauncher stack.
func (s *Store) UpsertStack(ctx context.Context, st Stack) (Stack, error) {
	if strings.TrimSpace(st.Name) == "" {
		return st, errors.New("stack name is required")
	}
	now := nowISO()
	if strings.TrimSpace(st.ID) == "" {
		st.ID = newID("stk")
	}
	if st.Icon == "" {
		st.Icon = "i-mdi-layers-outline"
	}
	if st.Color == "" {
		st.Color = "accent"
	}
	if st.CreatedAt == "" {
		st.CreatedAt = now
	}
	st.UpdatedAt = now

	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO launcher_stacks(id, name, description, icon, color, project_key, sort_order, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			name = excluded.name,
			description = excluded.description,
			icon = excluded.icon,
			color = excluded.color,
			project_key = excluded.project_key,
			sort_order = excluded.sort_order,
			updated_at = excluded.updated_at`,
		st.ID, strings.TrimSpace(st.Name), st.Description, st.Icon, st.Color, st.ProjectKey,
		st.SortOrder, st.CreatedAt, st.UpdatedAt,
	)
	return st, err
}

// DuplicateStack clones a stack, its actions, and its scoped variables.
func (s *Store) DuplicateStack(ctx context.Context, stackID string) (Stack, error) {
	src, err := s.GetStack(ctx, stackID)
	if err != nil {
		return Stack{}, err
	}
	clone := *src
	clone.ID = newID("stk")
	clone.Name = src.Name + " (Copy)"
	clone.CreatedAt = ""
	clone.UpdatedAt = ""
	created, err := s.UpsertStack(ctx, clone)
	if err != nil {
		return Stack{}, err
	}
	actions, err := s.ListStackActions(ctx, stackID)
	if err != nil {
		return created, err
	}
	for _, ac := range actions {
		ac.ID = newID("act")
		ac.StackID = created.ID
		ac.CreatedAt = ""
		ac.UpdatedAt = ""
		if _, err = s.UpsertStackAction(ctx, ac); err != nil {
			return created, err
		}
	}
	vars, err := s.ListVariables(ctx)
	if err != nil {
		return created, err
	}
	for _, v := range vars {
		if v.StackID != stackID {
			continue
		}
		v.ID = newID("var")
		v.StackID = created.ID
		v.CreatedAt = ""
		v.UpdatedAt = ""
		if _, err = s.UpsertVariable(ctx, v); err != nil {
			return created, err
		}
	}
	return created, nil
}

// DeleteStack removes a stack (actions cascade) and clears stack items referencing it.
func (s *Store) DeleteStack(ctx context.Context, stackID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer rollbackQuiet(tx)
	if _, err := tx.ExecContext(ctx, `DELETE FROM launcher_variables WHERE stack_id = ?`, stackID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM quick_reach_items WHERE stack_id = ?`, stackID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM launcher_stacks WHERE id = ?`, stackID); err != nil {
		return err
	}
	return tx.Commit()
}

// ListAllActions returns all actions across stacks ordered by sort_order.
func (s *Store) ListAllActions(ctx context.Context) ([]StackAction, error) {
	return s.queryActions(ctx, "")
}

// ListStackActions returns actions for stackID ordered by sort_order.
func (s *Store) ListStackActions(ctx context.Context, stackID string) ([]StackAction, error) {
	return s.queryActions(ctx, stackID)
}

func (s *Store) queryActions(ctx context.Context, stackID string) ([]StackAction, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	q := `SELECT id, stack_id, name, action_type, config_json, dependencies_json, timeout_seconds, detached, ` +
		`track_process, auto_launch, os_overrides_json, sort_order, created_at, updated_at FROM launcher_actions`
	var rows *sql.Rows
	var err error
	if stackID != "" {
		rows, err = s.db.QueryContext(ctx, q+` WHERE stack_id = ? ORDER BY sort_order ASC, created_at ASC`, stackID)
	} else {
		rows, err = s.db.QueryContext(ctx, q+` ORDER BY stack_id ASC, sort_order ASC, created_at ASC`)
	}
	if err != nil {
		return nil, err
	}
	defer closeQuiet(rows)
	out := make([]StackAction, 0)
	for rows.Next() {
		var ac StackAction
		var detached, track, auto int
		if err := rows.Scan(
			&ac.ID, &ac.StackID, &ac.Name, &ac.ActionType, &ac.ConfigJSON, &ac.DependenciesJSON,
			&ac.TimeoutSeconds, &detached, &track, &auto, &ac.OSOverridesJSON, &ac.SortOrder, &ac.CreatedAt, &ac.UpdatedAt,
		); err != nil {
			return nil, err
		}
		ac.Detached = detached != 0
		ac.TrackProcess = track != 0
		ac.AutoLaunch = auto != 0
		out = append(out, ac)
	}
	return out, rows.Err()
}

// UpsertStackAction inserts or updates a stack action.
func (s *Store) UpsertStackAction(ctx context.Context, ac StackAction) (StackAction, error) {
	if strings.TrimSpace(ac.StackID) == "" {
		return ac, errors.New("stack_id is required")
	}
	if strings.TrimSpace(ac.Name) == "" {
		return ac, errors.New("action name is required")
	}
	now := nowISO()
	if strings.TrimSpace(ac.ID) == "" {
		ac.ID = newID("act")
	}
	if ac.ActionType == "" {
		ac.ActionType = "command"
	}
	if ac.ConfigJSON == "" {
		ac.ConfigJSON = "{}"
	}
	if ac.DependenciesJSON == "" {
		ac.DependenciesJSON = "[]"
	}
	if ac.OSOverridesJSON == "" {
		ac.OSOverridesJSON = "{}"
	}
	if ac.CreatedAt == "" {
		ac.CreatedAt = now
	}
	ac.UpdatedAt = now

	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO launcher_actions(id, stack_id, name, action_type, config_json, dependencies_json,
			timeout_seconds, detached, track_process, auto_launch, os_overrides_json, sort_order,
			created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			stack_id = excluded.stack_id,
			name = excluded.name,
			action_type = excluded.action_type,
			config_json = excluded.config_json,
			dependencies_json = excluded.dependencies_json,
			timeout_seconds = excluded.timeout_seconds,
			detached = excluded.detached,
			track_process = excluded.track_process,
			auto_launch = excluded.auto_launch,
			os_overrides_json = excluded.os_overrides_json,
			sort_order = excluded.sort_order,
			updated_at = excluded.updated_at`,
		ac.ID, ac.StackID, strings.TrimSpace(ac.Name), ac.ActionType, ac.ConfigJSON, ac.DependenciesJSON,
		ac.TimeoutSeconds, boolToInt(ac.Detached), boolToInt(ac.TrackProcess), boolToInt(ac.AutoLaunch),
		ac.OSOverridesJSON, ac.SortOrder, ac.CreatedAt, ac.UpdatedAt,
	)
	return ac, err
}

// DeleteStackAction removes an action by ID.
func (s *Store) DeleteStackAction(ctx context.Context, actionID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.ExecContext(ctx, `DELETE FROM launcher_actions WHERE id = ?`, actionID)
	return err
}

// ReorderStackActions persists ordered action sort_order values within stackID.
func (s *Store) ReorderStackActions(ctx context.Context, stackID string, orderedIDs []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer rollbackQuiet(tx)
	now := nowISO()
	for i, id := range orderedIDs {
		if _, err := tx.ExecContext(ctx,
			`UPDATE launcher_actions SET sort_order = ?, updated_at = ? WHERE id = ? AND stack_id = ?`,
			i, now, id, stackID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ListVariables returns all global and stack-scoped variables.
func (s *Store) ListVariables(ctx context.Context) ([]Variable, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, stack_id, var_key, var_value, is_secret, enabled, created_at, updated_at
		FROM launcher_variables ORDER BY stack_id ASC, var_key ASC`)
	if err != nil {
		return nil, err
	}
	defer closeQuiet(rows)
	out := make([]Variable, 0)
	for rows.Next() {
		var v Variable
		var secret, enabled int
		if err := rows.Scan(&v.ID, &v.StackID, &v.Key, &v.Value, &secret, &enabled, &v.CreatedAt, &v.UpdatedAt); err != nil {
			return nil, err
		}
		v.IsSecret = secret != 0
		v.Enabled = enabled != 0
		out = append(out, v)
	}
	return out, rows.Err()
}

// UpsertVariable inserts or updates a global (stack_id == "") or stack-scoped variable.
func (s *Store) UpsertVariable(ctx context.Context, v Variable) (Variable, error) {
	v.Key = strings.TrimSpace(v.Key)
	if v.Key == "" {
		return v, errors.New("variable key is required")
	}
	now := nowISO()
	if strings.TrimSpace(v.ID) == "" {
		v.ID = newID("var")
	}
	if v.CreatedAt == "" {
		v.CreatedAt = now
	}
	v.UpdatedAt = now

	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO launcher_variables(id, stack_id, var_key, var_value, is_secret, enabled, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(stack_id, var_key) DO UPDATE SET
			var_value = excluded.var_value,
			is_secret = excluded.is_secret,
			enabled = excluded.enabled,
			updated_at = excluded.updated_at`,
		v.ID, v.StackID, v.Key, v.Value, boolToInt(v.IsSecret), boolToInt(v.Enabled), v.CreatedAt, v.UpdatedAt,
	)
	if err != nil {
		return v, err
	}
	if err := s.db.QueryRowContext(ctx,
		`SELECT id FROM launcher_variables WHERE stack_id = ? AND var_key = ?`,
		v.StackID, v.Key).Scan(&v.ID); err != nil {
		return v, err
	}
	return v, nil
}

// DeleteVariable deletes a variable by ID.
func (s *Store) DeleteVariable(ctx context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.ExecContext(ctx, `DELETE FROM launcher_variables WHERE id = ?`, id)
	return err
}

// ListTools returns all reusable launcher tools.
func (s *Store) ListTools(ctx context.Context) ([]Tool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, name, description, icon, enabled, tool_type, template, placeholders_json, category,
			created_at, updated_at
		FROM launcher_tools ORDER BY category ASC, name ASC`)
	if err != nil {
		return nil, err
	}
	defer closeQuiet(rows)
	out := make([]Tool, 0)
	for rows.Next() {
		var t Tool
		var enabled int
		if err := rows.Scan(
			&t.ID, &t.Name, &t.Description, &t.Icon, &enabled, &t.ToolType, &t.Template,
			&t.PlaceholdersJSON, &t.Category, &t.CreatedAt, &t.UpdatedAt,
		); err != nil {
			return nil, err
		}
		t.Enabled = enabled != 0
		out = append(out, t)
	}
	return out, rows.Err()
}

// UpsertTool inserts or updates a reusable launcher tool.
func (s *Store) UpsertTool(ctx context.Context, t Tool) (Tool, error) {
	if strings.TrimSpace(t.Name) == "" {
		return t, errors.New("tool name is required")
	}
	now := nowISO()
	if strings.TrimSpace(t.ID) == "" {
		t.ID = newID("tool")
	}
	if t.Icon == "" {
		t.Icon = "i-mdi-wrench-outline"
	}
	if t.ToolType == "" {
		t.ToolType = "cli"
	}
	if t.PlaceholdersJSON == "" {
		t.PlaceholdersJSON = "[]"
	}
	if t.Category == "" {
		t.Category = "Custom"
	}
	if t.CreatedAt == "" {
		t.CreatedAt = now
	}
	t.UpdatedAt = now

	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO launcher_tools(id, name, description, icon, enabled, tool_type, template,
			placeholders_json, category, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			name = excluded.name,
			description = excluded.description,
			icon = excluded.icon,
			enabled = excluded.enabled,
			tool_type = excluded.tool_type,
			template = excluded.template,
			placeholders_json = excluded.placeholders_json,
			category = excluded.category,
			updated_at = excluded.updated_at`,
		t.ID, strings.TrimSpace(t.Name), t.Description, t.Icon, boolToInt(t.Enabled), t.ToolType,
		t.Template, t.PlaceholdersJSON, t.Category, t.CreatedAt, t.UpdatedAt,
	)
	return t, err
}

// DeleteTool deletes a reusable tool by ID.
func (s *Store) DeleteTool(ctx context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.ExecContext(ctx, `DELETE FROM launcher_tools WHERE id = ?`, id)
	return err
}

// CreateRun inserts a new launcher run record.
func (s *Store) CreateRun(ctx context.Context, r RunRecord) (RunRecord, error) {
	now := nowISO()
	if r.ID == "" {
		r.ID = newID("run")
	}
	if r.StartedAt == "" {
		r.StartedAt = now
	}
	if r.CreatedAt == "" {
		r.CreatedAt = now
	}
	if r.Status == "" {
		r.Status = "running"
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO launcher_runs(id, stack_id, action_id, status, pid, started_at, completed_at,
			exit_code, error_message, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		r.ID, r.StackID, r.ActionID, r.Status, r.PID, r.StartedAt, r.CompletedAt, r.ExitCode, r.ErrorMessage, r.CreatedAt,
	)
	return r, err
}

// CompleteRun updates a run's final status, exit code, and completion time.
func (s *Store) CompleteRun(ctx context.Context, runID, actionID, status string, exitCode *int, errMsg string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.ExecContext(ctx, `
		UPDATE launcher_runs SET status = ?, completed_at = ?, exit_code = ?, error_message = ?
		WHERE id = ? AND (? = '' OR action_id = ?)`,
		status, nowISO(), exitCode, errMsg, runID, actionID, actionID,
	)
	return err
}

// ListRuns returns recent run records (all or filtered by stackID).
func (s *Store) ListRuns(ctx context.Context, stackID string, limit int) ([]RunRecord, error) {
	if limit <= 0 {
		limit = 50
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var rows *sql.Rows
	var err error
	if stackID != "" {
		rows, err = s.db.QueryContext(ctx, `
			SELECT id, stack_id, action_id, status, pid, started_at, completed_at, exit_code,
				error_message, created_at
			FROM launcher_runs WHERE stack_id = ? ORDER BY created_at DESC LIMIT ?`, stackID, limit)
	} else {
		rows, err = s.db.QueryContext(ctx, `
			SELECT id, stack_id, action_id, status, pid, started_at, completed_at, exit_code,
				error_message, created_at
			FROM launcher_runs ORDER BY created_at DESC LIMIT ?`, limit)
	}
	if err != nil {
		return nil, err
	}
	defer closeQuiet(rows)
	out := make([]RunRecord, 0)
	for rows.Next() {
		var r RunRecord
		var code sql.NullInt64
		if err := rows.Scan(
			&r.ID, &r.StackID, &r.ActionID, &r.Status, &r.PID, &r.StartedAt, &r.CompletedAt,
			&code, &r.ErrorMessage, &r.CreatedAt,
		); err != nil {
			return nil, err
		}
		if code.Valid {
			v := int(code.Int64)
			r.ExitCode = &v
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// AppendLog inserts a log line for a stack run.
func (s *Store) AppendLog(ctx context.Context, entry LogRecord) error {
	if entry.Timestamp == "" {
		entry.Timestamp = nowISO()
	}
	if entry.Level == "" {
		entry.Level = "info"
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO launcher_logs(run_id, stack_id, action_id, level, message, timestamp)
		VALUES (?, ?, ?, ?, ?, ?)`,
		entry.RunID, entry.StackID, entry.ActionID, entry.Level, entry.Message, entry.Timestamp,
	)
	return err
}

// ListLogs returns chronological log records for runID, stackID, or all stacks when both are empty.
func (s *Store) ListLogs(ctx context.Context, runID, stackID string, limit int) ([]LogRecord, error) {
	if limit <= 0 {
		limit = 500
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var rows *sql.Rows
	var err error
	descOrder := false
	switch {
	case runID != "":
		rows, err = s.db.QueryContext(ctx, `
			SELECT id, run_id, stack_id, action_id, level, message, timestamp
			FROM launcher_logs WHERE run_id = ? ORDER BY id ASC LIMIT ?`, runID, limit)
	case stackID != "":
		descOrder = true
		rows, err = s.db.QueryContext(ctx, `
			SELECT id, run_id, stack_id, action_id, level, message, timestamp
			FROM launcher_logs WHERE stack_id = ? ORDER BY id DESC LIMIT ?`, stackID, limit)
	default:
		descOrder = true
		rows, err = s.db.QueryContext(ctx, `
			SELECT id, run_id, stack_id, action_id, level, message, timestamp
			FROM launcher_logs ORDER BY id DESC LIMIT ?`, limit)
	}
	if err != nil {
		return nil, err
	}
	defer closeQuiet(rows)
	out := make([]LogRecord, 0)
	for rows.Next() {
		var l LogRecord
		if err := rows.Scan(&l.ID, &l.RunID, &l.StackID, &l.ActionID, &l.Level, &l.Message, &l.Timestamp); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if descOrder {
		for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
			out[i], out[j] = out[j], out[i]
		}
	}
	return out, nil
}

// ClearRunHistory removes run records and logs for stackID (or all when stackID == "") and prunes old records.
func (s *Store) ClearRunHistory(ctx context.Context, stackID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer rollbackQuiet(tx)
	if stackID != "" {
		if err := clearStackRunHistory(ctx, tx, stackID); err != nil {
			return err
		}
	} else if err := clearAllRunHistory(ctx, tx); err != nil {
		return err
	}
	return tx.Commit()
}

// clearStackRunHistory deletes logs and runs for one stack inside tx.
func clearStackRunHistory(ctx context.Context, tx *sql.Tx, stackID string) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM launcher_logs WHERE stack_id = ?`, stackID); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `DELETE FROM launcher_runs WHERE stack_id = ?`, stackID)
	return err
}

// clearAllRunHistory deletes every log and run record inside tx.
func clearAllRunHistory(ctx context.Context, tx *sql.Tx) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM launcher_logs`); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `DELETE FROM launcher_runs`)
	return err
}

// PruneOldRuns deletes run and log records older than retentionDays.
func (s *Store) PruneOldRuns(ctx context.Context, retentionDays int) error {
	if retentionDays <= 0 {
		return nil
	}
	cutoff := time.Now().UTC().AddDate(0, 0, -retentionDays).Format(time.RFC3339Nano)
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer rollbackQuiet(tx)
	if _, err := tx.ExecContext(ctx, `DELETE FROM launcher_logs WHERE timestamp < ?`, cutoff); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM launcher_runs WHERE created_at < ?`, cutoff); err != nil {
		return err
	}
	return tx.Commit()
}
