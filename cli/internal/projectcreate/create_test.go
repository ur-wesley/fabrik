package projectcreate

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func isolateProjectEnv(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	home := filepath.Join(root, "home")
	require.NoError(t, os.MkdirAll(home, 0o750))
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, ".local", "share"))
	t.Setenv("FABRIK_HOME_DIR", filepath.Join(home, ".fabrik"))
	t.Setenv("FABRIK_MEMORY_DIR", filepath.Join(home, ".fabrik"))
	t.Setenv("DSH_HOME", "")
	return root
}

func TestValidateNameAcceptsPlainFolderNames(t *testing.T) {
	for _, name := range []string{
		"my-app", "Project_1", "alpha.beta", "123", "Ünicode", "console", "COM10",
	} {
		t.Run(name, func(t *testing.T) {
			assert.NoError(t, ValidateName(name))
		})
	}
}

func TestValidateNameRejectsUnsafeNames(t *testing.T) {
	cases := []string{
		"", ".", "..", "-dash", "a/b", `a\b`, "../escape", "a/../b",
		"two words", "tab\there", "null\x00byte", "delete\x7fchar",
		"trailing.", "trailing ", "CON", "con", "Con.txt", "PRN.log",
		"AUX", "NUL", "COM1", "com9.txt", "LPT1", "lpt9.md",
	}
	for _, name := range cases {
		t.Run(name, func(t *testing.T) {
			assert.Error(t, ValidateName(name), "name %q must be rejected", name)
		})
	}
}

func TestCreateCreatesFolderAndDefaultsTitle(t *testing.T) {
	parent := t.TempDir()
	res, err := Create(context.Background(), CreateOptions{Name: "new-app", ParentDir: parent})
	require.NoError(t, err)
	assert.Equal(t, "new-app", res.Title)
	assert.Equal(t, filepath.Join(parent, "new-app"), res.Path)
	assert.False(t, res.GitInitialized)
	assert.False(t, res.FabrikInitialized)
	assert.DirExists(t, res.Path)
}

func TestCreateRefusesExistingDestination(t *testing.T) {
	parent := t.TempDir()
	dest := filepath.Join(parent, "existing")
	require.NoError(t, os.Mkdir(dest, 0o750))
	marker := filepath.Join(dest, "keep.txt")
	require.NoError(t, os.WriteFile(marker, []byte("keep"), 0o644))

	_, err := Create(context.Background(), CreateOptions{Name: "existing", ParentDir: parent})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "already exists")
	body, readErr := os.ReadFile(marker)
	require.NoError(t, readErr)
	assert.Equal(t, "keep", string(body), "existing destination must never be overwritten")
}

func TestCreateValidatesParent(t *testing.T) {
	parent := t.TempDir()
	file := filepath.Join(parent, "not-a-dir")
	require.NoError(t, os.WriteFile(file, []byte("x"), 0o644))

	_, err := Create(context.Background(), CreateOptions{Name: "child", ParentDir: file})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not a directory")

	_, err = Create(context.Background(), CreateOptions{Name: "child", ParentDir: filepath.Join(parent, "missing")})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "does not exist")

	_, err = Create(context.Background(), CreateOptions{Name: "../escape", ParentDir: parent})
	require.Error(t, err)
}

func TestCreateGitInitCreatesGitFolder(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	parent := t.TempDir()
	res, err := Create(context.Background(), CreateOptions{
		Name: "git-project", ParentDir: parent, GitInit: true,
	})
	require.NoError(t, err)
	assert.True(t, res.GitInitialized)
	assert.DirExists(t, filepath.Join(res.Path, ".git"))
}

func TestCreateFabrikInitCreatesStoresAndAgentsMD(t *testing.T) {
	isolateProjectEnv(t)
	parent := t.TempDir()
	res, err := Create(context.Background(), CreateOptions{
		Name: "fabrik-project", ParentDir: parent, Title: "Fabrik Project",
		FabrikInit: true, Apps: []string{"opencode"},
	})
	require.NoError(t, err)
	assert.Equal(t, "Fabrik Project", res.Title)
	assert.True(t, res.FabrikInitialized)
	assert.FileExists(t, filepath.Join(res.Path, ".fabrik", "issues.db"))
	assert.FileExists(t, filepath.Join(res.Path, "AGENTS.md"))
}

func TestCreateRollsBackOnFabrikInitFailure(t *testing.T) {
	isolateProjectEnv(t)
	parent := t.TempDir()
	dest := filepath.Join(parent, "broken")
	_, err := Create(context.Background(), CreateOptions{
		Name: "broken", ParentDir: parent, FabrikInit: true, Apps: []string{"not-an-app"},
	})
	require.Error(t, err)
	_, statErr := os.Lstat(dest)
	assert.True(t, os.IsNotExist(statErr), "failed initialization must remove the new folder, stat err=%v", statErr)
}
