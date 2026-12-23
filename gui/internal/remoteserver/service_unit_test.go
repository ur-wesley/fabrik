package remoteserver

import (
	"os"
	posixpath "path"
	"path/filepath"
	"strings"
	"testing"
)

const testExe = `C:\Program Files\Fabrik\fabrik-server.exe`

func TestServiceUnitLinux(t *testing.T) {
	exe := "/opt/fabrik/fabrik-server"
	path, content, err := ServiceUnit("linux", exe, []string{"start"})
	if err != nil {
		t.Fatal(err)
	}
	home, _ := os.UserHomeDir()
	if want := filepath.Join(home, ".config", "systemd", "user", "fabrik-server.service"); path != want {
		t.Fatalf("path = %q, want %q", path, want)
	}
	for _, want := range []string{
		exe,
		" start",
		"Restart=on-failure",
		"ExecStart=",
		`Environment="PATH=%h/.t3/bin:%h/.fabrik/tools/t3/bin:%h/.fabrik/bin:%h/.local/bin:/opt/fabrik/tools/bin:/opt/fabrik/providers/bin:/usr/local/bin:/usr/bin:/bin"`,
	} {
		if !strings.Contains(content, want) {
			t.Fatalf("unit missing %q:\n%s", want, content)
		}
	}
}

func TestServiceUnitDarwin(t *testing.T) {
	exe := "/Applications/Fabrik/fabrik-server"
	path, content, err := ServiceUnit("darwin", exe, []string{"start"})
	if err != nil {
		t.Fatal(err)
	}
	home, _ := os.UserHomeDir()
	if want := filepath.Join(home, "Library", "LaunchAgents", "io.w4y.fabrik.server.plist"); path != want {
		t.Fatalf("path = %q, want %q", path, want)
	}
	h := filepath.ToSlash(home)
	wantPath := strings.Join([]string{
		posixpath.Join(h, ".t3/bin"),
		posixpath.Join(h, ".fabrik/tools/t3/bin"),
		posixpath.Join(h, ".fabrik/bin"),
		posixpath.Join(h, ".local/bin"),
		"/opt/homebrew/bin",
		"/usr/local/bin",
		"/usr/bin",
		"/bin",
	}, ":")
	for _, want := range []string{
		exe,
		"<string>start</string>",
		"io.w4y.fabrik.server",
		"<key>EnvironmentVariables</key>",
		"<key>PATH</key>",
		"<string>" + xmlText(wantPath) + "</string>",
		"<key>RunAtLoad</key>",
		"<key>KeepAlive</key>",
	} {
		if !strings.Contains(content, want) {
			t.Fatalf("plist missing %q:\n%s", want, content)
		}
	}
}

func TestServiceUnitWindows(t *testing.T) {
	path, content, err := ServiceUnit("windows", testExe, []string{"start"})
	if err != nil {
		t.Fatal(err)
	}
	if path != "" {
		t.Fatalf("windows path = %q, want empty", path)
	}
	for _, want := range []string{"schtasks /Create", "/TN FabrikServer", "/SC ONLOGON", testExe, "start"} {
		if !strings.Contains(content, want) {
			t.Fatalf("schtasks line missing %q: %s", want, content)
		}
	}
}

func TestServiceUnitUnsupportedOS(t *testing.T) {
	if _, _, err := ServiceUnit("plan9", "/x", []string{"start"}); err == nil {
		t.Fatal("expected error for unsupported OS")
	}
}

func TestServiceCommands(t *testing.T) {
	cases := map[string][]string{
		"linux":   {"systemctl --user daemon-reload", "systemctl --user enable --now fabrik-server"},
		"darwin":  {"launchctl load -w"},
		"windows": {"schtasks /Create"},
	}
	for goos, wants := range cases {
		cmds, err := ServiceInstallCommands(goos, testExe, "/p/unit")
		if err != nil {
			t.Fatalf("%s: %v", goos, err)
		}
		joined := make([]string, 0, len(cmds))
		for _, c := range cmds {
			joined = append(joined, strings.Join(c, " "))
		}
		all := strings.Join(joined, "\n")
		for _, w := range wants {
			if !strings.Contains(all, w) {
				t.Fatalf("%s install commands missing %q:\n%s", goos, w, all)
			}
		}
	}
}

func TestServiceUninstallCommands(t *testing.T) {
	cases := map[string]string{
		"linux":   "systemctl --user disable --now fabrik-server",
		"darwin":  "launchctl unload -w /p/plist",
		"windows": "schtasks /Delete /TN FabrikServer /F",
	}
	for goos, want := range cases {
		cmds, err := ServiceUninstallCommands(goos, "/p/plist")
		if err != nil {
			t.Fatalf("%s: %v", goos, err)
		}
		found := false
		for _, c := range cmds {
			if strings.Join(c, " ") == want {
				found = true
			}
		}
		if !found {
			t.Fatalf("%s uninstall commands missing %q: %v", goos, want, cmds)
		}
	}
}

func TestServiceUnitLinuxEscapesSystemdSpecifiers(t *testing.T) {
	exe := "/opt/a%b$c/fabrik-server"
	_, content, err := ServiceUnit("linux", exe, []string{"start"})
	if err != nil {
		t.Fatal(err)
	}
	want := `ExecStart="/opt/a%%b$$c/fabrik-server" start`
	if !strings.Contains(content, want) {
		t.Fatalf("unit missing escaped ExecStart %q:\n%s", want, content)
	}
}

func TestServiceUnitWindowsDisplayMatchesArgv(t *testing.T) {
	_, content, err := ServiceUnit("windows", testExe, []string{"start"})
	if err != nil {
		t.Fatal(err)
	}
	want := windowsCommandLine(schtasksCreateArgs(testExe, []string{"start"}))
	if content != want {
		t.Fatalf("display content = %s\nwant %s", content, want)
	}
	wantTR := `/TR "\"C:\Program Files\Fabrik\fabrik-server.exe\" start"`
	if !strings.Contains(content, wantTR) {
		t.Fatalf("content missing %s: %s", wantTR, content)
	}
}

func TestServicePreInstallCommands(t *testing.T) {
	cmds, err := ServicePreInstallCommands("darwin", "/p/plist")
	if err != nil {
		t.Fatal(err)
	}
	if len(cmds) != 1 || strings.Join(cmds[0], " ") != "launchctl unload -w /p/plist" {
		t.Fatalf("darwin pre-install = %v", cmds)
	}
	for _, goos := range []string{"linux", "windows"} {
		cmds, err := ServicePreInstallCommands(goos, "")
		if err != nil || len(cmds) != 0 {
			t.Fatalf("%s pre-install = %v, %v; want none", goos, cmds, err)
		}
	}
}

// TestSystemdQuoteEscapesBackslash: inside a quoted ExecStart word a backslash starts a C escape, so a literal
// backslash has to be doubled. Leaving it single makes systemd read "\P" as an unknown escape and rejects the
// unit.
func TestSystemdQuoteEscapesBackslash(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"plain", "/opt/fabrik/fabrik-server", `"/opt/fabrik/fabrik-server"`},
		{"backslash", `C:\Fabrik\fabrik-server.exe`, `"C:\\Fabrik\\fabrik-server.exe"`},
		{"quote", `a"b`, `"a\"b"`},
		{"backslash then quote", `a\"b`, `"a\\\"b"`},
		{"percent and dollar", `/opt/a%b$c`, `"/opt/a%%b$$c"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := systemdQuote(tc.in); got != tc.want {
				t.Fatalf("systemdQuote(%q) = %s, want %s", tc.in, got, tc.want)
			}
		})
	}
}

// TestServiceUnitLinuxEscapesBackslashInArgs: an argument that carries a Windows path must survive the unit file,
// which is what a remote server started with a --root or --dir value can hit.
func TestServiceUnitLinuxEscapesBackslashInArgs(t *testing.T) {
	_, content, err := ServiceUnit("linux", "/opt/fabrik/fabrik-server", []string{"--root", `C:\shared`})
	if err != nil {
		t.Fatal(err)
	}
	want := `ExecStart="/opt/fabrik/fabrik-server" --root "C:\\shared"`
	if !strings.Contains(content, want) {
		t.Fatalf("unit missing %q:\n%s", want, content)
	}
}

func TestLaunchdPlistEscapesHomeInPath(t *testing.T) {
	content := launchdPlist("/Users/alice&bob", "/Applications/Fabrik/fabrik-server", []string{"start"})
	want := "<string>/Users/alice&amp;bob/.t3/bin:/Users/alice&amp;bob/.fabrik/tools/t3/bin:"
	if !strings.Contains(content, want) {
		t.Fatalf("plist missing XML-escaped PATH %q:\n%s", want, content)
	}
}
