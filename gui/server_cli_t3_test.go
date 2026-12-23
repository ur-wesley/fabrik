//go:build headless

package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/ur-wesley/fabrik/gui/internal/remoteserver"
	"github.com/ur-wesley/fabrik/gui/internal/t3engine"
)

func isolateT3CLIEnv(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("PATH", t.TempDir())
	t.Setenv("FABRIK_T3_BIN", "")
	t.Setenv("FABRIK_T3_BASE_DIR", "")
	t.Setenv("T3_BASE_DIR", "")
	return home
}

func TestServerCLIT3StatusNotInstalledAndInstalled(t *testing.T) {
	setupServerCLI(t)
	home := isolateT3CLIEnv(t)

	out, errOut := captureCLI(t)
	if code := runServerCLI([]string{"t3", "status"}); code != 0 {
		t.Fatalf("t3 status exit = %d, stderr = %s", code, errOut.String())
	}
	got := out.String()
	for _, want := range []string{"Installed:   false", "State:       not_installed", "fabrik-server t3 install"} {
		if !strings.Contains(got, want) {
			t.Fatalf("t3 status (missing) missing %q:\n%s", want, got)
		}
	}

	// Install a fake t3 binary outside PATH (in ~/.t3/bin) and check JSON + live runtime probe.
	t3Dir := filepath.Join(home, ".t3", "bin")
	if err := os.MkdirAll(t3Dir, 0o755); err != nil {
		t.Fatal(err)
	}
	t3Bin := filepath.Join(t3Dir, "t3")
	if err := os.WriteFile(t3Bin, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	baseDir := filepath.Join(home, ".t3")
	t.Setenv("FABRIK_T3_BASE_DIR", baseDir)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/.well-known/t3/environment" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"serverVersion":                "0.9.9-test",
			"orchestrationProtocolVersion": t3engine.OrchestrationProtocolVersion,
		})
	}))
	defer srv.Close()

	rtDir := filepath.Join(baseDir, "userdata")
	if err := os.MkdirAll(rtDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rtDir, "server-runtime.json"),
		[]byte(`{"origin":"`+srv.URL+`","serverVersion":"0.9.9-test"}`), 0o600); err != nil {
		t.Fatal(err)
	}

	out, errOut = captureCLI(t)
	if code := runServerCLI([]string{"t3", "status", "--json"}); code != 0 {
		t.Fatalf("t3 status --json exit = %d, stderr = %s", code, errOut.String())
	}
	var snap t3CLIStatus
	if err := json.Unmarshal(out.Bytes(), &snap); err != nil {
		t.Fatalf("decode t3 status --json: %v\n%s", err, out.String())
	}
	if !snap.Installed || snap.State != "running" || !snap.Attached {
		t.Fatalf("t3 status --json = %+v, want installed+running+attached", snap)
	}
	if snap.BinaryPath != t3Bin || snap.Origin != srv.URL || snap.Version != "0.9.9-test" {
		t.Fatalf("t3 status --json = %+v, want binary=%q origin=%q version=0.9.9-test", snap, t3Bin, srv.URL)
	}
}

func TestServerCLIT3Install(t *testing.T) {
	setupServerCLI(t)
	prev := installT3Engine
	t.Cleanup(func() { installT3Engine = prev })

	installT3Engine = func(context.Context) (t3engine.InstallResult, error) {
		return t3engine.InstallResult{
			Installed:  true,
			Updated:    false,
			BinaryPath: "/home/fabrik/.t3/bin/t3",
			Version:    "1.2.3",
		}, nil
	}
	out, errOut := captureCLI(t)
	if code := runServerCLI([]string{"t3", "install"}); code != 0 {
		t.Fatalf("t3 install exit = %d, stderr = %s", code, errOut.String())
	}
	if !strings.Contains(out.String(), "t3: installed /home/fabrik/.t3/bin/t3 (version 1.2.3)") {
		t.Fatalf("t3 install output = %q", out.String())
	}

	installT3Engine = func(context.Context) (t3engine.InstallResult, error) {
		return t3engine.InstallResult{}, errors.New("network unreachable")
	}
	_, errOut = captureCLI(t)
	if code := runServerCLI([]string{"t3", "install"}); code != 1 {
		t.Fatalf("failing t3 install exit = %d, want 1", code)
	}
	if !strings.Contains(errOut.String(), "network unreachable") {
		t.Fatalf("failing t3 install stderr = %q", errOut.String())
	}
}

func TestServerCLIDoctorT3Section(t *testing.T) {
	dir := setupServerCLI(t)
	home := isolateT3CLIEnv(t)
	if err := remoteserver.SaveConfig(dir, remoteserver.Config{Addr: "127.0.0.1:7420", Roots: []string{t.TempDir()}}); err != nil {
		t.Fatal(err)
	}

	// Seed ~/.cursor/mcp.json with fabrik wired and ~/.claude.json without fabrik.
	if err := os.MkdirAll(filepath.Join(home, ".cursor"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".cursor", "mcp.json"),
		[]byte(`{"mcpServers":{"fabrik":{"command":"fabrik","args":["mcp"]}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".claude.json"),
		[]byte(`{"mcpServers":{}}`), 0o644); err != nil {
		t.Fatal(err)
	}

	out, errOut := captureCLI(t)
	if code := runServerCLI([]string{"doctor"}); code != 0 {
		t.Fatalf("doctor exit = %d, stderr = %s", code, errOut.String())
	}
	got := out.String()
	for _, want := range []string{
		"T3 Code engine:",
		"not found (run fabrik-server t3 install)",
		"State:       not_installed",
		"Fabrik MCP:",
		"cursor_user:",
		"wired",
		"claude_user:",
		"not wired",
		"opencode_user:",
		"missing",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("doctor output missing %q:\n%s", want, got)
		}
	}
}

func TestServerCLIStartHintsWhenT3Missing(t *testing.T) {
	setupServerCLI(t)
	isolateT3CLIEnv(t)
	_, errOut := captureCLI(t)
	port := freeTCPPort(t)
	if code := runStartForTest(t, "--addr", "127.0.0.1:"+strconv.Itoa(port), "--root", t.TempDir()); code != 0 {
		t.Fatalf("start exit = %d, stderr = %s", code, errOut.String())
	}
	if !strings.Contains(errOut.String(), "fabrik-server t3 install") {
		t.Fatalf("start stderr missing t3 install hint:\n%s", errOut.String())
	}
}
