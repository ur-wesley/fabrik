package remoteserver

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func TestLoadConfigMissingReturnsDefaults(t *testing.T) {
	cfg, err := LoadConfig(t.TempDir())
	if err != nil {
		t.Fatalf("LoadConfig on missing file: %v", err)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatalf("UserHomeDir: %v", err)
	}
	want := []string{filepath.Join(home, "fabrik-projects")}
	if !reflect.DeepEqual(cfg.Roots, want) {
		t.Fatalf("default roots = %v, want %v", cfg.Roots, want)
	}
	if !cfg.Terminal {
		t.Fatal("terminal should default to true")
	}
	if cfg.Addr != "" || cfg.ShareEnabled {
		t.Fatalf("unexpected defaults: addr=%q share=%v", cfg.Addr, cfg.ShareEnabled)
	}
}

func TestSaveLoadConfigRoundTrip(t *testing.T) {
	dir := t.TempDir()
	in := Config{
		Addr:         "100.64.1.2:7420",
		Roots:        []string{filepath.Join(dir, "a"), filepath.Join(dir, "b")},
		Terminal:     false,
		ShareEnabled: true,
	}
	if err := SaveConfig(dir, in); err != nil {
		t.Fatalf("SaveConfig: %v", err)
	}
	out, err := LoadConfig(dir)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if !reflect.DeepEqual(in, out) {
		t.Fatalf("round trip mismatch:\n got %+v\nwant %+v", out, in)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(filepath.Join(dir, "config.yaml"))
		if err != nil {
			t.Fatal(err)
		}
		if perm := info.Mode().Perm(); perm != 0o600 {
			t.Fatalf("config.yaml perm = %o, want 600", perm)
		}
	}
}

func TestSaveConfigUsesDocumentedYAMLKeys(t *testing.T) {
	dir := t.TempDir()
	cfg := Config{Addr: "127.0.0.1:7420", Roots: []string{dir}, Terminal: false, ShareEnabled: true}
	if err := SaveConfig(dir, cfg); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	for _, key := range []string{"addr:", "roots:", "terminal: false", "share_enabled: true"} {
		if !strings.Contains(text, key) {
			t.Fatalf("config.yaml missing %q:\n%s", key, text)
		}
	}
}

func TestLoadConfigKeepsDefaultsForMissingKeys(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte("addr: 127.0.0.1:7420\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadConfig(dir)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if cfg.Addr != "127.0.0.1:7420" {
		t.Fatalf("addr = %q", cfg.Addr)
	}
	if !cfg.Terminal {
		t.Fatal("missing terminal key must keep default true")
	}
	if len(cfg.Roots) == 0 {
		t.Fatal("missing roots key must keep default roots")
	}
}

func TestLoadConfigRejectsInvalidYAML(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte("addr: [unclosed\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadConfig(dir); err == nil {
		t.Fatal("expected error for invalid YAML")
	}
}

func TestPortForwardEnabledDefaultsOn(t *testing.T) {
	if !(Config{}).PortForwardEnabled() {
		t.Fatal("nil PortForward must default on")
	}
	on := true
	if !(Config{PortForward: &on}).PortForwardEnabled() {
		t.Fatal("PortForward true must be enabled")
	}
	off := false
	if (Config{PortForward: &off}).PortForwardEnabled() {
		t.Fatal("PortForward false must be disabled")
	}
}

func TestSaveLoadConfigWithAdvertiseAndPortForward(t *testing.T) {
	dir := t.TempDir()
	off := false
	in := Config{
		Addr:          "127.0.0.1:7420",
		AdvertiseAddr: "100.64.1.2",
		Roots:         []string{filepath.Join(dir, "a")},
		Terminal:      true,
		PortForward:   &off,
	}
	if err := SaveConfig(dir, in); err != nil {
		t.Fatalf("SaveConfig: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"advertise_addr: 100.64.1.2", "port_forward: false"} {
		if !strings.Contains(string(raw), key) {
			t.Fatalf("config.yaml missing %q:\n%s", key, raw)
		}
	}
	out, err := LoadConfig(dir)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if !reflect.DeepEqual(in, out) {
		t.Fatalf("round trip mismatch:\n got %+v\nwant %+v", out, in)
	}
}

func TestResolveListenAddrBareHost(t *testing.T) {
	cases := []struct {
		in, host, port string
		persist        bool
	}{
		{"10.0.0.5", "10.0.0.5", "0", true},
		{"fd7a::1", "fd7a::1", "0", true},
		{"[fd7a::1]", "fd7a::1", "0", true},
		{"10.0.0.5:7420", "10.0.0.5", "7420", false},
		{"[fd7a::1]:7420", "fd7a::1", "7420", false},
	}
	for _, c := range cases {
		host, port, persist, err := ResolveListenAddr(c.in)
		if err != nil {
			t.Fatalf("ResolveListenAddr(%q): %v", c.in, err)
		}
		if host != c.host || port != c.port || persist != c.persist {
			t.Fatalf("ResolveListenAddr(%q) = (%q, %q, %v), want (%q, %q, %v)",
				c.in, host, port, persist, c.host, c.port, c.persist)
		}
	}
	if _, _, _, err := ResolveListenAddr(""); err == nil {
		t.Fatal("empty address must be an error")
	}
}

func TestResolveListenAddrRejectsHalfBrackets(t *testing.T) {
	for _, bad := range []string{"[fd7a::1", "fd7a::1]", "[fd7a::1]]"} {
		if _, _, _, err := ResolveListenAddr(bad); err == nil {
			t.Fatalf("ResolveListenAddr(%q) should fail", bad)
		}
	}
}

func TestKeepSavedPort(t *testing.T) {
	cases := []struct{ saved, requested, want string }{
		{"10.0.0.5:7420", "10.0.0.5", "10.0.0.5:7420"},      // same host reuses the saved port
		{"10.0.0.5:7420", "10.0.0.9", "10.0.0.9"},           // different host: random, stays bare
		{"10.0.0.5", "10.0.0.5", "10.0.0.5"},                // nothing saved yet
		{"", "10.0.0.5", "10.0.0.5"},                        // empty saved address
		{"10.0.0.5:7420", "10.0.0.5:9000", "10.0.0.5:9000"}, // explicit port is never replaced
		{"[fd7a::1]:7420", "fd7a::1", "[fd7a::1]:7420"},     // IPv6 same host
	}
	for _, c := range cases {
		if got := KeepSavedPort(c.saved, c.requested); got != c.want {
			t.Fatalf("KeepSavedPort(%q, %q) = %q, want %q", c.saved, c.requested, got, c.want)
		}
	}
}
