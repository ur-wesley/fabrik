package appupdate

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type tarEntry struct {
	name     string
	typeflag byte
	mode     int64
	body     string
	linkname string
}

// buildTarGz writes entries to a new .tar.gz under t's temp dir and returns its path.
func buildTarGz(t *testing.T, entries []tarEntry) string {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, e := range entries {
		hdr := &tar.Header{Name: e.name, Typeflag: e.typeflag, Mode: e.mode, Linkname: e.linkname}
		if e.typeflag == tar.TypeReg {
			hdr.Size = int64(len(e.body))
		}
		require.NoError(t, tw.WriteHeader(hdr))
		if e.typeflag == tar.TypeReg {
			_, err := tw.Write([]byte(e.body))
			require.NoError(t, err)
		}
	}
	require.NoError(t, tw.Close())
	require.NoError(t, gz.Close())
	p := filepath.Join(t.TempDir(), "archive.tar.gz")
	require.NoError(t, os.WriteFile(p, buf.Bytes(), 0o600))
	return p
}

func TestWindowsInstallerCmdLineWithSpaces(t *testing.T) {
	got := windowsInstallerCmdLine(`C:\Users\Jane Doe\AppData\Local\Temp\fabrik-gui-update-3.3.0.exe`,
		`C:\Users\Jane Doe\AppData\Local\Programs\Fabrik GUI`)
	want := `"C:\Users\Jane Doe\AppData\Local\Temp\fabrik-gui-update-3.3.0.exe" /S /UPDATE /D=C:\Users\Jane Doe\AppData\Local\Programs\Fabrik GUI`
	assert.Equal(t, want, got)
	// /D= must be the last argument and must not be quoted.
	assert.True(t, strings.HasSuffix(got, " /D=C:\\Users\\Jane Doe\\AppData\\Local\\Programs\\Fabrik GUI"))
	assert.NotContains(t, got, `/D="`)
}

func TestMacBundleRoot(t *testing.T) {
	bundle := filepath.Join("Applications", "Fabrik GUI.app")
	got, err := macBundleRoot(filepath.Join(bundle, "Contents", "MacOS", "bin"))
	require.NoError(t, err)
	assert.Equal(t, filepath.Clean(bundle), got)

	for _, bad := range []string{
		filepath.Join("Applications", "Fabrik", "Contents", "MacOS", "bin"),
		filepath.Join("opt", "fabrik", "bin"),
		filepath.Join("Applications", "Fabrik.app", "MacOS", "bin"),
	} {
		_, err := macBundleRoot(bad)
		assert.Error(t, err, bad)
	}
}

func TestExtractTarGzNormalBundle(t *testing.T) {
	src := buildTarGz(t, []tarEntry{
		{name: "Fabrik GUI.app/", typeflag: tar.TypeDir, mode: 0o755},
		{name: "Fabrik GUI.app/Contents/", typeflag: tar.TypeDir, mode: 0o755},
		{name: "Fabrik GUI.app/Contents/MacOS/", typeflag: tar.TypeDir, mode: 0o755},
		{name: "Fabrik GUI.app/Contents/MacOS/bin", typeflag: tar.TypeReg, mode: 0o755, body: "binary"},
		{name: "Fabrik GUI.app/Contents/Info.plist", typeflag: tar.TypeReg, mode: 0o644, body: "plist"},
	})
	dest := filepath.Join(t.TempDir(), "stage")
	require.NoError(t, extractTarGz(src, dest))

	got, err := os.ReadFile(filepath.Join(dest, "Fabrik GUI.app", "Contents", "MacOS", "bin"))
	require.NoError(t, err)
	assert.Equal(t, "binary", string(got))
	plist, err := os.ReadFile(filepath.Join(dest, "Fabrik GUI.app", "Contents", "Info.plist"))
	require.NoError(t, err)
	assert.Equal(t, "plist", string(plist))

	if runtime.GOOS != "windows" {
		info, err := os.Stat(filepath.Join(dest, "Fabrik GUI.app", "Contents", "MacOS", "bin"))
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o755), info.Mode().Perm(), "exec bit must survive extraction")
	}
}

func TestExtractTarGzRejectsUnsafeEntries(t *testing.T) {
	cases := map[string]tarEntry{
		"dotdot traversal": {name: "../evil", typeflag: tar.TypeReg, mode: 0o644, body: "x"},
		"nested traversal": {name: "Fabrik GUI.app/../../evil", typeflag: tar.TypeReg, mode: 0o644, body: "x"},
		"absolute path":    {name: "/etc/evil", typeflag: tar.TypeReg, mode: 0o644, body: "x"},
		"symlink escape": {
			name: "Fabrik GUI.app/link", typeflag: tar.TypeSymlink, linkname: "../../../../outside",
		},
		"absolute symlink": {name: "link", typeflag: tar.TypeSymlink, linkname: "/etc/passwd"},
		"hard link":        {name: "hard", typeflag: tar.TypeLink, linkname: "x"},
	}
	for name, entry := range cases {
		t.Run(name, func(t *testing.T) {
			src := buildTarGz(t, []tarEntry{entry})
			root := t.TempDir()
			dest := filepath.Join(root, "stage")
			err := extractTarGz(src, dest)
			require.Error(t, err)
			_, statErr := os.Stat(filepath.Join(root, "evil"))
			assert.True(t, os.IsNotExist(statErr), "nothing may be written outside dest")
		})
	}
}

func TestExtractTarGzSymlinkInsideAllowed(t *testing.T) {
	src := buildTarGz(t, []tarEntry{
		{name: "app/real.txt", typeflag: tar.TypeReg, mode: 0o644, body: "data"},
		{name: "app/alias.txt", typeflag: tar.TypeSymlink, linkname: "real.txt"},
	})
	dest := filepath.Join(t.TempDir(), "stage")
	if err := extractTarGz(src, dest); err != nil {
		t.Skipf("symlinks unavailable on this host: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(dest, "app", "alias.txt"))
	require.NoError(t, err)
	assert.Equal(t, "data", string(got))
}

func TestExtractTarGzRejectsWriteThroughSymlink(t *testing.T) {
	// A symlink created earlier in the archive must not be used as a directory
	// prefix for a later entry. On Windows the symlink itself may fail to create,
	// which is also a rejection; either way the entry must not be written.
	src := buildTarGz(t, []tarEntry{
		{name: "app/inner", typeflag: tar.TypeSymlink, linkname: "."},
		{name: "app/inner/evil.txt", typeflag: tar.TypeReg, mode: 0o644, body: "x"},
	})
	dest := filepath.Join(t.TempDir(), "stage")
	err := extractTarGz(src, dest)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "symlink")
	_, statErr := os.Stat(filepath.Join(dest, "app", "inner", "evil.txt"))
	assert.True(t, os.IsNotExist(statErr))
}

func TestExtractTarGzRejectsOversize(t *testing.T) {
	src := buildTarGz(t, []tarEntry{{name: "big", typeflag: tar.TypeReg, mode: 0o644, body: "0123456789"}})
	orig := maxExtractBytes
	maxExtractBytes = 4
	t.Cleanup(func() { maxExtractBytes = orig })
	err := extractTarGz(src, filepath.Join(t.TempDir(), "stage"))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "exceeds")
}

func writeFileOrFail(t *testing.T, p, content string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(p), 0o755))
	require.NoError(t, os.WriteFile(p, []byte(content), 0o600))
}

func readFileString(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	require.NoError(t, err)
	return string(b)
}

func TestSwapBundleSuccess(t *testing.T) {
	dir := t.TempDir()
	current := filepath.Join(dir, "Fabrik GUI.app")
	staged := filepath.Join(dir, "staged", "Fabrik GUI.app")
	writeFileOrFail(t, filepath.Join(current, "v"), "old")
	writeFileOrFail(t, filepath.Join(staged, "v"), "new")

	backup, err := swapBundle(current, staged)
	require.NoError(t, err)
	assert.Equal(t, current+".old", backup)
	assert.Equal(t, "new", readFileString(t, filepath.Join(current, "v")))
	assert.Equal(t, "old", readFileString(t, filepath.Join(backup, "v")))
	_, err = os.Stat(staged)
	assert.True(t, os.IsNotExist(err))
}

func TestSwapBundleReplacesPreexistingOld(t *testing.T) {
	dir := t.TempDir()
	current := filepath.Join(dir, "Fabrik GUI.app")
	staged := filepath.Join(dir, "staged")
	writeFileOrFail(t, filepath.Join(current, "v"), "current")
	writeFileOrFail(t, filepath.Join(current+".old", "v"), "stale-old")
	writeFileOrFail(t, filepath.Join(staged, "v"), "new")

	backup, err := swapBundle(current, staged)
	require.NoError(t, err)
	assert.Equal(t, "current", readFileString(t, filepath.Join(backup, "v")))
	assert.Equal(t, "new", readFileString(t, filepath.Join(current, "v")))
}

func TestSwapBundleFailureRestoresCurrent(t *testing.T) {
	dir := t.TempDir()
	current := filepath.Join(dir, "Fabrik GUI.app")
	writeFileOrFail(t, filepath.Join(current, "v"), "current")
	missing := filepath.Join(dir, "does-not-exist")

	_, err := swapBundle(current, missing)
	require.Error(t, err)
	assert.Equal(t, "current", readFileString(t, filepath.Join(current, "v")))
	_, statErr := os.Stat(current + ".old")
	assert.True(t, os.IsNotExist(statErr), "backup must be renamed back")
}

func TestSwapFileSuccess(t *testing.T) {
	dir := t.TempDir()
	current := filepath.Join(dir, "Fabrik.AppImage")
	staged := filepath.Join(dir, "staged.AppImage")
	writeFileOrFail(t, current, "old-image")
	writeFileOrFail(t, staged, "new-image")

	backup, err := swapFile(current, staged)
	require.NoError(t, err)
	assert.Equal(t, current+".old", backup)
	assert.Equal(t, "new-image", readFileString(t, current))
	assert.Equal(t, "old-image", readFileString(t, backup))
	_, statErr := os.Stat(current + ".new")
	assert.True(t, os.IsNotExist(statErr), "temporary .new file must be consumed")
	if runtime.GOOS != "windows" {
		info, err := os.Stat(current)
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o755), info.Mode().Perm())
	}
}

func TestSwapFileReplacesPreexistingOldAndNew(t *testing.T) {
	dir := t.TempDir()
	current := filepath.Join(dir, "Fabrik.AppImage")
	staged := filepath.Join(dir, "staged.AppImage")
	writeFileOrFail(t, current, "current")
	writeFileOrFail(t, current+".old", "stale")
	writeFileOrFail(t, current+".new", "leftover")
	writeFileOrFail(t, staged, "new")

	backup, err := swapFile(current, staged)
	require.NoError(t, err)
	assert.Equal(t, "current", readFileString(t, backup))
	assert.Equal(t, "new", readFileString(t, current))
}

func TestSwapFileFailureRestoresCurrent(t *testing.T) {
	dir := t.TempDir()
	current := filepath.Join(dir, "Fabrik.AppImage")
	writeFileOrFail(t, current, "current")

	_, err := swapFile(current, filepath.Join(dir, "missing.AppImage"))
	require.Error(t, err)
	assert.Equal(t, "current", readFileString(t, current))
	_, statErr := os.Stat(current + ".new")
	assert.True(t, os.IsNotExist(statErr))
}

func TestDirWritable(t *testing.T) {
	dir := t.TempDir()
	assert.True(t, dirWritable(dir))
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	assert.Empty(t, entries, "probe file must be removed")
	assert.False(t, dirWritable(filepath.Join(dir, "missing")))
}
