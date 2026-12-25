package export

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
)

// TestOwnExportDoesNotRestoreRemovedDep: exports lag behind writes, so a read right after a removal still finds the
// previous snapshot of this store. Importing it would merge the removed dependency back in.
func TestOwnExportDoesNotRestoreRemovedDep(t *testing.T) {
	exports := map[string]func(ctx context.Context, st *issuestore.Store) error{
		"background export": func(ctx context.Context, st *issuestore.Store) error {
			_, err := Issues(ctx, st)
			return err
		},
		"sync export": func(ctx context.Context, st *issuestore.Store) error {
			_, err := ExportRepoEnabled(ctx, st.Repo)
			return err
		},
	}
	for name, exportSnapshot := range exports {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			repo := t.TempDir()
			writeSyncConfig(t, repo, "", true, false, false, true)
			st, err := issuestore.Open(ctx, repo)
			require.NoError(t, err)
			defer closeQuiet(st)
			blocked, err := st.Create(ctx, issuestore.CreateInput{Title: "Blocked", Kind: "task", Status: "open"})
			require.NoError(t, err)
			blocker, err := st.Create(ctx, issuestore.CreateInput{Title: "Blocker", Kind: "task", Status: "open"})
			require.NoError(t, err)
			_, err = st.Dep(ctx, blocked.ID, blocker.ID, "blocks")
			require.NoError(t, err)
			require.NoError(t, exportSnapshot(ctx, st))

			_, err = st.RemoveDep(ctx, blocked.ID, blocker.ID, "blocks")
			require.NoError(t, err)
			_, err = ImportRepoIfChanged(ctx, repo)
			require.NoError(t, err)

			deps, err := st.IssueDeps(ctx)
			require.NoError(t, err)
			assert.Empty(t, deps)
		})
	}
}
