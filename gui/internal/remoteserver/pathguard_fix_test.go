package remoteserver

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func checkNestedArg(t *testing.T, g *PathGuard, arg string) error {
	t.Helper()
	table := PathArgs{"Other.Method": {}}
	return g.CheckArgs("Other.Method", []json.RawMessage{json.RawMessage(arg)}, table)
}

// encoding/json binds struct fields case-insensitively, so every casing must be refused.
func TestPathGuardNestedKeysMatchCaseInsensitively(t *testing.T) {
	g := newTestGuard(t, t.TempDir())
	for _, arg := range []string{
		`{"Repo_Path":"/etc"}`,
		`{"REPOPATH":"/etc"}`,
		`{"repoPath":"/etc"}`,
		`{"Working_Dir":"/etc"}`,
		`{"Output-Dir":"/etc"}`,
		`{"DESTINATION":"/etc"}`,
		`{"deſt":"/etc"}`,
	} {
		if err := checkNestedArg(t, g, arg); !errors.Is(err, ErrPathOutsideRoots) {
			t.Errorf("CheckArgs(%s) = %v, want ErrPathOutsideRoots", arg, err)
		}
	}
}

func TestPathGuardNestedNewKeysRefusedOutsideRoots(t *testing.T) {
	root := t.TempDir()
	g := newTestGuard(t, root)
	keys := []string{"working_dir", "workingdir", "work_dir", "repo_dir", "project_root", "target_dir", "dest", "destination", "output_dir"}
	for _, k := range keys {
		outside, _ := json.Marshal(map[string]string{k: "/etc"})
		if err := checkNestedArg(t, g, string(outside)); !errors.Is(err, ErrPathOutsideRoots) {
			t.Errorf("key %q outside = %v, want ErrPathOutsideRoots", k, err)
		}
		inside, _ := json.Marshal(map[string]string{k: filepath.Join(root, "x")})
		if err := checkNestedArg(t, g, string(inside)); err != nil {
			t.Errorf("key %q inside = %v, want nil", k, err)
		}
	}
}

func TestValidateRootsRefusesProtectedAndAncestors(t *testing.T) {
	base := t.TempDir()
	home := filepath.Join(base, "home")
	data := filepath.Join(home, ".config", "io.w4y.fabrik")
	server := filepath.Join(data, "server")
	for _, d := range []string{server, filepath.Join(home, "fabrik-projects")} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	protected := []string{home, data, server}

	refused := map[string]string{
		"home itself":       home,
		"ancestor of home":  base,
		"data dir itself":   data,
		"ancestor of data":  filepath.Join(home, ".config"),
		"server dir itself": server,
	}
	for name, root := range refused {
		err := ValidateRoots([]string{root}, protected)
		if err == nil {
			t.Errorf("%s: ValidateRoots(%s) = nil, want refusal", name, root)
			continue
		}
		if !strings.Contains(err.Error(), "would expose") || !strings.Contains(err.Error(), "choose a more specific folder") {
			t.Errorf("%s: error text = %q", name, err)
		}
	}

	allowed := []string{
		filepath.Join(home, "fabrik-projects"),
		filepath.Join(home, "Documents"),
		filepath.Join(base, "homeextra"), // shares a name prefix with home but is a sibling
	}
	for _, root := range allowed {
		if err := ValidateRoots([]string{root}, protected); err != nil {
			t.Errorf("ValidateRoots(%s) = %v, want nil", root, err)
		}
	}
}

func TestValidateRootsRefusesFilesystemRoot(t *testing.T) {
	fsRoot := filepath.VolumeName(t.TempDir()) + string(filepath.Separator)
	if err := ValidateRoots([]string{fsRoot}, nil); err == nil {
		t.Fatalf("ValidateRoots(%s) = nil, want refusal", fsRoot)
	}
}

func TestValidateRootsRequiresAbsolute(t *testing.T) {
	if err := ValidateRoots([]string{"relative/dir"}, nil); err == nil {
		t.Fatal("ValidateRoots(relative) = nil, want refusal")
	}
}

func TestValidateRootsRefusesAnyBadRoot(t *testing.T) {
	home := t.TempDir()
	good := filepath.Join(t.TempDir(), "ok")
	if err := ValidateRoots([]string{good, home}, []string{home}); err == nil {
		t.Fatal("one protected root among valid roots = nil, want refusal")
	}
}

func TestValidateRootsResolvesSymlinks(t *testing.T) {
	home := t.TempDir()
	base := t.TempDir()
	link := filepath.Join(base, "link")
	if err := os.Symlink(home, link); err != nil {
		t.Skipf("symlink creation not available: %v", err)
	}
	if err := ValidateRoots([]string{link}, []string{home}); err == nil {
		t.Fatal("symlink to protected folder = nil, want refusal")
	}
}

func TestValidateRootsWindowsCaseInsensitive(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("windows-only case rules")
	}
	home := t.TempDir()
	if err := ValidateRoots([]string{strings.ToUpper(home)}, []string{home}); err == nil {
		t.Fatal("upper-case root equal to protected = nil, want refusal")
	}
}
