package flow

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
)

func TestCheckSetupWithoutBeads(t *testing.T) {
	repo := t.TempDir()
	st, err := issuestore.Open(context.Background(), repo)
	require.NoError(t, err)
	require.NoError(t, st.Close())
	require.NoError(t, os.WriteFile(filepath.Join(repo, ".fabrik", "config.yaml"), []byte("x: 1\n"), 0o644))
	require.NoError(t, CheckSetup(repo))
}

func TestCheckSetupAcceptsTOMLConfig(t *testing.T) {
	repo := t.TempDir()
	st, err := issuestore.Open(context.Background(), repo)
	require.NoError(t, err)
	require.NoError(t, st.Close())
	cfgPath := filepath.Join(repo, ".fabrik", "config.toml")
	require.NoError(t, os.WriteFile(cfgPath, []byte("[sync]\nissues = true\n"), 0o644))
	require.NoError(t, CheckSetup(repo))
}

func TestCheckSetupRequiresConfig(t *testing.T) {
	repo := t.TempDir()
	st, err := issuestore.Open(context.Background(), repo)
	require.NoError(t, err)
	require.NoError(t, st.Close())
	require.Error(t, CheckSetup(repo))
}
