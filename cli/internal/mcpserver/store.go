package mcpserver

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/export"
	"github.com/ur-wesley/fabrik/cli/internal/graph"
	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
	"github.com/ur-wesley/fabrik/cli/internal/store"
)

func openIssueStore(ctx context.Context, projectPath string) (*issuestore.Store, error) {
	start := projectPath
	if start == "" {
		wd, err := sessionCwd(ctx)
		if err != nil {
			return nil, err
		}
		start = wd
	}
	//nolint:contextcheck // store.RequireRepo shells out to git; no context API exists upstream.
	root, err := store.RequireRepo(start)
	if err != nil {
		return nil, mapStoreErr(err)
	}
	autoImportRepoBestEffort(ctx, root)
	st, err := issuestore.Open(ctx, root)
	if err != nil {
		return nil, mapStoreErr(err)
	}
	return st, nil
}

// autoImportRepoBestEffort merges changed .fabrik/export snapshots before a
// store read. Import failures must not block the MCP tool. Explicit
// FABRIK_MEMORY_DIR overrides stay isolated from repo snapshots.
func autoImportRepoBestEffort(ctx context.Context, root string) {
	if memoryDirOverride(ctx) {
		return
	}
	//nolint:errcheck // best-effort auto-import; store reads stay available.
	_, _ = export.ImportRepoIfChanged(ctx, root)
}

// memoryDirOverride reports whether an explicit memory directory override is in
// effect, either for this session or for the process.
func memoryDirOverride(ctx context.Context) bool {
	if strings.TrimSpace(sessionConfigOrEnv(ctx).MemoryDir) != "" {
		return true
	}
	return strings.TrimSpace(os.Getenv("FABRIK_MEMORY_DIR")) != ""
}

// afterMemoryWrite debounces a repo memory export when cwd is inside a repo.
func afterMemoryWrite(ctx context.Context) {
	if memoryDirOverride(ctx) {
		return
	}
	wd, err := sessionCwd(ctx)
	if err != nil {
		return
	}
	root, ok := store.RepoRootContext(ctx, wd)
	if !ok {
		return
	}
	//nolint:errcheck // best-effort debounced export.
	_ = export.PublishMemoryAfterSave(root)
}

func afterIssueWrite(ctx context.Context, st *issuestore.Store, issueID string, publish bool) error {
	if !publish {
		return nil
	}
	if err := export.PublishAfterSave(ctx, st, issueID, "write"); err != nil {
		return mapStoreErr(err)
	}
	return nil
}

func openGraphDB(ctx context.Context, projectPath string) (*graph.DB, error) {
	start := projectPath
	if start == "" {
		wd, err := sessionCwd(ctx)
		if err != nil {
			return nil, err
		}
		start = wd
	}
	db, err := graph.Open(ctx, start)
	if err != nil {
		return nil, mapStoreErr(err)
	}
	return db, nil
}

func mapStoreErr(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, store.ErrNoStore) {
		return errors.New("no store (run fabrik init)")
	}
	if isStoreBusy(err) {
		return errors.New("store busy (another fabrik process holds the lock)")
	}
	var save *export.SaveExportError
	if errors.As(err, &save) {
		return save
	}
	return err
}

func isStoreBusy(err error) bool {
	if errors.Is(err, sql.ErrConnDone) {
		return false
	}
	msg := strings.ToLower(err.Error())
	if strings.Contains(msg, "database is locked") || strings.Contains(msg, "sqlite_busy") {
		return true
	}
	if strings.Contains(msg, "lock wait timeout") || strings.Contains(msg, "cannot acquire lock") {
		return true
	}
	return false
}
