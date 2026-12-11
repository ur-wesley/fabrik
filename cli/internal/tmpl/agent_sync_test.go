package tmpl

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// regenHint is the fix printed on agent template drift.
const regenHint = "run go generate ./internal/tmpl"

// compareAgentDirs checks that dst holds exactly the source files with
// byte-identical content. It names the first mismatch and how to fix it.
func compareAgentDirs(src, dst string) error {
	srcFiles, err := readAgentFiles(src)
	if err != nil {
		return err
	}
	dstFiles, err := readAgentFiles(dst)
	if err != nil {
		return err
	}
	for name, want := range srcFiles {
		got, ok := dstFiles[name]
		if !ok {
			return fmt.Errorf("fabrik: agent template %s missing from %s: %s", name, dst, regenHint)
		}
		if !bytes.Equal(want, got) {
			return fmt.Errorf("fabrik: agent template %s differs from source: %s", name, regenHint)
		}
	}
	for name := range dstFiles {
		if _, ok := srcFiles[name]; !ok {
			return fmt.Errorf("fabrik: agent template %s extra in %s: %s", name, dst, regenHint)
		}
	}
	return nil
}

// readAgentFiles maps file name to raw bytes for the regular files in dir.
func readAgentFiles(dir string) (map[string][]byte, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("fabrik: read agent dir %s: %w", dir, err)
	}
	out := make(map[string][]byte, len(entries))
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, fmt.Errorf("fabrik: read agent template %s: %w", e.Name(), err)
		}
		out[e.Name()] = raw
	}
	return out, nil
}

func TestCompareAgentDirs(t *testing.T) {
	write := func(dir, name, body string) {
		t.Helper()
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644))
	}

	t.Run("equal", func(t *testing.T) {
		src := t.TempDir()
		dst := t.TempDir()
		write(src, "plan.md", "# plan\n")
		write(dst, "plan.md", "# plan\n")
		assert.NoError(t, compareAgentDirs(src, dst))
	})

	t.Run("differing byte", func(t *testing.T) {
		src := t.TempDir()
		dst := t.TempDir()
		write(src, "plan.md", "# plan\n")
		write(dst, "plan.md", "# plan!\n")
		err := compareAgentDirs(src, dst)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "plan.md")
		assert.Contains(t, err.Error(), regenHint)
	})

	t.Run("missing file", func(t *testing.T) {
		src := t.TempDir()
		dst := t.TempDir()
		write(src, "plan.md", "# plan\n")
		err := compareAgentDirs(src, dst)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "plan.md")
		assert.Contains(t, err.Error(), regenHint)
	})

	t.Run("extra file", func(t *testing.T) {
		src := t.TempDir()
		dst := t.TempDir()
		write(src, "plan.md", "# plan\n")
		write(dst, "plan.md", "# plan\n")
		write(dst, "stale.md", "# stale\n")
		err := compareAgentDirs(src, dst)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "stale.md")
		assert.Contains(t, err.Error(), regenHint)
	})
}

// TestAgentTemplateCopiesInSync guards the generated agent copies: the
// canonical sources are cli/internal/tmpl/agents and
// cli/internal/plugin/fabrik/agents; install/templates/agents and
// plugins/fabrik/agents must be byte-identical copies.
func TestAgentTemplateCopiesInSync(t *testing.T) {
	root := repoRoot(t)
	pairs := [][2]string{
		{
			filepath.Join(root, filepath.FromSlash("cli/internal/tmpl/agents")),
			filepath.Join(root, filepath.FromSlash("install/templates/agents")),
		},
		{
			filepath.Join(root, filepath.FromSlash("cli/internal/plugin/fabrik/agents")),
			filepath.Join(root, filepath.FromSlash("plugins/fabrik/agents")),
		},
	}
	for _, p := range pairs {
		assert.NoError(t, compareAgentDirs(p[0], p[1]), "src %s dst %s", p[0], p[1])
	}
}
