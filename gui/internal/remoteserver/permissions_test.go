package remoteserver

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func capsString(caps []Capability) string {
	parts := make([]string, len(caps))
	for i, c := range caps {
		parts[i] = string(c)
	}
	return strings.Join(parts, ",")
}

func TestPresetPermissions(t *testing.T) {
	full, err := PresetPermissions("full")
	if err != nil {
		t.Fatalf("full: %v", err)
	}
	if len(full.Caps) != 8 || !full.AllProjects || full.Preset != "full" {
		t.Fatalf("full = %+v, want 8 caps, AllProjects, preset full", full)
	}
	for _, c := range AllCapabilities {
		if !full.Has(c) {
			t.Errorf("full missing %s", c)
		}
	}

	work, err := PresetPermissions("work")
	if err != nil {
		t.Fatalf("work: %v", err)
	}
	want := "view,chat,run,edit,git_write,add_projects"
	if got := capsString(work.Caps); got != want || !work.AllProjects {
		t.Fatalf("work caps = %s (AllProjects=%v), want %s with AllProjects", got, work.AllProjects, want)
	}

	view, err := PresetPermissions("view")
	if err != nil {
		t.Fatalf("view: %v", err)
	}
	if got := capsString(view.Caps); got != "view" {
		t.Fatalf("view caps = %s, want view", got)
	}

	if _, err := PresetPermissions("root"); err == nil {
		t.Fatal("unknown preset: want error")
	}
}

func TestNormalizeAddsViewAndDetectsPreset(t *testing.T) {
	got, err := Permissions{AllProjects: true, Caps: []Capability{CapChat}}.Normalize()
	if err != nil {
		t.Fatalf("Normalize: %v", err)
	}
	if s := capsString(got.Caps); s != "view,chat" {
		t.Fatalf("caps = %s, want view,chat", s)
	}
	if got.Preset != "custom" {
		t.Fatalf("preset = %q, want custom", got.Preset)
	}

	work, _ := PresetPermissions("work")
	again, err := Permissions{AllProjects: true, Caps: []Capability{CapAddProjects, CapEdit, CapGitWrite, CapRun, CapChat}}.Normalize()
	if err != nil {
		t.Fatalf("Normalize: %v", err)
	}
	if again.Preset != "work" || !reflect.DeepEqual(again.Caps, work.Caps) {
		t.Fatalf("normalized = %+v, want work preset with caps %v", again, work.Caps)
	}
}

func TestNormalizeRejects(t *testing.T) {
	if _, err := (Permissions{AllProjects: true, Caps: []Capability{"root"}}).Normalize(); err == nil {
		t.Error("unknown cap: want error")
	}
	if _, err := (Permissions{Projects: []string{"relative/repo"}}).Normalize(); err == nil {
		t.Error("relative project path: want error")
	}
}

func TestAllowsRepo(t *testing.T) {
	base := filepath.Join(t.TempDir(), "p", "a")
	p := Permissions{Projects: []string{base}}
	norm, err := p.Normalize()
	if err != nil {
		t.Fatalf("Normalize: %v", err)
	}

	if !norm.AllowsRepo(base) {
		t.Error("equal path: want allowed")
	}
	if !norm.AllowsRepo(filepath.Join(base, "sub")) {
		t.Error("child path: want allowed")
	}
	if norm.AllowsRepo(base + "b") {
		t.Error("sibling sharing a name prefix: want denied")
	}
	if norm.AllowsRepo(filepath.Dir(base)) {
		t.Error("parent path: want denied")
	}
	if runtime.GOOS == "windows" {
		upper := strings.ToUpper(base)
		if !norm.AllowsRepo(upper) {
			t.Errorf("case-variant %s: want allowed on Windows", upper)
		}
		if !norm.AllowsRepo(strings.ToUpper(filepath.Join(base, "sub"))) {
			t.Error("case-variant child: want allowed on Windows")
		}
	}
	if !(Permissions{AllProjects: true}).AllowsRepo(base) {
		t.Error("AllProjects: want any repo allowed")
	}
}

func TestNormalizeClearsProjectsWhenAllProjects(t *testing.T) {
	got, err := Permissions{AllProjects: true, Projects: []string{filepath.Join(t.TempDir(), "a")}}.Normalize()
	if err != nil {
		t.Fatalf("Normalize: %v", err)
	}
	if got.Projects != nil {
		t.Fatalf("Projects = %v, want nil when AllProjects is set", got.Projects)
	}
	if got.Preset != "view" {
		t.Fatalf("preset = %q, want view (only view cap, all projects)", got.Preset)
	}
}

func TestDefaultPairPermissionsIsWorkPreset(t *testing.T) {
	got := defaultPairPermissions()
	if got.Preset != "work" || capsString(got.Caps) != "view,chat,run,edit,git_write,add_projects" {
		t.Fatalf("default pair permissions = %+v, want the work preset", got)
	}
}

func TestRootsContainMatchesPathGuardWithoutCreating(t *testing.T) {
	root := t.TempDir()
	inside := filepath.Join(root, "repo")
	if err := os.MkdirAll(inside, 0o700); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(root, "not-yet")
	outside := t.TempDir()

	if !RootsContain([]string{root}, inside) {
		t.Fatal("a folder inside a root should be contained")
	}
	if RootsContain([]string{root}, outside) {
		t.Fatal("a folder outside every root must not be contained")
	}
	if RootsContain([]string{root}, root+string(filepath.Separator)+".."+string(filepath.Separator)+"x") {
		t.Fatal("a path with dot-dot elements must not be contained")
	}
	if RootsContain(nil, inside) {
		t.Fatal("no roots contain nothing")
	}
	if RootsContain([]string{missing}, filepath.Join(missing, "x")) {
		t.Fatal("a root that does not exist contains nothing")
	}
	if _, err := os.Stat(missing); !os.IsNotExist(err) {
		t.Fatalf("RootsContain must not create the missing root (stat err = %v)", err)
	}
}
