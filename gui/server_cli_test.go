//go:build headless

package main

import (
	"bytes"
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/gui/internal/remoteserver"
)

// captureCLI redirects CLI output to buffers for the duration of the test.
func captureCLI(t *testing.T) (out, errOut *bytes.Buffer) {
	t.Helper()
	out, errOut = &bytes.Buffer{}, &bytes.Buffer{}
	prevOut, prevErr := cliOut, cliErr
	cliOut, cliErr = out, errOut
	t.Cleanup(func() { cliOut, cliErr = prevOut, prevErr })
	return out, errOut
}

// setupServerCLI isolates engine state in a temp dir and returns the server dir.
func setupServerCLI(t *testing.T) string {
	t.Helper()
	isolateEngineState(t)
	dir, err := serverDir()
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestServerCLIPairWithoutServer(t *testing.T) {
	dir := setupServerCLI(t)
	if err := remoteserver.SaveConfig(dir, remoteserver.Config{
		Addr:  "127.0.0.1:7420",
		Roots: []string{t.TempDir()},
	}); err != nil {
		t.Fatal(err)
	}
	out, errOut := captureCLI(t)

	if code := runServerCLI([]string{"pair"}); code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errOut.String())
	}
	got := out.String()
	for _, want := range []string{"fabrik://pair?", "fbk-", "wss://127.0.0.1:7420", "Fingerprint:"} {
		if !strings.Contains(got, want) {
			t.Fatalf("pair output missing %q:\n%s", want, got)
		}
	}
	if !strings.Contains(errOut.String(), "not running") {
		t.Fatalf("pair should warn on stderr that the server is not running:\n%s", errOut.String())
	}
}

func TestServerCLIPairWithoutAddrFails(t *testing.T) {
	dir := setupServerCLI(t)
	if err := remoteserver.SaveConfig(dir, remoteserver.Config{Roots: []string{t.TempDir()}}); err != nil {
		t.Fatal(err)
	}
	_, errOut := captureCLI(t)

	if code := runServerCLI([]string{"pair"}); code != 1 {
		t.Fatalf("exit = %d, want 1", code)
	}
	if !strings.Contains(errOut.String(), "no address configured") {
		t.Fatalf("stderr = %q", errOut.String())
	}
}

func TestServerCLIStartRejectsPublicAddr(t *testing.T) {
	setupServerCLI(t)
	_, errOut := captureCLI(t)

	if code := runServerCLI([]string{"start", "--addr", "0.0.0.0:7420"}); code != 1 {
		t.Fatalf("exit = %d, want 1", code)
	}
	if !strings.Contains(errOut.String(), "allowed networks") {
		t.Fatalf("stderr should name the allowed networks:\n%s", errOut.String())
	}
}

func TestServerCLIStartRunsUntilContextDone(t *testing.T) {
	setupServerCLI(t)
	out, errOut := captureCLI(t)
	prevWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(prevWD) })

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	root := t.TempDir()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	code := runStart(ctx, []string{"--addr", "127.0.0.1:" + strconv.Itoa(port), "--root", root})
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errOut.String())
	}
	got := out.String()
	if !strings.Contains(got, "Fabrik server listening on wss://127.0.0.1:") {
		t.Fatalf("start output missing URL:\n%s", got)
	}
	if !strings.Contains(got, "Fingerprint:") {
		t.Fatalf("start output missing fingerprint:\n%s", got)
	}
	wd, _ := os.Getwd()
	if !sameDir(wd, root) {
		t.Fatalf("working dir = %q, want root %q", wd, root)
	}
}

func TestServerCLIDevicesListEmpty(t *testing.T) {
	setupServerCLI(t)
	out, _ := captureCLI(t)

	if code := runServerCLI([]string{"devices", "list"}); code != 0 {
		t.Fatalf("exit = %d", code)
	}
	if !strings.Contains(out.String(), "no paired devices") {
		t.Fatalf("output = %q", out.String())
	}
}

func TestServerCLIDevicesRevokeUnknown(t *testing.T) {
	setupServerCLI(t)
	_, errOut := captureCLI(t)

	if code := runServerCLI([]string{"devices", "revoke", "nope"}); code != 1 {
		t.Fatalf("exit = %d, want 1", code)
	}
	if !strings.Contains(errOut.String(), "unknown device") {
		t.Fatalf("stderr = %q", errOut.String())
	}
}

func TestServerCLIStatusNotRunning(t *testing.T) {
	dir := setupServerCLI(t)
	if err := remoteserver.SaveConfig(dir, remoteserver.Config{Addr: "127.0.0.1:7420", Roots: []string{t.TempDir()}}); err != nil {
		t.Fatal(err)
	}
	out, _ := captureCLI(t)

	if code := runServerCLI([]string{"status"}); code != 0 {
		t.Fatalf("exit = %d", code)
	}
	got := out.String()
	for _, want := range []string{"Fingerprint:", "not running", "Devices:     0"} {
		if !strings.Contains(got, want) {
			t.Fatalf("status missing %q:\n%s", want, got)
		}
	}
}

func TestServerCLIVersion(t *testing.T) {
	out, _ := captureCLI(t)
	if code := runServerCLI([]string{"version"}); code != 0 {
		t.Fatalf("exit = %d", code)
	}
	if strings.TrimSpace(out.String()) != GetAppVersion() {
		t.Fatalf("version output = %q, want %q", out.String(), GetAppVersion())
	}
}

func TestServerCLIUnknownCommandExits2(t *testing.T) {
	_, errOut := captureCLI(t)
	if code := runServerCLI([]string{"bogus"}); code != 2 {
		t.Fatalf("exit = %d, want 2", code)
	}
	if !strings.Contains(errOut.String(), "usage: fabrik-server") {
		t.Fatalf("stderr = %q", errOut.String())
	}
}

func sameDir(a, b string) bool {
	ra, errA := filepath.EvalSymlinks(a)
	rb, errB := filepath.EvalSymlinks(b)
	if errA != nil || errB != nil {
		return filepath.Clean(a) == filepath.Clean(b)
	}
	return strings.EqualFold(filepath.Clean(ra), filepath.Clean(rb))
}

func TestServerCLIStartTerminalFlagsConflict(t *testing.T) {
	setupServerCLI(t)
	_, errOut := captureCLI(t)

	if code := runServerCLI([]string{"start", "--terminal", "--no-terminal"}); code != 2 {
		t.Fatalf("exit = %d, want 2", code)
	}
	if !strings.Contains(errOut.String(), "mutually exclusive") {
		t.Fatalf("stderr = %q", errOut.String())
	}
}

func TestServerCLIStartTerminalFlagOverridesConfig(t *testing.T) {
	dir := setupServerCLI(t)
	if err := remoteserver.SaveConfig(dir, remoteserver.Config{Addr: "127.0.0.1:7420", Terminal: false}); err != nil {
		t.Fatal(err)
	}
	captureCLI(t)
	root := t.TempDir()
	prevWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	// runStart changes cwd into the root; restore it before the temp dir is removed.
	t.Cleanup(func() { _ = os.Chdir(prevWD) })
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if code := runStart(ctx, []string{"--addr", "127.0.0.1:" + strconv.Itoa(port), "--terminal", "--root", root}); code != 0 {
		t.Fatalf("exit = %d", code)
	}
	cfg, err := remoteserver.LoadConfig(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Terminal {
		t.Fatal("--terminal should be saved to config")
	}
}

func TestServerCLIStartMakesRootsAbsolute(t *testing.T) {
	dir := setupServerCLI(t)
	base := t.TempDir()
	t.Chdir(base)
	captureCLI(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if code := runStart(ctx, []string{"--addr", "127.0.0.1:" + strconv.Itoa(port), "--root", "projects"}); code != 0 {
		t.Fatalf("exit = %d", code)
	}
	cfg, err := remoteserver.LoadConfig(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Roots) != 1 || !filepath.IsAbs(cfg.Roots[0]) {
		t.Fatalf("saved roots = %v, want one absolute path", cfg.Roots)
	}
	if !sameDir(cfg.Roots[0], filepath.Join(base, "projects")) {
		t.Fatalf("saved root = %q, want %q", cfg.Roots[0], filepath.Join(base, "projects"))
	}
}

func TestServerCLIStatusDoesNotCreateCert(t *testing.T) {
	dir := setupServerCLI(t)
	if err := remoteserver.SaveConfig(dir, remoteserver.Config{Roots: []string{t.TempDir()}}); err != nil {
		t.Fatal(err)
	}
	out, _ := captureCLI(t)

	if code := runServerCLI([]string{"status"}); code != 0 {
		t.Fatalf("exit = %d", code)
	}
	if !strings.Contains(out.String(), "Fingerprint: (not created yet — run start)") {
		t.Fatalf("status output = %s", out.String())
	}
	if _, err := os.Stat(filepath.Join(dir, "cert.pem")); !os.IsNotExist(err) {
		t.Fatalf("status must not create cert.pem (stat err = %v)", err)
	}
}

func TestServerCLIStartRefusesRootContainingDataDir(t *testing.T) {
	dir := setupServerCLI(t)
	parent := filepath.Dir(filepath.Dir(dir)) // the Fabrik data dir is <parent>/<name>/server
	captureCLI(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if code := runStart(ctx, []string{"--addr", "127.0.0.1:" + strconv.Itoa(port), "--root", parent}); code == 0 {
		t.Fatal("start with a root containing the data dir exited 0, want refusal")
	}
	cfg, err := remoteserver.LoadConfig(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range cfg.Roots {
		if sameDir(r, parent) {
			t.Fatalf("refused root %q was saved", r)
		}
	}
}

// addCLIDevice pairs a device into dir with the work preset, the way a code pairing does.
func addCLIDevice(t *testing.T, dir, id, name string) {
	t.Helper()
	codes := remoteserver.OpenPairCodes(dir)
	code, _, err := codes.Create(time.Now(), mustCLIPreset(t, "work"))
	if err != nil {
		t.Fatal(err)
	}
	store, err := remoteserver.OpenDeviceStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := codes.Redeem(code, name, id, "127.0.0.1", time.Now(), store); err != nil {
		t.Fatal(err)
	}
}

func mustCLIPreset(t *testing.T, name string) remoteserver.Permissions {
	t.Helper()
	p, err := remoteserver.PresetPermissions(name)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestServerCLIDevicesPermissions(t *testing.T) {
	dir := setupServerCLI(t)
	addCLIDevice(t, dir, "dev-1", "Laptop")
	out, errOut := captureCLI(t)

	if code := runServerCLI([]string{"devices", "permissions", "dev-1", "--preset", "view", "--allow", "chat"}); code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errOut.String())
	}
	got := out.String()
	for _, want := range []string{"Preset:      custom", "Projects:    all", "Caps:        view, chat"} {
		if !strings.Contains(got, want) {
			t.Fatalf("output missing %q:\n%s", want, got)
		}
	}
	store, err := remoteserver.OpenDeviceStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	list := store.List()
	if len(list) != 1 || list[0].Permissions.Preset != "custom" || cliCapsString(list[0].Permissions.Caps) != "view,chat" {
		t.Fatalf("stored permissions = %+v, want custom view,chat", list)
	}
}

func TestServerCLIDevicesPermissionsByNameAndAmbiguity(t *testing.T) {
	dir := setupServerCLI(t)
	addCLIDevice(t, dir, "dev-1", "Laptop")
	out, _ := captureCLI(t)
	if code := runServerCLI([]string{"devices", "permissions", "LAPTOP", "--preset", "full"}); code != 0 {
		t.Fatalf("name lookup exit = %d", code)
	}
	if !strings.Contains(out.String(), "Preset:      full") {
		t.Fatalf("output = %s", out.String())
	}

	addCLIDevice(t, dir, "dev-2", "laptop")
	_, errOut := captureCLI(t)
	if code := runServerCLI([]string{"devices", "permissions", "Laptop", "--preset", "view"}); code != 1 {
		t.Fatalf("ambiguous exit = %d, want 1", code)
	}
	for _, want := range []string{"ambiguous", "dev-1", "dev-2"} {
		if !strings.Contains(errOut.String(), want) {
			t.Fatalf("ambiguity error missing %q: %s", want, errOut.String())
		}
	}
}

func TestServerCLIDevicesPermissionsProjects(t *testing.T) {
	dir := setupServerCLI(t)
	shared := t.TempDir()
	if err := remoteserver.SaveConfig(dir, remoteserver.Config{Addr: "127.0.0.1:7420", Roots: []string{shared}}); err != nil {
		t.Fatal(err)
	}
	addCLIDevice(t, dir, "dev-1", "Laptop")
	project := filepath.Join(shared, "repo")
	if err := os.MkdirAll(project, 0o700); err != nil {
		t.Fatal(err)
	}
	out, errOut := captureCLI(t)

	if code := runServerCLI([]string{"devices", "permissions", "dev-1", "--projects", project}); code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errOut.String())
	}
	if !strings.Contains(out.String(), "Projects:    "+project) {
		t.Fatalf("output missing project path:\n%s", out.String())
	}
}

// TestServerCLIDevicesPermissionsProjectOutsideRootsRejected: a project outside the shared folders is refused
// with a clear error, and the stored permissions do not change.
func TestServerCLIDevicesPermissionsProjectOutsideRootsRejected(t *testing.T) {
	dir := setupServerCLI(t)
	if err := remoteserver.SaveConfig(dir, remoteserver.Config{Addr: "127.0.0.1:7420", Roots: []string{t.TempDir()}}); err != nil {
		t.Fatal(err)
	}
	addCLIDevice(t, dir, "dev-1", "Laptop")
	outside := filepath.Join(t.TempDir(), "private")
	_, errOut := captureCLI(t)

	if code := runServerCLI([]string{"devices", "permissions", "dev-1", "--projects", outside}); code != 1 {
		t.Fatalf("exit = %d, want 1", code)
	}
	if !strings.Contains(errOut.String(), "outside the shared folders") {
		t.Fatalf("stderr = %q, want the outside-the-shared-folders error", errOut.String())
	}
	store, err := remoteserver.OpenDeviceStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if p := store.List()[0].Permissions; !p.AllProjects || len(p.Projects) != 0 {
		t.Fatalf("permissions changed after a refused project: %+v", p)
	}
}

func TestServerCLIDevicesPermissionsUnknownDevice(t *testing.T) {
	setupServerCLI(t)
	_, errOut := captureCLI(t)
	if code := runServerCLI([]string{"devices", "permissions", "nope", "--preset", "view"}); code != 1 {
		t.Fatalf("exit = %d, want 1", code)
	}
	if !strings.Contains(errOut.String(), "unknown device") {
		t.Fatalf("stderr = %q", errOut.String())
	}
}

func TestServerCLIPairPreset(t *testing.T) {
	dir := setupServerCLI(t)
	if err := remoteserver.SaveConfig(dir, remoteserver.Config{Addr: "127.0.0.1:7420", Roots: []string{t.TempDir()}}); err != nil {
		t.Fatal(err)
	}
	out, errOut := captureCLI(t)
	if code := runServerCLI([]string{"pair", "--preset", "view"}); code != 0 {
		t.Fatalf("pair exit = %d, stderr = %s", code, errOut.String())
	}
	code := cliOutputValue(t, out.String(), "Code:")

	store, err := remoteserver.OpenDeviceStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	_, dev, err := remoteserver.OpenPairCodes(dir).Redeem(code, "Phone", "phone-1", "127.0.0.1", time.Now(), store)
	if err != nil {
		t.Fatalf("redeem: %v", err)
	}
	if got := dev.EffectivePermissions().Preset; got != "view" {
		t.Fatalf("redeemed preset = %q, want view", got)
	}
}

func TestServerCLIPairDefaultsToWork(t *testing.T) {
	dir := setupServerCLI(t)
	prev := sandboxDetected
	t.Cleanup(func() { sandboxDetected = prev })
	sandboxDetected = func() bool { return false }
	if err := remoteserver.SaveConfig(dir, remoteserver.Config{Addr: "127.0.0.1:7420", Roots: []string{t.TempDir()}}); err != nil {
		t.Fatal(err)
	}
	out, _ := captureCLI(t)
	if code := runServerCLI([]string{"pair"}); code != 0 {
		t.Fatalf("pair exit = %d", code)
	}
	code := cliOutputValue(t, out.String(), "Code:")
	store, err := remoteserver.OpenDeviceStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	_, dev, err := remoteserver.OpenPairCodes(dir).Redeem(code, "Phone", "phone-2", "127.0.0.1", time.Now(), store)
	if err != nil {
		t.Fatalf("redeem: %v", err)
	}
	if got := dev.EffectivePermissions().Preset; got != "work" {
		t.Fatalf("redeemed preset = %q, want work", got)
	}
}

// TestServerCLIPairDefaultsToFullInSandbox: inside a sandbox container the default code grants everything, so a
// paired device reaches the terminal, port forwarding and machine setup without extra flags.
func TestServerCLIPairDefaultsToFullInSandbox(t *testing.T) {
	dir := setupServerCLI(t)
	prev := sandboxDetected
	t.Cleanup(func() { sandboxDetected = prev })
	sandboxDetected = func() bool { return true }
	if err := remoteserver.SaveConfig(dir, remoteserver.Config{Addr: "127.0.0.1:7420", Roots: []string{t.TempDir()}}); err != nil {
		t.Fatal(err)
	}
	out, errOut := captureCLI(t)
	if code := runServerCLI([]string{"pair"}); code != 0 {
		t.Fatalf("pair exit = %d, stderr = %s", code, errOut.String())
	}
	code := cliOutputValue(t, out.String(), "Code:")
	store, err := remoteserver.OpenDeviceStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	_, dev, err := remoteserver.OpenPairCodes(dir).Redeem(code, "Phone", "phone-3", "127.0.0.1", time.Now(), store)
	if err != nil {
		t.Fatalf("redeem: %v", err)
	}
	perms := dev.EffectivePermissions()
	if perms.Preset != "full" {
		t.Fatalf("redeemed preset = %q, want full in a sandbox", perms.Preset)
	}
	for _, want := range []remoteserver.Capability{remoteserver.CapTerminal, remoteserver.CapPortForward, remoteserver.CapMachineSetup} {
		if !perms.Has(want) {
			t.Fatalf("sandbox pair code lacks %s: %v", want, perms.Caps)
		}
	}
}

// TestConsolePairPresetAndMessage checks the headless preset choice (full in a sandbox, work elsewhere) and the
// exact console lines the operator reads.
func TestConsolePairPresetAndMessage(t *testing.T) {
	prev := sandboxDetected
	t.Cleanup(func() { sandboxDetected = prev })
	for _, tc := range []struct {
		sandbox bool
		preset  string
	}{{true, "full"}, {false, "work"}} {
		sandboxDetected = func() bool { return tc.sandbox }
		if got := consolePairPreset(); got != tc.preset {
			t.Errorf("consolePairPreset(sandbox=%v) = %q, want %q", tc.sandbox, got, tc.preset)
		}
	}

	var buf bytes.Buffer
	opt := consolePairOption(&buf, "full")
	var deps remoteserver.Deps
	opt(&deps)
	if deps.ConsolePair == nil || deps.ConsolePairPreset != "full" {
		t.Fatalf("consolePairOption set ConsolePair=%v preset=%q, want a func and full",
			deps.ConsolePair != nil, deps.ConsolePairPreset)
	}
	expires := time.Date(2026, 12, 1, 12, 10, 0, 0, time.UTC)
	deps.ConsolePair(remoteserver.ConsolePairNotice{
		DeviceName: "fabrik-vps",
		DeviceID:   "dev-1",
		IP:         "100.64.0.7",
		Code:       "fbk-abc",
		Preset:     "full",
		ExpiresAt:  expires,
	})
	want := "[pair] fabrik-vps (100.64.0.7) requested pairing:\n" +
		"[pair] Code:    fbk-abc\n" +
		"[pair] Expires: " + expires.Local().Format(time.DateTime) + " (single use, preset: full)\n"
	if got := buf.String(); got != want {
		t.Fatalf("console pair output =\n%q\nwant\n%q", got, want)
	}
}

func TestServerCLIPairRejectsUnknownPreset(t *testing.T) {
	dir := setupServerCLI(t)
	if err := remoteserver.SaveConfig(dir, remoteserver.Config{Addr: "127.0.0.1:7420", Roots: []string{t.TempDir()}}); err != nil {
		t.Fatal(err)
	}
	_, errOut := captureCLI(t)
	if code := runServerCLI([]string{"pair", "--preset", "admin"}); code == 0 {
		t.Fatal("pair with unknown preset exited 0")
	}
	if !strings.Contains(errOut.String(), "unknown permission preset") {
		t.Fatalf("stderr = %q", errOut.String())
	}
}

// cliOutputValue returns the value after label on the first output line that starts with it.
func cliOutputValue(t *testing.T, output, label string) string {
	t.Helper()
	for _, line := range strings.Split(output, "\n") {
		if strings.HasPrefix(line, label) {
			return strings.TrimSpace(strings.TrimPrefix(line, label))
		}
	}
	t.Fatalf("output has no %q line:\n%s", label, output)
	return ""
}

// cliCapsString joins capability ids with commas, the form the CLI tests compare against.
func cliCapsString(caps []remoteserver.Capability) string {
	parts := make([]string, len(caps))
	for i, c := range caps {
		parts[i] = string(c)
	}
	return strings.Join(parts, ",")
}

func TestServerCLIStartPersistsRandomPort(t *testing.T) {
	dir := setupServerCLI(t)
	out, errOut := captureCLI(t)
	prevWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(prevWD) })

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if code := runStart(ctx, []string{"--addr", "127.0.0.1", "--root", t.TempDir()}); code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errOut.String())
	}
	cfg, err := remoteserver.LoadConfig(dir)
	if err != nil {
		t.Fatal(err)
	}
	_, port, err := net.SplitHostPort(cfg.Addr)
	if err != nil || port == "" || port == "0" {
		t.Fatalf("persisted addr = %q, want 127.0.0.1:<chosen port>", cfg.Addr)
	}
	if !strings.Contains(out.String(), "wss://127.0.0.1:"+port) {
		t.Fatalf("start output does not show the chosen port %s:\n%s", port, out.String())
	}
}

func TestServerCLIPairBareAddrNeedsStart(t *testing.T) {
	dir := setupServerCLI(t)
	_, errOut := captureCLI(t)
	if err := remoteserver.SaveConfig(dir, remoteserver.Config{Addr: "127.0.0.1", Roots: []string{t.TempDir()}}); err != nil {
		t.Fatal(err)
	}
	if code := runServerCLI([]string{"pair"}); code != 1 {
		t.Fatalf("pair with no chosen port: exit = %d, want 1 (stderr %s)", code, errOut.String())
	}
}

func TestServerCLIStartLockHeldKeepsConfig(t *testing.T) {
	dir := setupServerCLI(t)
	_, errOut := captureCLI(t)
	root := t.TempDir()
	saved := remoteserver.Config{Addr: "127.0.0.1:7431", Roots: []string{root}}
	if err := remoteserver.SaveConfig(dir, saved); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(filepath.Join(dir, "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	// Another engine (here, a handle in this process) holds the lock.
	release, _, err := remoteserver.AcquireEngineLock(dir, "server")
	if err != nil {
		t.Fatal(err)
	}
	defer release()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if code := runStart(ctx, []string{"--addr", "127.0.0.1", "--root", root}); code == 0 {
		t.Fatalf("start with the engine lock held should fail; stderr = %s", errOut.String())
	}
	after, err := os.ReadFile(filepath.Join(dir, "config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatalf("config.yaml changed on a refused start:\nbefore: %s\nafter:  %s", before, after)
	}
}

func TestServerCLIStartSameHostReusesSavedPort(t *testing.T) {
	dir := setupServerCLI(t)
	captureCLI(t)
	prevWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(prevWD) })
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	root := t.TempDir()
	if err := remoteserver.SaveConfig(dir, remoteserver.Config{Addr: "127.0.0.1:" + strconv.Itoa(port), Roots: []string{root}}); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if code := runStart(ctx, []string{"--addr", "127.0.0.1", "--root", root}); code != 0 {
		t.Fatalf("exit = %d", code)
	}
	cfg, err := remoteserver.LoadConfig(dir)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Addr != "127.0.0.1:"+strconv.Itoa(port) {
		t.Fatalf("saved addr = %q, want the saved port %d kept", cfg.Addr, port)
	}
}

func TestServerCLIPairBareAddrWritesNothing(t *testing.T) {
	dir := setupServerCLI(t)
	captureCLI(t)
	if err := remoteserver.SaveConfig(dir, remoteserver.Config{Addr: "127.0.0.1", Roots: []string{t.TempDir()}}); err != nil {
		t.Fatal(err)
	}
	before := dirNames(t, dir)
	if code := runServerCLI([]string{"pair"}); code != 1 {
		t.Fatalf("pair with no chosen port: exit = %d, want 1", code)
	}
	if after := dirNames(t, dir); !reflect.DeepEqual(before, after) {
		t.Fatalf("refused pair wrote files: before %v, after %v", before, after)
	}
}

// dirNames lists the entries of dir, sorted.
func dirNames(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

// runStartForTest runs runStart with a short deadline and restores the working directory it changes.
func runStartForTest(t *testing.T, args ...string) int {
	t.Helper()
	prevWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(prevWD) })
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return runStart(ctx, args)
}

func TestServerCLIStartPortsFlagsConflict(t *testing.T) {
	setupServerCLI(t)
	_, errOut := captureCLI(t)
	if code := runServerCLI([]string{"start", "--ports", "--no-ports"}); code != 2 {
		t.Fatalf("exit = %d, want 2", code)
	}
	if !strings.Contains(errOut.String(), "mutually exclusive") {
		t.Fatalf("stderr = %q", errOut.String())
	}
}

func TestServerCLIStartPortsFlagOverridesConfig(t *testing.T) {
	dir := setupServerCLI(t)
	if err := remoteserver.SaveConfig(dir, remoteserver.Config{Addr: "127.0.0.1:7420", Terminal: false}); err != nil {
		t.Fatal(err)
	}
	captureCLI(t)
	root := t.TempDir()
	port := freeTCPPort(t)
	if code := runStartForTest(t, "--addr", "127.0.0.1:"+strconv.Itoa(port), "--no-ports", "--root", root); code != 0 {
		t.Fatalf("exit = %d", code)
	}
	cfg, err := remoteserver.LoadConfig(dir)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.PortForwardEnabled() {
		t.Fatal("--no-ports should be saved as port_forward: false")
	}
}

func TestServerCLIStartAdvertiseAddrFromEnv(t *testing.T) {
	dir := setupServerCLI(t)
	captureCLI(t)
	t.Setenv("FABRIK_SERVER_ADVERTISE_ADDR", "192.168.1.5")
	port := freeTCPPort(t)
	if code := runStartForTest(t, "--addr", "127.0.0.1:"+strconv.Itoa(port), "--root", t.TempDir()); code != 0 {
		t.Fatalf("exit = %d", code)
	}
	cfg, err := remoteserver.LoadConfig(dir)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.AdvertiseAddr != "192.168.1.5" {
		t.Fatalf("AdvertiseAddr = %q, want 192.168.1.5", cfg.AdvertiseAddr)
	}
}

func TestServerCLIStartUsesEnvAddrWhenNoFlag(t *testing.T) {
	dir := setupServerCLI(t)
	captureCLI(t)
	port := freeTCPPort(t)
	want := "127.0.0.1:" + strconv.Itoa(port)
	t.Setenv("FABRIK_SERVER_ADDR", want)
	if code := runStartForTest(t, "--root", t.TempDir()); code != 0 {
		t.Fatalf("exit = %d", code)
	}
	cfg, err := remoteserver.LoadConfig(dir)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Addr != want {
		t.Fatalf("Addr = %q, want %q", cfg.Addr, want)
	}
}

func TestServerCLIStartAddrAutoUsesPrimaryIP(t *testing.T) {
	dir := setupServerCLI(t)
	captureCLI(t)
	prevTail, prevPrimary := detectTailscaleIP, detectAutoListenIP
	t.Cleanup(func() {
		detectTailscaleIP, detectAutoListenIP = prevTail, prevPrimary
	})
	detectTailscaleIP = func(context.Context) (string, error) { return "", errors.New("no tailscale") }
	detectAutoListenIP = func() (string, error) { return "127.0.0.1", nil }

	if code := runStartForTest(t, "--addr", "auto", "--root", t.TempDir()); code != 0 {
		t.Fatalf("exit = %d", code)
	}
	cfg, err := remoteserver.LoadConfig(dir)
	if err != nil {
		t.Fatal(err)
	}
	host, port, err := net.SplitHostPort(cfg.Addr)
	if err != nil || host != "127.0.0.1" || port == "" || port == "0" {
		t.Fatalf("Addr = %q, want 127.0.0.1:<chosen port>", cfg.Addr)
	}
}

// TestServerCLIStartAddrAutoKeepsSavedPortInSandbox: a sandbox container comes up on a new Docker bridge IP on
// every start, so --addr auto keeps the saved port on the newly detected IP and paired devices stay dialable.
func TestServerCLIStartAddrAutoKeepsSavedPortInSandbox(t *testing.T) {
	dir := setupServerCLI(t)
	captureCLI(t)
	prevSandbox := sandboxDetected
	prevTail, prevPrimary := detectTailscaleIP, detectAutoListenIP
	t.Cleanup(func() {
		sandboxDetected, detectTailscaleIP, detectAutoListenIP = prevSandbox, prevTail, prevPrimary
	})
	sandboxDetected = func() bool { return true }
	// Never touch this machine's provider installs: the sandbox preset also enables first-start updates.
	t.Setenv(envFirstStartProviders, "0")
	detectTailscaleIP = func(context.Context) (string, error) { return "", errors.New("no tailscale") }
	detectAutoListenIP = func() (string, error) { return "127.0.0.1", nil }

	port := freeTCPPort(t)
	root := t.TempDir()
	// The saved address is the previous container IP with the port the pairing link already carries.
	if err := remoteserver.SaveConfig(dir, remoteserver.Config{
		Addr:  "172.18.0.2:" + strconv.Itoa(port),
		Roots: []string{root},
	}); err != nil {
		t.Fatal(err)
	}
	if code := runStartForTest(t, "--addr", "auto", "--root", root); code != 0 {
		t.Fatalf("exit = %d", code)
	}
	cfg, err := remoteserver.LoadConfig(dir)
	if err != nil {
		t.Fatal(err)
	}
	if want := "127.0.0.1:" + strconv.Itoa(port); cfg.Addr != want {
		t.Fatalf("saved addr = %q, want the saved port kept on the new IP %q", cfg.Addr, want)
	}
}

// TestServerCLIStartAddrAutoNewHostOutsideSandboxGetsNewPort: outside a sandbox a changed host does not keep the
// saved port, so a home or office move still gets a port that is free on this machine.
func TestServerCLIStartAddrAutoNewHostOutsideSandboxGetsNewPort(t *testing.T) {
	dir := setupServerCLI(t)
	captureCLI(t)
	prevSandbox := sandboxDetected
	prevTail, prevPrimary := detectTailscaleIP, detectAutoListenIP
	t.Cleanup(func() {
		sandboxDetected, detectTailscaleIP, detectAutoListenIP = prevSandbox, prevTail, prevPrimary
	})
	sandboxDetected = func() bool { return false }
	detectTailscaleIP = func(context.Context) (string, error) { return "", errors.New("no tailscale") }
	detectAutoListenIP = func() (string, error) { return "127.0.0.1", nil }

	saved := freeTCPPort(t)
	root := t.TempDir()
	if err := remoteserver.SaveConfig(dir, remoteserver.Config{
		Addr:  "192.168.7.9:" + strconv.Itoa(saved),
		Roots: []string{root},
	}); err != nil {
		t.Fatal(err)
	}
	if code := runStartForTest(t, "--addr", "auto", "--root", root); code != 0 {
		t.Fatalf("exit = %d", code)
	}
	cfg, err := remoteserver.LoadConfig(dir)
	if err != nil {
		t.Fatal(err)
	}
	host, port, err := net.SplitHostPort(cfg.Addr)
	if err != nil || host != "127.0.0.1" {
		t.Fatalf("Addr = %q, want 127.0.0.1:<chosen port>", cfg.Addr)
	}
	if port == strconv.Itoa(saved) {
		t.Fatalf("Addr = %q kept the other host's port %d outside a sandbox", cfg.Addr, saved)
	}
}

func TestServerCLIPairUsesAdvertiseAddr(t *testing.T) {
	dir := setupServerCLI(t)
	if err := remoteserver.SaveConfig(dir, remoteserver.Config{
		Addr:          "127.0.0.1:7420",
		AdvertiseAddr: "192.168.1.5",
		Roots:         []string{t.TempDir()},
	}); err != nil {
		t.Fatal(err)
	}
	out, errOut := captureCLI(t)
	if code := runServerCLI([]string{"pair"}); code != 0 {
		t.Fatalf("pair exit = %d, stderr = %s", code, errOut.String())
	}
	if !strings.Contains(out.String(), "wss://192.168.1.5:7420") {
		t.Fatalf("pair output should advertise the advertise address:\n%s", out.String())
	}
}

func TestServerCLIStatusShowsPortsAndAdvertise(t *testing.T) {
	dir := setupServerCLI(t)
	off := false
	if err := remoteserver.SaveConfig(dir, remoteserver.Config{
		Addr:          "127.0.0.1:7420",
		AdvertiseAddr: "192.168.1.5",
		Roots:         []string{t.TempDir()},
		PortForward:   &off,
	}); err != nil {
		t.Fatal(err)
	}
	out, _ := captureCLI(t)
	if code := runServerCLI([]string{"status"}); code != 0 {
		t.Fatalf("exit = %d", code)
	}
	for _, want := range []string{"Advertise:   192.168.1.5", "Ports:       false", "Sandbox:"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("status missing %q:\n%s", want, out.String())
		}
	}
}

func TestServerCLIProvidersStatus(t *testing.T) {
	isolateEngineState(t)
	out, errOut := captureCLI(t)
	if code := runServerCLI([]string{"providers", "status"}); code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errOut.String())
	}
	got := out.String()
	for _, want := range []string{"PROVIDER", "BINARY", "INSTALLED", "VERSION", "LATEST", "STATUS", "claude", "opencode"} {
		if !strings.Contains(got, want) {
			t.Fatalf("providers status missing %q:\n%s", want, got)
		}
	}
}

func TestServerCLIProvidersInstall(t *testing.T) {
	isolateEngineState(t)
	var installed []string
	prev := installProvider
	t.Cleanup(func() { installProvider = prev })
	installProvider = func(provider string) (canvasapi.ProviderActionResult, error) {
		installed = append(installed, provider)
		return canvasapi.ProviderActionResult{
			Provider: provider, Action: "install", Success: true, CurrentVersion: "1.0.0",
		}, nil
	}

	out, errOut := captureCLI(t)
	if code := runServerCLI([]string{"providers", "install", "all"}); code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errOut.String())
	}
	got := out.String()
	for _, want := range []string{"claude:", "opencode:", "cursor:", "antigravity:"} {
		if !strings.Contains(got, want) {
			t.Fatalf("providers install missing %q:\n%s", want, got)
		}
	}
	if !reflect.DeepEqual(installed, providerNames) {
		t.Fatalf("installed = %v, want %v", installed, providerNames)
	}

	// No provider name installs every provider, the way docs/REMOTE.md documents it.
	installed = nil
	out, errOut = captureCLI(t)
	if code := runServerCLI([]string{"providers", "install"}); code != 0 {
		t.Fatalf("bare install exit = %d, stderr = %s", code, errOut.String())
	}
	if !reflect.DeepEqual(installed, providerNames) {
		t.Fatalf("bare install ran %v, want every provider %v", installed, providerNames)
	}
	if !strings.Contains(out.String(), "antigravity:") {
		t.Fatalf("bare install output = %s", out.String())
	}

	for alias, want := range map[string]string{"cursor-agent": "cursor", "agy": "antigravity"} {
		installed = nil
		captureCLI(t)
		if code := runServerCLI([]string{"providers", "install", alias}); code != 0 {
			t.Fatalf("install %s exit = %d", alias, code)
		}
		if !reflect.DeepEqual(installed, []string{want}) {
			t.Fatalf("install %s ran %v, want [%s]", alias, installed, want)
		}
	}

	captureCLI(t)
	if code := runServerCLI([]string{"providers", "install", "claude", "opencode"}); code != 2 {
		t.Fatalf("two names exit = %d, want 2", code)
	}

	_, errOut = captureCLI(t)
	if code := runServerCLI([]string{"providers", "install", "bogus"}); code != 1 {
		t.Fatalf("unknown provider exit = %d, want 1", code)
	}
	if !strings.Contains(errOut.String(), "unknown provider") {
		t.Fatalf("stderr = %q", errOut.String())
	}
}

func TestServerCLIProvidersLogin(t *testing.T) {
	captureCLI(t)
	prev := runProviderLogin
	t.Cleanup(func() { runProviderLogin = prev })
	var got []string
	runProviderLogin = func(argv []string) error {
		got = argv
		return nil
	}
	if code := runServerCLI([]string{"providers", "login", "opencode"}); code != 0 {
		t.Fatalf("exit = %d", code)
	}
	if want := []string{"opencode", "auth", "login"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("login argv = %v, want %v", got, want)
	}
	// Claude signs in through its auth subcommand, like cli/canvasapi/provider_auth.go.
	if code := runServerCLI([]string{"providers", "login", "claude"}); code != 0 {
		t.Fatalf("claude exit = %d", code)
	}
	if want := []string{"claude", "auth", "login"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("claude login argv = %v, want %v", got, want)
	}
	// agy has no login subcommand; auth runs through its ACP entry point.
	if code := runServerCLI([]string{"providers", "login", "antigravity"}); code != 0 {
		t.Fatalf("antigravity exit = %d", code)
	}
	if want := []string{"agy", "acp", "--login"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("antigravity login argv = %v, want %v", got, want)
	}
	// The sandbox scripts name the executables; both aliases resolve to the provider.
	if code := runServerCLI([]string{"providers", "login", "cursor-agent"}); code != 0 {
		t.Fatalf("cursor-agent alias exit = %d", code)
	}
	if want := []string{"cursor-agent", "login"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("cursor-agent login argv = %v, want %v", got, want)
	}
	if code := runServerCLI([]string{"providers", "login", "agy"}); code != 0 {
		t.Fatalf("agy alias exit = %d", code)
	}
	if want := []string{"agy", "acp", "--login"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("agy login argv = %v, want %v", got, want)
	}

	_, errOut := captureCLI(t)
	if code := runServerCLI([]string{"providers", "login", "bogus"}); code != 1 {
		t.Fatalf("unknown provider exit = %d, want 1", code)
	}
	if !strings.Contains(errOut.String(), "unknown provider") {
		t.Fatalf("stderr = %q", errOut.String())
	}
}

// TestServerCLIProvidersLoginWalksEveryProvider: with no argument every provider is signed in, in order, the
// way install/fabrik-sandbox.sh and docs/REMOTE.md walk through them.
func TestServerCLIProvidersLoginWalksEveryProvider(t *testing.T) {
	out, errOut := captureCLI(t)
	prev := runProviderLogin
	t.Cleanup(func() { runProviderLogin = prev })
	var ran [][]string
	runProviderLogin = func(argv []string) error {
		ran = append(ran, argv)
		return nil
	}
	if code := runServerCLI([]string{"providers", "login"}); code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errOut.String())
	}
	want := [][]string{
		{"claude", "auth", "login"},
		{"opencode", "auth", "login"},
		{"cursor-agent", "login"},
		{"agy", "acp", "--login"},
	}
	if !reflect.DeepEqual(ran, want) {
		t.Fatalf("logins = %v, want %v", ran, want)
	}
	if !strings.Contains(out.String(), "running: claude auth login") {
		t.Fatalf("output should name the command run:\n%s", out.String())
	}
	for _, name := range providerNames {
		if _, ok := providerLoginCommand(name); !ok {
			t.Fatalf("provider %s has no login command", name)
		}
	}
}

// TestServerCLIProvidersLoginContinuesAfterFailure: one failing sign-in is reported and the remaining providers
// still run, and the exit code reports the failure.
func TestServerCLIProvidersLoginContinuesAfterFailure(t *testing.T) {
	_, errOut := captureCLI(t)
	prev := runProviderLogin
	t.Cleanup(func() { runProviderLogin = prev })
	var ran int
	runProviderLogin = func(argv []string) error {
		ran++
		if argv[0] == "claude" {
			return errors.New("no credentials")
		}
		return nil
	}
	if code := runServerCLI([]string{"providers", "login"}); code != 1 {
		t.Fatalf("exit = %d, want 1", code)
	}
	if ran != len(providerNames) {
		t.Fatalf("ran %d logins, want all %d", ran, len(providerNames))
	}
	if !strings.Contains(errOut.String(), "claude login: no credentials") {
		t.Fatalf("stderr = %q", errOut.String())
	}
}

func TestServerCLIDoctorReportsEnvironment(t *testing.T) {
	dir := setupServerCLI(t)
	if err := remoteserver.SaveConfig(dir, remoteserver.Config{Addr: "127.0.0.1:7420", Roots: []string{t.TempDir()}}); err != nil {
		t.Fatal(err)
	}
	out, errOut := captureCLI(t)
	if code := runServerCLI([]string{"doctor"}); code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errOut.String())
	}
	for _, want := range []string{
		"Sandbox:", "Data dir:", "Bind addr:", "Advertise:", "Roots:",
		"Terminal:", "Ports:", "fabrik CLI:", "rtk:", "Git identity:", "gh auth:", "Tools:",
		"ACP providers:", "Listening ports:",
	} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("doctor missing %q:\n%s", want, out.String())
		}
	}
}

// TestGitIdentityLabel covers the report the operator needs before agent runs can commit: a name and an email,
// or a hint that they are missing.
func TestGitIdentityLabel(t *testing.T) {
	// An empty PATH makes git unresolvable, so both values read as unset.
	t.Setenv("PATH", t.TempDir())
	if got := gitIdentityLabel(); !strings.Contains(got, "not configured") ||
		!strings.Contains(got, "git config --global user.name") {
		t.Fatalf("gitIdentityLabel() = %q, want a not-configured hint", got)
	}
}

// TestGhAuthLabel: doctor never calls the network. A token in the environment, an installed gh with a stored
// host file, and a missing gh each have their own answer.
func TestGhAuthLabel(t *testing.T) {
	t.Setenv("GH_TOKEN", "ghp_example")
	if got := ghAuthLabel(); got != "token from GH_TOKEN/GITHUB_TOKEN" {
		t.Fatalf("ghAuthLabel() = %q, want the env-token answer", got)
	}

	t.Setenv("GH_TOKEN", "")
	t.Setenv("GITHUB_TOKEN", "")
	t.Setenv("PATH", t.TempDir())
	if got := ghAuthLabel(); got != "gh not installed" {
		t.Fatalf("ghAuthLabel() = %q, want gh not installed", got)
	}

	// A stub gh on PATH plus a hosts file under a temporary home reports a stored login.
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	bin := t.TempDir()
	stubName := "gh"
	if runtime.GOOS == "windows" {
		stubName = "gh.exe"
	}
	stub := filepath.Join(bin, stubName)
	if err := os.WriteFile(stub, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(home, ".config", "gh"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".config", "gh", "hosts.yml"), []byte("github.com:\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	if got := ghAuthLabel(); !strings.Contains(got, "logged in") {
		t.Fatalf("ghAuthLabel() = %q, want a logged-in answer", got)
	}
}

// freeTCPPort returns a currently free loopback TCP port.
func freeTCPPort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	return port
}

func TestPickPrimaryPrivateIPv4PrefersTailscaleRegardlessOfOrder(t *testing.T) {
	tailscale := net.ParseIP("100.101.42.7")
	bridge := net.ParseIP("172.22.0.2")
	for name, ips := range map[string][]net.IP{
		"bridge first":    {bridge, tailscale},
		"tailscale first": {tailscale, bridge},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := pickPrimaryPrivateIPv4(ips)
			if err != nil {
				t.Fatal(err)
			}
			if got != tailscale.String() {
				t.Fatalf("pickPrimaryPrivateIPv4(%v) = %q, want Tailscale %q", ips, got, tailscale)
			}
		})
	}
}

func TestPickPrimaryPrivateIPv4PrefersRFC1918OverLoopback(t *testing.T) {
	got, err := pickPrimaryPrivateIPv4([]net.IP{
		net.ParseIP("127.0.0.1"),
		net.ParseIP("192.168.1.20"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if got != "192.168.1.20" {
		t.Fatalf("got %q, want 192.168.1.20", got)
	}
}

func TestPickPrimaryPrivateIPv4FallsBackToLoopback(t *testing.T) {
	got, err := pickPrimaryPrivateIPv4([]net.IP{net.ParseIP("127.0.0.1"), net.ParseIP("8.8.8.8")})
	if err != nil {
		t.Fatal(err)
	}
	if got != "127.0.0.1" {
		t.Fatalf("got %q, want loopback 127.0.0.1", got)
	}
}

func TestPickPrimaryPrivateIPv4ErrorsWithoutAllowedAddress(t *testing.T) {
	if _, err := pickPrimaryPrivateIPv4([]net.IP{net.ParseIP("8.8.8.8"), nil}); err == nil {
		t.Fatal("expected an error when no allowed IPv4 address is present")
	}
}

func TestServerCLIStartDefaultRootWhenConfigMissing(t *testing.T) {
	dir := setupServerCLI(t)
	captureCLI(t)
	workspace := t.TempDir()
	port := freeTCPPort(t)

	if code := runStartForTest(t, "--addr", "127.0.0.1:"+strconv.Itoa(port), "--default-root", workspace); code != 0 {
		t.Fatalf("exit = %d", code)
	}
	cfg, err := remoteserver.LoadConfig(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Roots) != 1 || !sameDir(cfg.Roots[0], workspace) {
		t.Fatalf("saved roots = %v, want [%q]", cfg.Roots, workspace)
	}
}

func TestServerCLIStartDefaultRootPreservesExistingConfigRoots(t *testing.T) {
	dir := setupServerCLI(t)
	captureCLI(t)
	savedRoot := t.TempDir()
	defaultRoot := t.TempDir()
	port := freeTCPPort(t)

	if err := remoteserver.SaveConfig(dir, remoteserver.Config{
		Addr:  "127.0.0.1:" + strconv.Itoa(port),
		Roots: []string{savedRoot},
	}); err != nil {
		t.Fatal(err)
	}

	if code := runStartForTest(t, "--default-root", defaultRoot); code != 0 {
		t.Fatalf("exit = %d", code)
	}
	cfg, err := remoteserver.LoadConfig(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Roots) != 1 || !sameDir(cfg.Roots[0], savedRoot) {
		t.Fatalf("saved roots = %v, want existing [%q] preserved", cfg.Roots, savedRoot)
	}
}

func TestServerCLIStartDefaultRootPopulatesEmptySavedRoots(t *testing.T) {
	dir := setupServerCLI(t)
	captureCLI(t)
	defaultRoot := t.TempDir()
	port := freeTCPPort(t)

	if err := remoteserver.SaveConfig(dir, remoteserver.Config{
		Addr:  "127.0.0.1:" + strconv.Itoa(port),
		Roots: nil,
	}); err != nil {
		t.Fatal(err)
	}

	if code := runStartForTest(t, "--default-root", defaultRoot); code != 0 {
		t.Fatalf("exit = %d", code)
	}
	cfg, err := remoteserver.LoadConfig(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Roots) != 1 || !sameDir(cfg.Roots[0], defaultRoot) {
		t.Fatalf("saved roots = %v, want [%q]", cfg.Roots, defaultRoot)
	}
}

func TestServerCLIStartRootOverridesDefaultRoot(t *testing.T) {
	dir := setupServerCLI(t)
	captureCLI(t)
	defaultRoot := t.TempDir()
	explicitRoot := t.TempDir()
	port := freeTCPPort(t)

	if code := runStartForTest(t, "--addr", "127.0.0.1:"+strconv.Itoa(port),
		"--default-root", defaultRoot, "--root", explicitRoot); code != 0 {
		t.Fatalf("exit = %d", code)
	}
	cfg, err := remoteserver.LoadConfig(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Roots) != 1 || !sameDir(cfg.Roots[0], explicitRoot) {
		t.Fatalf("saved roots = %v, want [%q]", cfg.Roots, explicitRoot)
	}
}

// syncBuffer is a goroutine-safe bytes.Buffer for tests reading CLI output while runStart runs.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func TestServerCLIStartFirstStartProvidersInitNonBlockingAndOnce(t *testing.T) {
	dir := setupServerCLI(t)
	prevOut, prevErr := cliOut, cliErr
	out, errOut := &syncBuffer{}, &syncBuffer{}
	cliOut, cliErr = out, errOut
	t.Cleanup(func() { cliOut, cliErr = prevOut, prevErr })

	prevSandbox := sandboxDetected
	prevCheck := checkProvidersForFirstStart
	prevInstall := installProviderForFirstStart
	t.Cleanup(func() {
		sandboxDetected = prevSandbox
		checkProvidersForFirstStart = prevCheck
		installProviderForFirstStart = prevInstall
	})
	sandboxDetected = func() bool { return true }
	t.Setenv(envFirstStartProviders, "")

	allowCheck := make(chan struct{})
	checkDone := make(chan struct{})
	var mu sync.Mutex
	var checkCalls int
	var installed []string

	checkProvidersForFirstStart = func(force bool) ([]canvasapi.ProviderVersionInfo, error) {
		if !force {
			t.Errorf("expected force=true in first-start check")
		}
		mu.Lock()
		checkCalls++
		mu.Unlock()
		<-allowCheck
		return []canvasapi.ProviderVersionInfo{
			{Provider: "claude", Installed: true, UpdateAvailable: true},
			{Provider: "opencode", Installed: true, UpdateAvailable: false},
			{Provider: "cursor", Installed: false, UpdateAvailable: false},
			{Provider: "antigravity", Installed: true, UpdateAvailable: false},
			{Provider: "acp", Installed: false, UpdateAvailable: false},
		}, nil
	}
	installProviderForFirstStart = func(provider string) (canvasapi.ProviderActionResult, error) {
		mu.Lock()
		installed = append(installed, provider)
		mu.Unlock()
		return canvasapi.ProviderActionResult{
			Provider:       provider,
			Action:         "update",
			Success:        true,
			CurrentVersion: "1.2.3",
		}, nil
	}

	prevWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(prevWD) })

	root := t.TempDir()
	port := freeTCPPort(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	exitCh := make(chan int, 1)
	go func() {
		exitCh <- runStart(ctx, []string{"--addr", "127.0.0.1:" + strconv.Itoa(port), "--root", root})
		close(checkDone)
	}()

	// Wait for the server to become ready WHILE checkProvidersForFirstStart is still blocked.
	deadline := time.Now().Add(3 * time.Second)
	for !strings.Contains(out.String(), "Fabrik server listening on") {
		if time.Now().After(deadline) {
			close(allowCheck)
			t.Fatalf("server did not start while provider check was blocked; out=%s err=%s", out.String(), errOut.String())
		}
		time.Sleep(10 * time.Millisecond)
	}

	// Unblock provider initialization and wait for the marker file to be written before stopping.
	close(allowCheck)
	markerPath := filepath.Join(dir, providersInitializedMarker)
	deadline = time.Now().Add(3 * time.Second)
	for {
		if _, err := os.Stat(markerPath); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("marker %s not created in time", markerPath)
		}
		time.Sleep(10 * time.Millisecond)
	}

	cancel()
	if code := <-exitCh; code != 0 {
		t.Fatalf("first runStart exit = %d, stderr = %s", code, errOut.String())
	}
	<-checkDone

	mu.Lock()
	gotCalls := checkCalls
	gotInstalled := append([]string(nil), installed...)
	mu.Unlock()
	if gotCalls != 1 {
		t.Fatalf("checkCalls = %d, want 1", gotCalls)
	}
	if !reflect.DeepEqual(gotInstalled, []string{"claude", "cursor"}) {
		t.Fatalf("installed providers = %v, want [claude cursor]", gotInstalled)
	}

	// Second start on the same dir must skip provider initialization because .providers-initialized exists.
	mu.Lock()
	checkCalls = 0
	installed = nil
	mu.Unlock()
	port2 := freeTCPPort(t)
	if code := runStartForTest(t, "--addr", "127.0.0.1:"+strconv.Itoa(port2), "--root", root); code != 0 {
		t.Fatalf("second runStart exit = %d", code)
	}
	mu.Lock()
	secondCalls := checkCalls
	mu.Unlock()
	if secondCalls != 0 {
		t.Fatalf("second start called checkProvidersForFirstStart %d times, want 0", secondCalls)
	}
}

func TestServerCLIStartFirstStartProvidersDisabledByEnv(t *testing.T) {
	dir := setupServerCLI(t)
	captureCLI(t)

	prevSandbox := sandboxDetected
	prevCheck := checkProvidersForFirstStart
	t.Cleanup(func() {
		sandboxDetected = prevSandbox
		checkProvidersForFirstStart = prevCheck
	})
	sandboxDetected = func() bool { return true }
	t.Setenv(envFirstStartProviders, "0")

	called := false
	checkProvidersForFirstStart = func(bool) ([]canvasapi.ProviderVersionInfo, error) {
		called = true
		return nil, nil
	}

	port := freeTCPPort(t)
	if code := runStartForTest(t, "--addr", "127.0.0.1:"+strconv.Itoa(port), "--root", t.TempDir()); code != 0 {
		t.Fatalf("exit = %d", code)
	}
	if called {
		t.Fatal("checkProvidersForFirstStart must not run when FABRIK_FIRST_START_UPDATE_PROVIDERS=0")
	}
	if _, err := os.Stat(filepath.Join(dir, providersInitializedMarker)); !os.IsNotExist(err) {
		t.Fatalf("marker should not exist when disabled (stat err = %v)", err)
	}
}

func TestFirstStartProviderUpdateEnabledMatrix(t *testing.T) {
	prevSandbox := sandboxDetected
	t.Cleanup(func() { sandboxDetected = prevSandbox })

	for _, tc := range []struct {
		name    string
		sandbox bool
		env     string
		want    bool
	}{
		{name: "host default off", sandbox: false, env: "", want: false},
		{name: "sandbox default on", sandbox: true, env: "", want: true},
		{name: "sandbox disabled by 0", sandbox: true, env: "0", want: false},
		{name: "sandbox disabled by false", sandbox: true, env: "false", want: false},
		{name: "host enabled by 1", sandbox: false, env: "1", want: true},
		{name: "host enabled by true", sandbox: false, env: "true", want: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sandboxDetected = func() bool { return tc.sandbox }
			t.Setenv(envFirstStartProviders, tc.env)
			if got := firstStartProviderUpdateEnabled(); got != tc.want {
				t.Fatalf("firstStartProviderUpdateEnabled() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestInitProvidersFirstStartFailureAndCancelSkipMarker(t *testing.T) {
	prevCheck := checkProvidersForFirstStart
	prevInstall := installProviderForFirstStart
	t.Cleanup(func() {
		checkProvidersForFirstStart = prevCheck
		installProviderForFirstStart = prevInstall
	})

	t.Run("check error skips marker", func(t *testing.T) {
		dir := t.TempDir()
		checkProvidersForFirstStart = func(bool) ([]canvasapi.ProviderVersionInfo, error) {
			return nil, errors.New("network down")
		}
		installProviderForFirstStart = func(string) (canvasapi.ProviderActionResult, error) {
			t.Fatal("install should not run when check fails")
			return canvasapi.ProviderActionResult{}, nil
		}
		initProvidersFirstStart(context.Background(), dir)
		if _, err := os.Stat(filepath.Join(dir, providersInitializedMarker)); !os.IsNotExist(err) {
			t.Fatalf("marker written on check error")
		}
	})

	t.Run("install failure skips marker", func(t *testing.T) {
		dir := t.TempDir()
		checkProvidersForFirstStart = func(bool) ([]canvasapi.ProviderVersionInfo, error) {
			return []canvasapi.ProviderVersionInfo{
				{Provider: "claude", Installed: false},
				{Provider: "opencode", Installed: true, UpdateAvailable: true},
			}, nil
		}
		installProviderForFirstStart = func(p string) (canvasapi.ProviderActionResult, error) {
			if p == "claude" {
				return canvasapi.ProviderActionResult{Provider: p, Success: false, Error: "timeout"}, nil
			}
			return canvasapi.ProviderActionResult{Provider: p, Action: "update", Success: true}, nil
		}
		initProvidersFirstStart(context.Background(), dir)
		if _, err := os.Stat(filepath.Join(dir, providersInitializedMarker)); !os.IsNotExist(err) {
			t.Fatalf("marker written despite failed provider update")
		}
	})

	t.Run("cancelled context skips marker", func(t *testing.T) {
		dir := t.TempDir()
		ctx, cancel := context.WithCancel(context.Background())
		checkProvidersForFirstStart = func(bool) ([]canvasapi.ProviderVersionInfo, error) {
			cancel()
			return []canvasapi.ProviderVersionInfo{
				{Provider: "claude", Installed: false},
			}, nil
		}
		installProviderForFirstStart = func(string) (canvasapi.ProviderActionResult, error) {
			t.Fatal("install should not run after context cancellation")
			return canvasapi.ProviderActionResult{}, nil
		}
		initProvidersFirstStart(ctx, dir)
		if _, err := os.Stat(filepath.Join(dir, providersInitializedMarker)); !os.IsNotExist(err) {
			t.Fatalf("marker written after context cancellation")
		}
	})

	t.Run("all up to date writes marker without installs", func(t *testing.T) {
		dir := t.TempDir()
		checkProvidersForFirstStart = func(bool) ([]canvasapi.ProviderVersionInfo, error) {
			return []canvasapi.ProviderVersionInfo{
				{Provider: "claude", Installed: true, UpdateAvailable: false},
				{Provider: "acp", Installed: false},
			}, nil
		}
		installProviderForFirstStart = func(string) (canvasapi.ProviderActionResult, error) {
			t.Fatal("install should not run when all managed providers are up to date")
			return canvasapi.ProviderActionResult{}, nil
		}
		initProvidersFirstStart(context.Background(), dir)
		if _, err := os.Stat(filepath.Join(dir, providersInitializedMarker)); err != nil {
			t.Fatalf("expected marker when all providers up to date: %v", err)
		}
	})
}

// TestDetectToolsChromiumViaPlaywrightBrowsersPath: a stub Chromium under
// PLAYWRIGHT_BROWSERS_PATH counts as "chromium" even when PATH has no chromium.
func TestDetectToolsChromiumViaPlaywrightBrowsersPath(t *testing.T) {
	emptyPath := t.TempDir()
	t.Setenv("PATH", emptyPath)

	base := t.TempDir()
	stub := filepath.Join(base, "chromium-1200", "chrome-linux", "chrome")
	if err := os.MkdirAll(filepath.Dir(stub), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(stub, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PLAYWRIGHT_BROWSERS_PATH", base)

	got := detectTools([]string{"chromium"})
	if len(got) != 1 || got[0] != "chromium" {
		t.Fatalf("detectTools([chromium]) = %v, want [chromium] (stub %s)", got, stub)
	}
}

// TestDetectToolsChromiumEmptyBrowsersPath: an empty PLAYWRIGHT_BROWSERS_PATH
// with no chromium on PATH reports nothing.
func TestDetectToolsChromiumEmptyBrowsersPath(t *testing.T) {
	emptyPath := t.TempDir()
	t.Setenv("PATH", emptyPath)
	t.Setenv("PLAYWRIGHT_BROWSERS_PATH", t.TempDir())

	if got := detectTools([]string{"chromium"}); len(got) != 0 {
		t.Fatalf("detectTools([chromium]) = %v, want []", got)
	}
}

// TestDoctorToolsIncludesSandboxTools guards the Component 2 probe order.
func TestDoctorToolsIncludesSandboxTools(t *testing.T) {
	want := []string{"git", "gh", "go", "node", "bun", "python3", "uv", "playwright", "playwright-mcp", "chromium", "Xvfb", "t3", "rex", "docker"}
	if !reflect.DeepEqual(doctorTools, want) {
		t.Fatalf("doctorTools = %v, want %v", doctorTools, want)
	}
}
