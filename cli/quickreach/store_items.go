package quickreach

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
)

// GetState loads the complete Quick Reach and WorkspaceLauncher state from SQLite.
func (s *Store) GetState(ctx context.Context) (*State, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	groups, err := s.ListGroups(ctx)
	if err != nil {
		return nil, err
	}
	items, err := s.ListItems(ctx)
	if err != nil {
		return nil, err
	}
	stacks, err := s.ListStacks(ctx)
	if err != nil {
		return nil, err
	}
	actions, err := s.ListAllActions(ctx)
	if err != nil {
		return nil, err
	}
	variables, err := s.ListVariables(ctx)
	if err != nil {
		return nil, err
	}
	tools, err := s.ListTools(ctx)
	if err != nil {
		return nil, err
	}
	prefs, err := s.GetPrefs(ctx)
	if err != nil {
		return nil, err
	}
	runs, err := s.ListRuns(ctx, "", 50)
	if err != nil {
		return nil, err
	}
	return &State{
		Groups:    groups,
		Items:     items,
		Stacks:    stacks,
		Actions:   actions,
		Variables: variables,
		Tools:     tools,
		Prefs:     prefs,
		Runs:      runs,
	}, nil
}

// GetPrefs loads persisted UI/runtime preferences from SQLite.
func (s *Store) GetPrefs(ctx context.Context) (Prefs, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var raw string
	err := s.db.QueryRowContext(ctx, `SELECT value_json FROM quick_reach_prefs WHERE key = 'ui'`).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return defaultPrefs(), nil
	}
	if err != nil {
		return defaultPrefs(), err
	}
	p := defaultPrefs()
	if uerr := json.Unmarshal([]byte(raw), &p); uerr != nil {
		return defaultPrefs(), nil
	}
	if len(p.SidebarSplitRatio) != 2 {
		p.SidebarSplitRatio = []int{50, 50}
	}
	if p.ExtraPathDirs == nil {
		p.ExtraPathDirs = []string{}
	}
	if p.LogRetentionDays <= 0 {
		p.LogRetentionDays = 14
	}
	return p, nil
}

// SetPrefs saves UI/runtime preferences to SQLite.
func (s *Store) SetPrefs(ctx context.Context, p Prefs) (Prefs, error) {
	if p.SortMode == "" {
		p.SortMode = "manual"
	}
	if p.GroupMode == "" {
		p.GroupMode = "custom"
	}
	if p.ScopeFilter == "" {
		p.ScopeFilter = "all"
	}
	if p.PanelTab == "" {
		p.PanelTab = "shortcuts"
	}
	if len(p.SidebarSplitRatio) != 2 {
		p.SidebarSplitRatio = []int{50, 50}
	}
	if p.ExtraPathDirs == nil {
		p.ExtraPathDirs = []string{}
	}
	if p.LogRetentionDays <= 0 {
		p.LogRetentionDays = 14
	}
	raw, err := json.Marshal(p)
	if err != nil {
		return p, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err = s.db.ExecContext(
		ctx,
		`INSERT INTO quick_reach_prefs(key, value_json, updated_at) VALUES ('ui', ?, ?)
		 ON CONFLICT(key) DO UPDATE SET value_json = excluded.value_json, updated_at = excluded.updated_at`,
		string(raw),
		nowISO(),
	)
	return p, err
}

// ListGroups returns all Quick Reach groups ordered by sort_order.
func (s *Store) ListGroups(ctx context.Context) ([]Group, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, name, icon, color, collapsed, sort_order, project_key, created_at, updated_at
		FROM quick_reach_groups ORDER BY sort_order ASC, created_at ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Group, 0)
	for rows.Next() {
		var g Group
		var collapsed int
		if err := rows.Scan(&g.ID, &g.Name, &g.Icon, &g.Color, &collapsed, &g.SortOrder, &g.ProjectKey, &g.CreatedAt, &g.UpdatedAt); err != nil {
			return nil, err
		}
		g.Collapsed = collapsed != 0
		out = append(out, g)
	}
	return out, rows.Err()
}

// UpsertGroup inserts or updates a Quick Reach group.
func (s *Store) UpsertGroup(ctx context.Context, g Group) (Group, error) {
	if strings.TrimSpace(g.Name) == "" {
		return g, errors.New("group name is required")
	}
	now := nowISO()
	if strings.TrimSpace(g.ID) == "" {
		g.ID = newID("qrg")
	}
	if g.Icon == "" {
		g.Icon = "i-mdi-folder-outline"
	}
	if g.Color == "" {
		g.Color = "default"
	}
	if g.CreatedAt == "" {
		g.CreatedAt = now
	}
	g.UpdatedAt = now

	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO quick_reach_groups(id, name, icon, color, collapsed, sort_order, project_key, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			name = excluded.name,
			icon = excluded.icon,
			color = excluded.color,
			collapsed = excluded.collapsed,
			sort_order = excluded.sort_order,
			project_key = excluded.project_key,
			updated_at = excluded.updated_at`,
		g.ID, strings.TrimSpace(g.Name), g.Icon, g.Color, boolToInt(g.Collapsed), g.SortOrder, g.ProjectKey, g.CreatedAt, g.UpdatedAt,
	)
	return g, err
}

// DeleteGroup removes a group and moves its items to ungrouped (empty group_id).
func (s *Store) DeleteGroup(ctx context.Context, groupID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `UPDATE quick_reach_items SET group_id = '' WHERE group_id = ?`, groupID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM quick_reach_groups WHERE id = ?`, groupID); err != nil {
		return err
	}
	return tx.Commit()
}

// ReorderGroups updates sort_order for all provided group IDs.
func (s *Store) ReorderGroups(ctx context.Context, orderedIDs []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	now := nowISO()
	for i, id := range orderedIDs {
		if _, err := tx.ExecContext(ctx, `UPDATE quick_reach_groups SET sort_order = ?, updated_at = ? WHERE id = ?`, i, now, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ListItems returns all Quick Reach items ordered by sort_order.
func (s *Store) ListItems(ctx context.Context) ([]Item, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, label, kind, target, args, working_dir, open_with, group_id, stack_id, project_key, icon, color, pinned_to_rail, sort_order, use_count, last_used_at, created_at, updated_at
		FROM quick_reach_items ORDER BY sort_order ASC, created_at ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Item, 0)
	for rows.Next() {
		var it Item
		var pinned int
		if err := rows.Scan(
			&it.ID, &it.Label, &it.Kind, &it.Target, &it.Args, &it.WorkingDir, &it.OpenWith,
			&it.GroupID, &it.StackID, &it.ProjectKey, &it.Icon, &it.Color, &pinned,
			&it.SortOrder, &it.UseCount, &it.LastUsedAt, &it.CreatedAt, &it.UpdatedAt,
		); err != nil {
			return nil, err
		}
		it.PinnedToRail = pinned != 0
		out = append(out, it)
	}
	return out, rows.Err()
}

// GetItem fetches a single Quick Reach item by ID.
func (s *Store) GetItem(ctx context.Context, id string) (*Item, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var it Item
	var pinned int
	err := s.db.QueryRowContext(ctx, `
		SELECT id, label, kind, target, args, working_dir, open_with, group_id, stack_id, project_key, icon, color, pinned_to_rail, sort_order, use_count, last_used_at, created_at, updated_at
		FROM quick_reach_items WHERE id = ?`, id).Scan(
		&it.ID, &it.Label, &it.Kind, &it.Target, &it.Args, &it.WorkingDir, &it.OpenWith,
		&it.GroupID, &it.StackID, &it.ProjectKey, &it.Icon, &it.Color, &pinned,
		&it.SortOrder, &it.UseCount, &it.LastUsedAt, &it.CreatedAt, &it.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	it.PinnedToRail = pinned != 0
	return &it, nil
}

// UpsertItem inserts or updates a Quick Reach item.
func (s *Store) UpsertItem(ctx context.Context, it Item) (Item, error) {
	if strings.TrimSpace(it.Label) == "" {
		return it, errors.New("item label is required")
	}
	if strings.TrimSpace(it.Target) == "" && strings.TrimSpace(it.StackID) == "" {
		return it, errors.New("item target or stack_id is required")
	}
	now := nowISO()
	if strings.TrimSpace(it.ID) == "" {
		it.ID = newID("qri")
	}
	if it.Kind == "" {
		it.Kind = "file"
	}
	if it.OpenWith == "" {
		it.OpenWith = "default"
	}
	if it.Color == "" {
		it.Color = "default"
	}
	if it.CreatedAt == "" {
		it.CreatedAt = now
	}
	it.UpdatedAt = now

	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO quick_reach_items(id, label, kind, target, args, working_dir, open_with, group_id, stack_id, project_key, icon, color, pinned_to_rail, sort_order, use_count, last_used_at, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			label = excluded.label,
			kind = excluded.kind,
			target = excluded.target,
			args = excluded.args,
			working_dir = excluded.working_dir,
			open_with = excluded.open_with,
			group_id = excluded.group_id,
			stack_id = excluded.stack_id,
			project_key = excluded.project_key,
			icon = excluded.icon,
			color = excluded.color,
			pinned_to_rail = excluded.pinned_to_rail,
			sort_order = excluded.sort_order,
			use_count = excluded.use_count,
			last_used_at = excluded.last_used_at,
			updated_at = excluded.updated_at`,
		it.ID, strings.TrimSpace(it.Label), it.Kind, it.Target, it.Args, it.WorkingDir, it.OpenWith,
		it.GroupID, it.StackID, it.ProjectKey, it.Icon, it.Color, boolToInt(it.PinnedToRail),
		it.SortOrder, it.UseCount, it.LastUsedAt, it.CreatedAt, it.UpdatedAt,
	)
	return it, err
}

// DeleteItem deletes a Quick Reach item by ID.
func (s *Store) DeleteItem(ctx context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.ExecContext(ctx, `DELETE FROM quick_reach_items WHERE id = ?`, id)
	return err
}

// ReorderItemMove specifies an item's new group and sort_order.
type ReorderItemMove struct {
	ID        string `json:"id"`
	GroupID   string `json:"group_id"`
	SortOrder int    `json:"sort_order"`
}

// ReorderItems persists updated group_id and sort_order values transactionally.
func (s *Store) ReorderItems(ctx context.Context, moves []ReorderItemMove) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	now := nowISO()
	for _, mv := range moves {
		if _, err := tx.ExecContext(ctx, `UPDATE quick_reach_items SET group_id = ?, sort_order = ?, updated_at = ? WHERE id = ?`, mv.GroupID, mv.SortOrder, now, mv.ID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// RecordItemUsed increments use_count and updates last_used_at.
func (s *Store) RecordItemUsed(ctx context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := nowISO()
	_, err := s.db.ExecContext(ctx, `UPDATE quick_reach_items SET use_count = use_count + 1, last_used_at = ?, updated_at = ? WHERE id = ?`, now, now, id)
	return err
}

// ExportBundle exports all groups, items, stacks, actions, variables, and tools (or one stack when stackID != "").
func (s *Store) ExportBundle(ctx context.Context, stackID string) (*ExportBundle, error) {
	st, err := s.GetState(ctx)
	if err != nil {
		return nil, err
	}
	bundle := &ExportBundle{
		Version:   1,
		Groups:    st.Groups,
		Items:     st.Items,
		Stacks:    st.Stacks,
		Actions:   st.Actions,
		Variables: st.Variables,
		Tools:     st.Tools,
	}
	if strings.TrimSpace(stackID) == "" {
		return bundle, nil
	}
	var filteredStacks []Stack
	for _, sk := range st.Stacks {
		if sk.ID == stackID {
			filteredStacks = append(filteredStacks, sk)
		}
	}
	var filteredActions []StackAction
	for _, ac := range st.Actions {
		if ac.StackID == stackID {
			filteredActions = append(filteredActions, ac)
		}
	}
	var filteredVars []Variable
	for _, v := range st.Variables {
		if v.StackID == stackID {
			filteredVars = append(filteredVars, v)
		}
	}
	return &ExportBundle{
		Version:   1,
		Groups:    []Group{},
		Items:     []Item{},
		Stacks:    filteredStacks,
		Actions:   filteredActions,
		Variables: filteredVars,
		Tools:     []Tool{},
	}, nil
}

// ImportBundle imports groups, items, stacks, actions, variables, and tools transactionally.
func (s *Store) ImportBundle(ctx context.Context, rawJSON string, targetProjectKey string) error {
	var b ExportBundle
	if err := json.Unmarshal([]byte(rawJSON), &b); err != nil {
		return err
	}
	for _, g := range b.Groups {
		if targetProjectKey != "" && g.ProjectKey != "" {
			g.ProjectKey = targetProjectKey
		}
		if _, err := s.UpsertGroup(ctx, g); err != nil {
			return err
		}
	}
	for _, it := range b.Items {
		if targetProjectKey != "" && it.ProjectKey != "" {
			it.ProjectKey = targetProjectKey
		}
		if _, err := s.UpsertItem(ctx, it); err != nil {
			return err
		}
	}
	for _, sk := range b.Stacks {
		if targetProjectKey != "" && sk.ProjectKey != "" {
			sk.ProjectKey = targetProjectKey
		}
		if _, err := s.UpsertStack(ctx, sk); err != nil {
			return err
		}
	}
	for _, ac := range b.Actions {
		if _, err := s.UpsertStackAction(ctx, ac); err != nil {
			return err
		}
	}
	for _, v := range b.Variables {
		if _, err := s.UpsertVariable(ctx, v); err != nil {
			return err
		}
	}
	for _, t := range b.Tools {
		if _, err := s.UpsertTool(ctx, t); err != nil {
			return err
		}
	}
	return nil
}

// IconCacheEntry stores one extracted PNG data URL keyed by lowercase resolved path and validated by mod_key.
type IconCacheEntry struct {
	CacheKey string
	ModKey   string
	DataURL  string
}

// GetCachedIcon returns the cached PNG data URL when cacheKey exists and modKey matches.
func (s *Store) GetCachedIcon(ctx context.Context, cacheKey, modKey string) (string, bool) {
	if strings.TrimSpace(cacheKey) == "" {
		return "", false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var storedMod, dataURL string
	err := s.db.QueryRowContext(
		ctx,
		`SELECT mod_key, data_url FROM quick_reach_icon_cache WHERE cache_key = ?`,
		strings.ToLower(cacheKey),
	).Scan(&storedMod, &dataURL)
	if err != nil || dataURL == "" {
		return "", false
	}
	if modKey != "" && storedMod != "" && storedMod != modKey {
		return "", false
	}
	return dataURL, true
}

// PutCachedIcons batch-upserts extracted icon data URLs into SQLite.
func (s *Store) PutCachedIcons(ctx context.Context, entries []IconCacheEntry) error {
	if len(entries) == 0 {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	now := nowISO()
	for _, entry := range entries {
		key := strings.ToLower(strings.TrimSpace(entry.CacheKey))
		if key == "" || entry.DataURL == "" {
			continue
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO quick_reach_icon_cache(cache_key, mod_key, data_url, updated_at)
			VALUES (?, ?, ?, ?)
			ON CONFLICT(cache_key) DO UPDATE SET
				mod_key = excluded.mod_key,
				data_url = excluded.data_url,
				updated_at = excluded.updated_at`,
			key, entry.ModKey, entry.DataURL, now,
		); err != nil {
			return err
		}
	}
	return tx.Commit()
}
