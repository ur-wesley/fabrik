package main

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/homeapi"
	"github.com/ur-wesley/fabrik/cli/quickreach"
)

// isolateHome points every store the home API touches at temp dirs.
func isolateHome(t *testing.T) string {
	t.Helper()
	t.Setenv("FABRIK_HOME_DIR", t.TempDir())
	qr := filepath.Join(t.TempDir(), "quick-reach.db")
	t.Setenv("FABRIK_QUICK_REACH_DB", qr)
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	t.Setenv("FABRIK_MEMORY_DIR", t.TempDir())
	return qr
}

func TestHomeExecCmdFromStdin(t *testing.T) {
	isolateHome(t)
	cmd := newRootCmd()
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetErr(&buf)
	cmd.SetIn(strings.NewReader("return 2"))
	cmd.SetArgs([]string{"home", "exec", "-"})
	require.NoError(t, cmd.Execute())
	assert.Contains(t, buf.String(), `"result":2`)
}

func TestHomeExecCmdFailureExitsNonZero(t *testing.T) {
	isolateHome(t)
	cmd := newRootCmd()
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetErr(&buf)
	cmd.SetIn(strings.NewReader("throw new Error('boom')"))
	cmd.SetArgs([]string{"home", "exec", "-"})
	require.Error(t, cmd.Execute())
	assert.Contains(t, buf.String(), `"ok":false`)
}

func TestHomeAPICmdDescribesNamespace(t *testing.T) {
	isolateHome(t)
	out, err := run(t, "home", "api", "quickreach")
	require.NoError(t, err)
	assert.Contains(t, out, "fabrik.quickreach.addItem")
}

func TestHomeChangesApply(t *testing.T) {
	qr := isolateHome(t)
	ctx := context.Background()

	store, err := quickreach.OpenAt(ctx, qr)
	require.NoError(t, err)
	saved, err := store.UpsertItem(ctx, quickreach.Item{Label: "Doomed", Kind: "url", Target: "https://example.com"})
	require.NoError(t, err)
	require.NoError(t, store.Close())

	res := homeapi.Exec(ctx, homeapi.Default(),
		`fabrik.quickreach.removeItem({id: "`+saved.ID+`"})`, homeapi.ExecOptions{})
	require.True(t, res.OK, res.Error)
	require.NotNil(t, res.ChangeSet)
	require.Equal(t, "pending", res.ChangeSet.Status)

	out, err := run(t, "home", "changes", "apply", res.ChangeSet.ID)
	require.NoError(t, err, out)

	store, err = quickreach.OpenAt(ctx, qr)
	require.NoError(t, err)
	defer func() { require.NoError(t, store.Close()) }()
	items, err := store.ListItems(ctx)
	require.NoError(t, err)
	for _, it := range items {
		assert.NotEqual(t, saved.ID, it.ID, "item should be removed by applied change set")
	}
}
