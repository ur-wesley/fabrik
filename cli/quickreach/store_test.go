package quickreach

import (
	"context"
	"path/filepath"
	"testing"
)

func openTestStore(t *testing.T) *Store {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "quick-reach.db")
	st, err := OpenAt(context.Background(), dbPath)
	if err != nil {
		t.Fatalf("OpenAt failed: %v", err)
	}
	t.Cleanup(func() { closeQuiet(st) })
	return st
}

func TestStoreItemsGroupsAndPrefs(t *testing.T) {
	ctx := context.Background()
	st := openTestStore(t)

	// Default prefs & seeded tools exist immediately.
	state, err := st.GetState(ctx)
	if err != nil {
		t.Fatalf("GetState failed: %v", err)
	}
	if len(state.Tools) < 2 {
		t.Fatalf("expected seeded default tools, got %d", len(state.Tools))
	}
	if state.Prefs.SortMode != "manual" || len(state.Prefs.SidebarSplitRatio) != 2 {
		t.Fatalf("unexpected default prefs: %+v", state.Prefs)
	}

	// Update prefs.
	prefs := state.Prefs
	prefs.SortMode = "frequent"
	prefs.SidebarSplitRatio = []int{40, 60}
	prefs.ExtraPathDirs = []string{`C:\Tools`}
	if _, err = st.SetPrefs(ctx, prefs); err != nil {
		t.Fatalf("SetPrefs failed: %v", err)
	}

	// Create group + items.
	grp, err := st.UpsertGroup(ctx, Group{Name: "Dev Tools", Color: "accent"})
	if err != nil {
		t.Fatalf("UpsertGroup failed: %v", err)
	}
	it1, err := st.UpsertItem(ctx, Item{
		Label:        "Eclipse",
		Kind:         "binary",
		Target:       `C:\eclipse\eclipse.exe`,
		GroupID:      grp.ID,
		PinnedToRail: true,
		SortOrder:    0,
	})
	if err != nil {
		t.Fatalf("UpsertItem 1 failed: %v", err)
	}
	it2, err := st.UpsertItem(ctx, Item{
		Label:     "Notes",
		Kind:      "file",
		Target:    `C:\notes\todo.md`,
		GroupID:   grp.ID,
		SortOrder: 1,
	})
	if err != nil {
		t.Fatalf("UpsertItem 2 failed: %v", err)
	}

	if err = st.RecordItemUsed(ctx, it1.ID); err != nil {
		t.Fatalf("RecordItemUsed failed: %v", err)
	}
	if err = st.ReorderItems(ctx, []ReorderItemMove{
		{ID: it2.ID, GroupID: grp.ID, SortOrder: 0},
		{ID: it1.ID, GroupID: "", SortOrder: 1},
	}); err != nil {
		t.Fatalf("ReorderItems failed: %v", err)
	}

	loaded, err := st.GetState(ctx)
	if err != nil {
		t.Fatalf("GetState after mutations failed: %v", err)
	}
	if loaded.Prefs.SortMode != "frequent" || loaded.Prefs.SidebarSplitRatio[0] != 40 {
		t.Fatalf("prefs not persisted: %+v", loaded.Prefs)
	}
	if len(loaded.Items) != 2 || loaded.Items[0].ID != it2.ID {
		t.Fatalf("unexpected item order: %+v", loaded.Items)
	}
	if loaded.Items[1].UseCount != 1 || loaded.Items[1].GroupID != "" {
		t.Fatalf("expected use_count=1 and ungrouped after move, got %+v", loaded.Items[1])
	}

	// Deleting group moves remaining items to ungrouped rather than deleting them.
	if err = st.DeleteGroup(ctx, grp.ID); err != nil {
		t.Fatalf("DeleteGroup failed: %v", err)
	}
	itemsAfterDel, err := st.ListItems(ctx)
	if err != nil || len(itemsAfterDel) != 2 || itemsAfterDel[0].GroupID != "" {
		t.Fatalf("expected items ungrouped after DeleteGroup, got %+v err=%v", itemsAfterDel, err)
	}
}

func TestStoreStacksActionsVariablesRunsAndBundle(t *testing.T) {
	ctx := context.Background()
	st := openTestStore(t)

	stk, err := st.UpsertStack(ctx, Stack{
		Name:        "Kyocera Env",
		Description: "Launch IDE + API",
		ProjectKey:  `c:\arbeit\fabrik`,
	})
	if err != nil {
		t.Fatalf("UpsertStack failed: %v", err)
	}
	_, err = st.UpsertStackAction(ctx, StackAction{
		StackID:    stk.ID,
		Name:       "Open VS Code",
		ActionType: "cli",
		ConfigJSON: `{"target":"code","args":["${PRINT_HERE_PATH}"]}`,
		Detached:   true,
		AutoLaunch: true,
		SortOrder:  0,
	})
	if err != nil {
		t.Fatalf("UpsertStackAction failed: %v", err)
	}
	_, err = st.UpsertVariable(ctx, Variable{
		StackID:  stk.ID,
		Key:      "PRINT_HERE_PATH",
		Value:    `C:\eclipse-ws\PrintHere`,
		Enabled:  true,
		IsSecret: false,
	})
	if err != nil {
		t.Fatalf("UpsertVariable failed: %v", err)
	}

	// Duplicate stack clones actions and scoped vars.
	dup, err := st.DuplicateStack(ctx, stk.ID)
	if err != nil {
		t.Fatalf("DuplicateStack failed: %v", err)
	}
	dupActions, err := st.ListStackActions(ctx, dup.ID)
	if err != nil || len(dupActions) != 1 {
		t.Fatalf("expected cloned action, got %+v err=%v", dupActions, err)
	}

	// Run & Logs persistence.
	run, err := st.CreateRun(ctx, RunRecord{StackID: stk.ID, ActionID: "act-1", Status: "running", PID: 1234})
	if err != nil {
		t.Fatalf("CreateRun failed: %v", err)
	}
	if err = st.AppendLog(ctx, LogRecord{
		RunID: run.ID, StackID: stk.ID, ActionID: "act-1", Level: "info", Message: "Started",
	}); err != nil {
		t.Fatalf("AppendLog failed: %v", err)
	}
	code := 0
	if err = st.CompleteRun(ctx, run.ID, "act-1", "completed", &code, ""); err != nil {
		t.Fatalf("CompleteRun failed: %v", err)
	}
	logs, err := st.ListLogs(ctx, run.ID, stk.ID, 50)
	if err != nil || len(logs) != 1 || logs[0].Message != "Started" {
		t.Fatalf("unexpected logs: %+v err=%v", logs, err)
	}

	// Export and import into fresh store.
	bundle, err := st.ExportBundle(ctx, "")
	if err != nil {
		t.Fatalf("ExportBundle failed: %v", err)
	}
	if len(bundle.Stacks) != 2 || len(bundle.Actions) != 2 {
		t.Fatalf("unexpected bundle counts: stacks=%d actions=%d", len(bundle.Stacks), len(bundle.Actions))
	}

	// Icon cache round-trip and mod_key invalidation.
	if err := st.PutCachedIcons(ctx, []IconCacheEntry{
		{CacheKey: `C:\Apps\Code.exe`, ModKey: "100:200", DataURL: "data:image/png;base64,AAA"},
	}); err != nil {
		t.Fatalf("PutCachedIcons failed: %v", err)
	}
	if url, ok := st.GetCachedIcon(ctx, `c:\apps\code.exe`, "100:200"); !ok || url != "data:image/png;base64,AAA" {
		t.Fatalf("expected cache hit with case-insensitive key, got ok=%v url=%q", ok, url)
	}
	if _, ok := st.GetCachedIcon(ctx, `c:\apps\code.exe`, "100:999"); ok {
		t.Fatalf("expected cache miss on changed mod_key")
	}
}
