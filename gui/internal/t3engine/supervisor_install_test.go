package t3engine

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestEnrichedProcessEnv(t *testing.T) {
	sep := string(os.PathListSeparator)

	t.Run("preserves non-PATH vars and appends missing standard dirs", func(t *testing.T) {
		var base []string
		var expectedAdded []string
		var existingPath string

		if runtime.GOOS == "windows" {
			localApp := `C:\TestUsers\alice\AppData\Local`
			profile := `C:\TestUsers\alice`
			existingPath = `C:\Windows\System32` + sep + `C:\Tools`
			base = []string{
				"FOO=bar",
				"LOCALAPPDATA=" + localApp,
				"USERPROFILE=" + profile,
				"Path=" + existingPath,
				"BAZ=qux=1",
			}
			expectedAdded = []string{
				filepath.Join(localApp, "Programs", "t3code"),
				filepath.Join(profile, ".fabrik", "tools", "t3", "bin"),
				filepath.Join(profile, ".t3", "bin"),
				filepath.Join(profile, ".fabrik", "bin"),
			}
		} else {
			home := "/home/alice"
			existingPath = "/usr/bin:/bin"
			base = []string{
				"FOO=bar",
				"HOME=" + home,
				"PATH=" + existingPath,
				"BAZ=qux=1",
			}
			expectedAdded = []string{
				filepath.Join(home, ".t3", "bin"),
				filepath.Join(home, ".fabrik", "tools", "t3", "bin"),
				filepath.Join(home, ".fabrik", "bin"),
				filepath.Join(home, ".local", "bin"),
				"/opt/fabrik/tools/bin",
				"/opt/fabrik/providers/bin",
			}
		}

		orig := append([]string(nil), base...)
		got := EnrichedProcessEnv(base)

		// Input slice must not be mutated.
		for i := range orig {
			if base[i] != orig[i] {
				t.Fatalf("input slice mutated at %d: got %q, want %q", i, base[i], orig[i])
			}
		}

		// Non-PATH entries preserved in order.
		if got[0] != "FOO=bar" || got[len(got)-1] != "BAZ=qux=1" {
			t.Fatalf("non-PATH entries not preserved: %v", got)
		}

		wantPath := existingPath + sep + strings.Join(expectedAdded, sep)
		gotPath, ok := lookupEnvEntry(got, "PATH", runtime.GOOS == "windows")
		if !ok {
			t.Fatalf("PATH entry missing from %v", got)
		}
		if gotPath != wantPath {
			t.Fatalf("PATH = %q, want %q", gotPath, wantPath)
		}
		if runtime.GOOS == "windows" && !strings.HasPrefix(got[3], "Path=") {
			t.Fatalf("expected original Path= casing to be preserved, got %q", got[3])
		}
	})

	t.Run("deduplicates already-present dirs", func(t *testing.T) {
		var base []string
		var wantParts []string

		if runtime.GOOS == "windows" {
			localApp := `C:\TestUsers\alice\AppData\Local`
			profile := `C:\TestUsers\alice`
			dupLocal := `c:\testusers\alice\appdata\local\programs\t3code`
			dupT3 := `C:\TESTUSERS\ALICE\.T3\BIN\`
			existing := `C:\Windows\System32` + sep + dupLocal + sep + dupT3
			base = []string{
				"LOCALAPPDATA=" + localApp,
				"USERPROFILE=" + profile,
				"PATH=" + existing,
			}
			wantParts = []string{
				`C:\Windows\System32`,
				dupLocal,
				dupT3,
				filepath.Join(profile, ".fabrik", "tools", "t3", "bin"),
				filepath.Join(profile, ".fabrik", "bin"),
			}
		} else {
			home := "/home/alice"
			dupT3 := filepath.Join(home, ".t3", "bin") + "/"
			dupOpt := "/opt/fabrik/tools/bin"
			existing := "/usr/bin" + sep + dupT3 + sep + dupOpt
			base = []string{
				"HOME=" + home,
				"PATH=" + existing,
			}
			wantParts = []string{
				"/usr/bin",
				dupT3,
				dupOpt,
				filepath.Join(home, ".fabrik", "tools", "t3", "bin"),
				filepath.Join(home, ".fabrik", "bin"),
				filepath.Join(home, ".local", "bin"),
				"/opt/fabrik/providers/bin",
			}
		}

		got := EnrichedProcessEnv(base)
		gotPath, ok := lookupEnvEntry(got, "PATH", runtime.GOOS == "windows")
		if !ok {
			t.Fatalf("PATH entry missing from %v", got)
		}
		wantPath := strings.Join(wantParts, sep)
		if gotPath != wantPath {
			t.Fatalf("deduplicated PATH = %q, want %q", gotPath, wantPath)
		}
	})

	t.Run("handles empty base with no PATH", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Setenv("LOCALAPPDATA", `C:\EmptyTest\AppData\Local`)
			t.Setenv("USERPROFILE", `C:\EmptyTest`)
		} else {
			t.Setenv("HOME", "/tmp/empty-test-home")
		}

		got := EnrichedProcessEnv(nil)
		gotPath, ok := lookupEnvEntry(got, "PATH", runtime.GOOS == "windows")
		if !ok {
			t.Fatalf("expected PATH entry to be added for nil base, got %v", got)
		}
		if gotPath == "" {
			t.Fatal("expected non-empty PATH for nil base")
		}
		parts := filepath.SplitList(gotPath)
		if len(parts) == 0 {
			t.Fatalf("expected at least one standard dir in PATH, got %q", gotPath)
		}

		if runtime.GOOS == "windows" {
			emptyDirs := EnrichedProcessEnv([]string{"LOCALAPPDATA=", "USERPROFILE="})
			p, ok := lookupEnvEntry(emptyDirs, "PATH", true)
			if !ok {
				t.Fatalf("expected PATH entry even when base dirs empty, got %v", emptyDirs)
			}
			if p != "" {
				t.Fatalf("expected empty PATH when Windows base dirs are explicitly empty, got %q", p)
			}
		}
	})
}

func TestDiscoverBinary(t *testing.T) {
	t.Run("resolves explicit usable file path", func(t *testing.T) {
		dir := t.TempDir()
		name := "t3"
		if runtime.GOOS == "windows" {
			name = "t3.exe"
		}
		bin := filepath.Join(dir, name)
		if err := os.WriteFile(bin, []byte("fake"), 0o755); err != nil {
			t.Fatalf("write fake binary: %v", err)
		}
		if got := DiscoverBinary(bin); got != bin {
			t.Fatalf("DiscoverBinary(%q) = %q, want %q", bin, got, bin)
		}
	})

	t.Run("returns empty when nothing matches", func(t *testing.T) {
		empty := t.TempDir()
		t.Setenv("FABRIK_T3_BIN", "")
		t.Setenv("HOME", empty)
		t.Setenv("USERPROFILE", empty)
		t.Setenv("PATH", empty)

		if runtime.GOOS != "windows" {
			if _, err := os.Stat("/opt/fabrik/tools/bin/t3"); err == nil {
				t.Skip("/opt/fabrik/tools/bin/t3 exists on host")
			}
		}

		if got := DiscoverBinary(""); got != "" {
			t.Fatalf("DiscoverBinary(\"\") = %q, want \"\"", got)
		}
		if got := DiscoverBinary("   "); got != "" {
			t.Fatalf("DiscoverBinary(\"   \") = %q, want \"\"", got)
		}
	})
}
