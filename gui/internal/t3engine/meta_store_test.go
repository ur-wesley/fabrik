package t3engine

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func mustOpenTestMetaStore(t *testing.T, path string) *MetaStore {
	t.Helper()
	store, err := OpenMetaStore(path)
	if err != nil {
		t.Fatalf("OpenMetaStore(%q): %v", path, err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return store
}

func TestMetaStoreOpenCreatesWALAndOnlyOwnDatabase(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "data", "t3-meta.db")
	store := mustOpenTestMetaStore(t, dbPath)

	if _, err := os.Stat(dbPath); err != nil {
		t.Fatalf("expected meta db at %s: %v", dbPath, err)
	}
	probe, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open probe: %v", err)
	}
	defer probe.Close()
	var mode string
	if err := probe.QueryRow(`PRAGMA journal_mode`).Scan(&mode); err != nil {
		t.Fatalf("query journal_mode: %v", err)
	}
	if mode != "wal" {
		t.Fatalf("journal_mode = %q, want wal", mode)
	}
	// No foreign database names are created: every file in the data dir is a
	// SQLite artifact of t3-meta.db.
	entries, err := os.ReadDir(filepath.Join(dir, "data"))
	if err != nil {
		t.Fatalf("read data dir: %v", err)
	}
	for _, entry := range entries {
		name := entry.Name()
		switch name {
		case "t3-meta.db", "t3-meta.db-wal", "t3-meta.db-shm":
		default:
			t.Fatalf("unexpected file in data dir: %s", name)
		}
	}
	if err := store.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
}

func TestMetaStoreOpenRejectsEmptyPath(t *testing.T) {
	if _, err := OpenMetaStore("  "); err == nil {
		t.Fatal("expected error for empty db path")
	}
	var nilStore *MetaStore
	if err := nilStore.Close(); err != nil {
		t.Fatalf("nil close should be safe: %v", err)
	}
}

func TestMetaStoreUpsertGetDefaultsAndOverwrite(t *testing.T) {
	dir := t.TempDir()
	store := mustOpenTestMetaStore(t, filepath.Join(dir, "t3-meta.db"))

	if err := store.Upsert(ThreadMeta{T3ThreadID: "thread-1"}); err != nil {
		t.Fatalf("upsert: %v", err)
	}
	got, err := store.Get("thread-1")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.Agent != "general" || got.ThinkingLevel != "auto" || got.AccessMode != "full" {
		t.Fatalf("unexpected defaults: %+v", got)
	}
	if got.ScopeJSON != "{}" || got.ToolsConfigJSON != "{}" || got.FlowJSON != "{}" {
		t.Fatalf("unexpected json defaults: %+v", got)
	}
	if got.UpdatedAt == "" {
		t.Fatal("expected updated_at to be stamped")
	}
	if got.T3ProjectID != "" || got.BoardID != "" || got.RepoPath != "" {
		t.Fatalf("unexpected non-empty ids: %+v", got)
	}

	full := ThreadMeta{
		T3ThreadID:      "thread-1",
		T3ProjectID:     "proj-1",
		BoardID:         "board-1",
		RepoPath:        "/repo/a",
		ScopeJSON:       `{"cards":["c1"]}`,
		ToolsConfigJSON: `{"skills":{"s":true}}`,
		FlowJSON:        `{"gate":"build"}`,
		Agent:           "architect",
		ThinkingLevel:   "high",
		AccessMode:      "ask",
	}
	if err := store.Upsert(full); err != nil {
		t.Fatalf("upsert full: %v", err)
	}
	got, err = store.Get("thread-1")
	if err != nil {
		t.Fatalf("get full: %v", err)
	}
	if got.T3ProjectID != "proj-1" || got.BoardID != "board-1" || got.RepoPath != "/repo/a" ||
		got.ScopeJSON != full.ScopeJSON || got.ToolsConfigJSON != full.ToolsConfigJSON ||
		got.FlowJSON != full.FlowJSON || got.Agent != "architect" ||
		got.ThinkingLevel != "high" || got.AccessMode != "ask" {
		t.Fatalf("roundtrip mismatch: got %+v", got)
	}
	if got.UpdatedAt == "" {
		t.Fatal("expected non-empty updated_at after upsert")
	}

	if err := store.Upsert(ThreadMeta{}); err == nil {
		t.Fatal("expected error for empty thread id")
	}
}

func TestMetaStoreGetMissingReturnsErrNoRows(t *testing.T) {
	store := mustOpenTestMetaStore(t, filepath.Join(t.TempDir(), "t3-meta.db"))
	_, err := store.Get("missing")
	if !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("expected sql.ErrNoRows, got %v", err)
	}
	if _, err := store.Get("  "); err == nil {
		t.Fatal("expected error for empty thread id")
	}
}

func TestMetaStoreListByBoardAndRepo(t *testing.T) {
	store := mustOpenTestMetaStore(t, filepath.Join(t.TempDir(), "t3-meta.db"))
	metas := []ThreadMeta{
		{T3ThreadID: "t-b", BoardID: "board-1", RepoPath: "/repo/a"},
		{T3ThreadID: "t-a", BoardID: "board-1", RepoPath: "/repo/new"},
		{T3ThreadID: "t-c", BoardID: "board-2", RepoPath: "/repo/a"},
	}
	for _, m := range metas {
		if err := store.Upsert(m); err != nil {
			t.Fatalf("upsert %s: %v", m.T3ThreadID, err)
		}
	}
	byBoard, err := store.ListByBoard("board-1")
	if err != nil {
		t.Fatalf("ListByBoard: %v", err)
	}
	gotIDs := []string{}
	for _, m := range byBoard {
		gotIDs = append(gotIDs, m.T3ThreadID)
	}
	wantIDs := []string{"t-a", "t-b"}
	if !reflect.DeepEqual(gotIDs, wantIDs) {
		t.Fatalf("board-1 ids = %v, want %v", gotIDs, wantIDs)
	}

	byRepo, err := store.ListByRepo("/repo/a")
	if err != nil {
		t.Fatalf("ListByRepo: %v", err)
	}
	gotRepoIDs := []string{}
	for _, m := range byRepo {
		gotRepoIDs = append(gotRepoIDs, m.T3ThreadID)
	}
	if !reflect.DeepEqual(gotRepoIDs, []string{"t-b", "t-c"}) {
		t.Fatalf("repo ids = %v, want [t-b t-c]", gotRepoIDs)
	}

	empty, err := store.ListByBoard("nope")
	if err != nil {
		t.Fatalf("ListByBoard missing: %v", err)
	}
	if empty == nil || len(empty) != 0 {
		t.Fatalf("expected non-nil empty slice, got %#v", empty)
	}
	if _, err := store.ListByBoard(""); err != nil {
		t.Fatalf("ListByBoard empty: %v", err)
	}
}

func TestMetaStoreDeleteRemovesMetaAndIssueLinks(t *testing.T) {
	store := mustOpenTestMetaStore(t, filepath.Join(t.TempDir(), "t3-meta.db"))
	if err := store.Upsert(ThreadMeta{T3ThreadID: "t-1", BoardID: "b", RepoPath: "/repo"}); err != nil {
		t.Fatalf("upsert: %v", err)
	}
	if err := store.UpdateToolsConfig("t-1", "/repo", `{"linked_issues":["f-1"]}`); err != nil {
		t.Fatalf("UpdateToolsConfig: %v", err)
	}
	if err := store.Delete("t-1"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := store.Get("t-1"); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("expected ErrNoRows after delete, got %v", err)
	}
	issues, err := store.ListIssuesForThread("t-1")
	if err != nil {
		t.Fatalf("ListIssuesForThread: %v", err)
	}
	if len(issues) != 0 {
		t.Fatalf("expected links removed, got %v", issues)
	}
	threads, err := store.ListThreadsForIssue("/repo", "f-1")
	if err != nil {
		t.Fatalf("ListThreadsForIssue: %v", err)
	}
	if len(threads) != 0 {
		t.Fatalf("expected reverse links removed, got %v", threads)
	}
	if err := store.Delete("t-1"); err != nil {
		t.Fatalf("second delete should be idempotent: %v", err)
	}
	if err := store.Delete("  "); err == nil {
		t.Fatal("expected error for empty thread id")
	}
}

func TestMetaStoreUpdateToolsConfigSyncsLinks(t *testing.T) {
	store := mustOpenTestMetaStore(t, filepath.Join(t.TempDir(), "t3-meta.db"))
	if err := store.Upsert(ThreadMeta{
		T3ThreadID: "t-1",
		BoardID:    "board-1",
		RepoPath:   "/repo/a",
		Agent:      "architect",
	}); err != nil {
		t.Fatalf("upsert: %v", err)
	}

	tools := `{"skills":{"s":true},"linked_issues":["f-1","f-2",{"id":"f-3"},{"issue_id":"f-4"},"f-1"," "]}`
	if err := store.UpdateToolsConfig("t-1", "/repo/a", tools); err != nil {
		t.Fatalf("UpdateToolsConfig: %v", err)
	}
	got, err := store.Get("t-1")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if got.ToolsConfigJSON != tools {
		t.Fatalf("tools_config_json = %q, want %q", got.ToolsConfigJSON, tools)
	}
	if got.Agent != "architect" || got.BoardID != "board-1" || got.RepoPath != "/repo/a" {
		t.Fatalf("UpdateToolsConfig clobbered other metadata: %+v", got)
	}
	issues, err := store.ListIssuesForThread("t-1")
	if err != nil {
		t.Fatalf("ListIssuesForThread: %v", err)
	}
	wantIssues := []string{"f-1", "f-2", "f-3", "f-4"}
	if !reflect.DeepEqual(issues, wantIssues) {
		t.Fatalf("issues = %v, want %v", issues, wantIssues)
	}
	threads, err := store.ListThreadsForIssue("/repo/a", "f-2")
	if err != nil {
		t.Fatalf("ListThreadsForIssue repo: %v", err)
	}
	if !reflect.DeepEqual(threads, []string{"t-1"}) {
		t.Fatalf("threads for f-2 = %v", threads)
	}
	otherRepo, err := store.ListThreadsForIssue("/repo/other", "f-2")
	if err != nil {
		t.Fatalf("ListThreadsForIssue other repo: %v", err)
	}
	if len(otherRepo) != 0 {
		t.Fatalf("expected no links in other repo, got %v", otherRepo)
	}
	anyRepo, err := store.ListThreadsForIssue("", "f-2")
	if err != nil {
		t.Fatalf("ListThreadsForIssue any repo: %v", err)
	}
	if !reflect.DeepEqual(anyRepo, []string{"t-1"}) {
		t.Fatalf("threads for f-2 any repo = %v", anyRepo)
	}

	// Shrinking the list drops removed links while keeping kept ones.
	if err := store.UpdateToolsConfig("t-1", "/repo/a", `{"linked_issues":["f-2","f-5"]}`); err != nil {
		t.Fatalf("second UpdateToolsConfig: %v", err)
	}
	issues, _ = store.ListIssuesForThread("t-1")
	if !reflect.DeepEqual(issues, []string{"f-2", "f-5"}) {
		t.Fatalf("issues after shrink = %v", issues)
	}
	threads, _ = store.ListThreadsForIssue("/repo/a", "f-1")
	if len(threads) != 0 {
		t.Fatalf("f-1 link should be gone, got %v", threads)
	}

	// Moving repo scope rewrites link repo_path and meta repo_path.
	if err := store.UpdateToolsConfig("t-1", "/repo/b", `{"linked_issues":["f-2"]}`); err != nil {
		t.Fatalf("third UpdateToolsConfig: %v", err)
	}
	got, _ = store.Get("t-1")
	if got.RepoPath != "/repo/b" {
		t.Fatalf("repo_path = %q, want /repo/b", got.RepoPath)
	}
	if threads, _ := store.ListThreadsForIssue("/repo/a", "f-2"); len(threads) != 0 {
		t.Fatalf("old repo should not match: %v", threads)
	}
	if threads, _ := store.ListThreadsForIssue("/repo/b", "f-2"); !reflect.DeepEqual(threads, []string{"t-1"}) {
		t.Fatalf("new repo should match: %v", threads)
	}

	// Empty tools config resets to "{}" and clears links.
	if err := store.UpdateToolsConfig("t-1", "/repo/b", ""); err != nil {
		t.Fatalf("empty tools UpdateToolsConfig: %v", err)
	}
	got, _ = store.Get("t-1")
	if got.ToolsConfigJSON != "{}" {
		t.Fatalf("tools_config_json = %q, want {}", got.ToolsConfigJSON)
	}
	if issues, _ := store.ListIssuesForThread("t-1"); len(issues) != 0 {
		t.Fatalf("expected links cleared, got %v", issues)
	}
}

func TestMetaStoreUpdateToolsConfigCreatesStubAndValidates(t *testing.T) {
	store := mustOpenTestMetaStore(t, filepath.Join(t.TempDir(), "t3-meta.db"))
	if err := store.UpdateToolsConfig("t-new", "/repo/new", `{"linkedIssues":["f-9"]}`); err != nil {
		t.Fatalf("UpdateToolsConfig stub: %v", err)
	}
	got, err := store.Get("t-new")
	if err != nil {
		t.Fatalf("get stub: %v", err)
	}
	if got.RepoPath != "/repo/new" || got.ToolsConfigJSON != `{"linkedIssues":["f-9"]}` {
		t.Fatalf("unexpected stub meta: %+v", got)
	}
	if got.Agent != "general" || got.ThinkingLevel != "auto" || got.AccessMode != "full" {
		t.Fatalf("unexpected stub defaults: %+v", got)
	}
	if issues, _ := store.ListIssuesForThread("t-new"); !reflect.DeepEqual(issues, []string{"f-9"}) {
		t.Fatalf("camelCase linkedIssues not synced: %v", issues)
	}

	// Invalid JSON must fail without touching existing config or links.
	if err := store.UpdateToolsConfig("t-new", "/repo/new", `{"linked_issues":[`); err == nil {
		t.Fatal("expected error for invalid tools config JSON")
	}
	got, _ = store.Get("t-new")
	if got.ToolsConfigJSON != `{"linkedIssues":["f-9"]}` {
		t.Fatalf("invalid update changed tools_config_json: %q", got.ToolsConfigJSON)
	}
	if issues, _ := store.ListIssuesForThread("t-new"); !reflect.DeepEqual(issues, []string{"f-9"}) {
		t.Fatalf("invalid update changed links: %v", issues)
	}
	if err := store.UpdateToolsConfig("  ", "/repo", "{}"); err == nil {
		t.Fatal("expected error for empty thread id")
	}
	if _, err := store.ListThreadsForIssue("/repo", " "); err == nil {
		t.Fatal("expected error for empty issue id")
	}
	if _, err := store.ListIssuesForThread(" "); err == nil {
		t.Fatal("expected error for empty thread id")
	}
}
