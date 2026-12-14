// Package guiapi is the PUBLIC in-process façade over the repo issue store
// (cli/internal/issuestore), machine memory (cli/internal/memory) and the repo
// code graph (cli/internal/graph).
//
// cli/internal/* cannot be imported from the gui module (Go internal rule), so
// this package re-exports the CLI command surface as plain Go calls. The gui
// module imports it through its existing
// `replace github.com/ur-wesley/fabrik/cli => ../cli` directive, which removes
// the 60-250ms Windows `fabrik.exe` spawn from every GUI RPC while keeping the
// exact JSON payloads the CLI prints with `--json`.
//
// Every function returns the bytes the CLI would write to stdout, so callers
// unmarshal into their own (already CLI-shaped) structs and keep byte-for-byte
// parity with `fabrik <cmd> --json`. Errors carry the CLI's message text.
//
// Long-lived hosts (Wails) call Init once to share one memory.db and one
// graph.db connection per repo instead of reopening them per RPC.
package guiapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"sync"

	"github.com/ur-wesley/fabrik/cli/internal/export"
	"github.com/ur-wesley/fabrik/cli/internal/graph"
	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
	"github.com/ur-wesley/fabrik/cli/internal/memory"
	"github.com/ur-wesley/fabrik/cli/internal/store"
)

// nolint:gochecknoglobals // process-wide init latch, intentionally package-level.
var initOnce sync.Once

// Init enables the shared connection pools for long-lived hosts (Wails).
// Idempotent; safe to call from every client constructor.
func Init() {
	initOnce.Do(func() {
		memory.EnableSharedPool(true)
		graph.EnableSharedPool(true)
	})
}

// ResetForTest drops the shared handles and the latch so tests can re-point
// FABRIK_MEMORY_DIR / repo roots at fresh temp directories.
func ResetForTest() {
	memory.ResetSharedPoolForTest()
	graph.ResetSharedPoolForTest()
	initOnce = sync.Once{}
}

// encode renders v exactly like the CLI `--json` printers: one JSON document
// with a trailing newline.
func encode(v any) ([]byte, error) {
	var buf bytes.Buffer
	if err := json.NewEncoder(&buf).Encode(v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func closeQuiet(c io.Closer) {
	if c != nil {
		_ = c.Close() //nolint:errcheck // best-effort close matches the CLI.
	}
}

// autoSyncEnvAllowed keeps explicit memory-dir overrides isolated; it mirrors
// the CLI's repo.go helper so snapshots are not merged into test stores.
func autoSyncEnvAllowed() bool {
	return os.Getenv("FABRIK_MEMORY_DIR") == ""
}

// requireRepo mirrors `store.RequireRepo(repoStartDir())` for callers that pass
// the repo path explicitly instead of relying on the process working directory.
func requireRepo(repo string) (string, error) {
	return store.RequireRepo(repo)
}

// autoImportRepo merges changed .fabrik/export snapshots before a store read,
// mirroring the CLI pre-run hook. Failures never block the command.
func autoImportRepo(ctx context.Context, repo string) {
	if !autoSyncEnvAllowed() {
		return
	}
	root, err := requireRepo(repo)
	if err != nil || root == "" {
		return
	}
	_, _ = export.ImportRepoIfChanged(ctx, root) //nolint:errcheck // CLI warns on stderr and continues.
}

// publishMemoryRepo debounces a repo memory snapshot export after a mutation,
// mirroring the CLI's post-save hook.
func publishMemoryRepo(repo string) {
	if !autoSyncEnvAllowed() {
		return
	}
	root, err := requireRepo(repo)
	if err != nil || root == "" {
		return
	}
	_ = export.PublishMemoryAfterSave(root) //nolint:errcheck // snapshot export is best-effort.
}

// publishIssueWrite mirrors the CLI write hook: export the repo snapshot after
// an issue mutation.
func publishIssueWrite(ctx context.Context, st *issuestore.Store, issueID string) error {
	return export.PublishAfterSave(ctx, st, issueID, "write")
}

// publishIssueNote mirrors the CLI note hook (distinct op label).
func publishIssueNote(ctx context.Context, st *issuestore.Store, issueID string) error {
	return export.PublishAfterSave(ctx, st, issueID, "note")
}

// issueStoreErr mirrors the CLI's issue error shim (not-found names the id).
func issueStoreErr(id string, err error) error {
	if errors.Is(err, issuestore.ErrNotFound) {
		return fmt.Errorf("fabrik: issue %s not found", id)
	}
	return issuestore.StoreErr(err)
}

// openIssueStore mirrors the CLI: resolve the repo root, auto-import changed
// snapshots, then open the SQLite store. The handle is per call (the CLI does
// the same) so repo resets and removals never fight a process-wide file lock.
func openIssueStore(ctx context.Context, repo string) (*issuestore.Store, error) {
	root, err := requireRepo(repo)
	if err != nil {
		return nil, err
	}
	autoImportRepo(ctx, root)
	return issuestore.Open(ctx, root)
}

// openGraph mirrors the CLI graph opener (repo-root resolution included).
func openGraph(ctx context.Context, repo string) (*graph.DB, error) {
	return graph.Open(ctx, repo)
}
