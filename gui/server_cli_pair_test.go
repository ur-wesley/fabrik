//go:build headless

package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/ur-wesley/fabrik/gui/internal/remoteclient"
	"github.com/ur-wesley/fabrik/gui/internal/remoteserver"
)

// cliPairResolver satisfies remoteserver.Deps.Resolver for the pairing-only test server.
type cliPairResolver struct{}

func (cliPairResolver) RepoFor(remoteserver.ResourceKind, string) (string, error) {
	return "", errors.New("no resources in the pairing test server")
}

// startCLIPairServer serves a live remoteserver with headless pairing and control IPC on
// a loopback listener, rooted in dir.
func startCLIPairServer(t *testing.T, dir string, approver remoteserver.Approver) (*remoteserver.Server, string) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	root := t.TempDir()
	deps := remoteserver.Deps{
		Dispatcher:           remoteserver.NewDispatcher(map[string]any{}, nil),
		Broadcaster:          remoteserver.NewBroadcaster(100, time.Minute),
		AppVersion:           "test",
		Access:               remoteserver.AccessTable{},
		Resolver:             cliPairResolver{},
		Approver:             approver,
		HeadlessPairWithCode: true,
		EnableControlIPC:     true,
		ConsolePairPreset:    "work",
	}
	srv, err := remoteserver.New(dir, remoteserver.Config{Addr: addr, Roots: []string{root}}, deps)
	if err != nil {
		_ = ln.Close()
		t.Fatalf("remoteserver.New: %v", err)
	}
	if err := srv.Serve(context.Background(), ln); err != nil {
		t.Fatalf("Serve: %v", err)
	}
	t.Cleanup(func() { _ = srv.Close() })
	return srv, addr
}

// waitFor polls cond until it is true or the deadline expires.
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func TestHeadlessConsoleApproverPrintsRequest(t *testing.T) {
	var buf bytes.Buffer
	appr := newHeadlessConsoleApprover(&buf, "full", true)
	expires := time.Date(2026, 12, 1, 12, 10, 0, 0, time.UTC)
	appr.PairRequested(remoteserver.PairApprovalRequest{
		DeviceName: "Pixel 9",
		IP:         "100.64.0.7",
		Code:       "482 913",
		ShortCode:  "739-418",
		PairLink:   "fabrik://pair?u=wss%3A%2F%2F100.64.0.7%3A7420&fp=abc&c=fbk-xyz",
		ExpiresAt:  expires,
	})
	got := buf.String()
	wants := []string{
		"[pair] Pixel 9 (100.64.0.7) requested pairing\n",
		"[pair] SAS code:   482 913  (press y to allow, n to deny, or run: fabrik-server approve 482913)\n",
		"[pair] Short code: 739-418  (enter on phone if console is read-only)\n",
		"[pair] Pair link:  fabrik://pair?u=wss%3A%2F%2F100.64.0.7%3A7420&fp=abc&c=fbk-xyz\n",
		"[pair] Expires:    " + expires.Local().Format(time.DateTime) + " (preset: full)\n",
	}
	for _, want := range wants {
		if !strings.Contains(got, want) {
			t.Fatalf("approver output missing %q:\n%s", want, got)
		}
	}
	if !strings.ContainsAny(got, "▀▄█") {
		t.Fatalf("approver output has no QR code:\n%s", got)
	}
}

func TestHeadlessConsoleApproverNoQR(t *testing.T) {
	var buf bytes.Buffer
	appr := newHeadlessConsoleApprover(&buf, "work", false)
	appr.PairRequested(remoteserver.PairApprovalRequest{
		DeviceName: "Pixel 9",
		IP:         "100.64.0.7",
		Code:       "482 913",
		ShortCode:  "739-418",
		PairLink:   "fabrik://pair?u=wss%3A%2F%2F100.64.0.7%3A7420&fp=abc&c=fbk-xyz",
		ExpiresAt:  time.Now(),
	})
	got := buf.String()
	if strings.ContainsAny(got, "▀▄█") {
		t.Fatalf("QR rendered when disabled:\n%s", got)
	}
	if lines := strings.Count(got, "\n"); lines != 5 {
		t.Fatalf("lines = %d, want 5:\n%s", lines, got)
	}
}

func TestQRDisabledByEnv(t *testing.T) {
	for _, v := range []string{"1", "true", "TRUE", " true "} {
		t.Setenv("FABRIK_SERVER_NO_QR", v)
		if !qrDisabledByEnv() {
			t.Fatalf("qrDisabledByEnv() with %q = false, want true", v)
		}
	}
	for _, v := range []string{"", "0", "false", "no"} {
		t.Setenv("FABRIK_SERVER_NO_QR", v)
		if qrDisabledByEnv() {
			t.Fatalf("qrDisabledByEnv() with %q = true, want false", v)
		}
	}
}

// TestInteractiveApprovalVariants drives runApprovalLoop against a live server for each
// supported y/n line form.
func TestInteractiveApprovalVariants(t *testing.T) {
	cases := []struct {
		name    string
		line    func(sas string) string
		allow   bool
		preset  string
		device  string
		display string
	}{
		{"y sole", func(string) string { return "y\n" }, true, "work", "dev-y", "[pair] Approved Laptop ("},
		{"yes sole", func(string) string { return "yes\n" }, true, "work", "dev-yes", "[pair] Approved Laptop ("},
		{"y sas", func(sas string) string { return "y " + strings.ReplaceAll(sas, " ", "") + "\n" }, true, "work", "dev-y-sas", "[pair] Approved Laptop ("},
		{"approve sas", func(sas string) string { return "approve " + sas + "\n" }, true, "full", "dev-approve", "[pair] Approved Laptop ("},
		{"n sole", func(string) string { return "n\n" }, false, "work", "dev-n", "[pair] Denied Laptop ("},
		{"n sas", func(sas string) string { return "n " + sas + "\n" }, false, "work", "dev-n-sas", "[pair] Denied Laptop ("},
		{"deny sas", func(sas string) string { return "deny " + strings.ReplaceAll(sas, " ", "") + "\n" }, false, "work", "dev-deny", "[pair] Denied Laptop ("},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := setupServerCLI(t)
			var approverOut syncBuffer
			appr := newHeadlessConsoleApprover(&approverOut, tc.preset, false)
			_, addr := startCLIPairServer(t, dir, appr)
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()

			pending, err := remoteclient.StartApproval(ctx, "https://"+addr, "Laptop", tc.device)
			if err != nil {
				t.Fatalf("StartApproval: %v", err)
			}
			waitFor(t, "approver request output", func() bool {
				return strings.Contains(approverOut.String(), "requested pairing")
			})

			var out bytes.Buffer
			runApprovalLoop(ctx, strings.NewReader(tc.line(pending.Code())), &out, dir, tc.preset)
			got := out.String()
			if !strings.Contains(got, tc.display) {
				t.Fatalf("loop output = %q, want prefix %q", got, tc.display)
			}
			if !strings.Contains(got, "("+pending.Code()+")") {
				t.Fatalf("loop output = %q, want SAS %q", got, pending.Code())
			}

			res, err := pending.Wait(ctx)
			if tc.allow {
				if err != nil {
					t.Fatalf("Wait after approve: %v", err)
				}
				if !strings.HasPrefix(res.Token, "fbt_") || res.ServerID == "" {
					t.Fatalf("Wait result = %+v", res)
				}
				if !strings.Contains(got, "with preset "+tc.preset) {
					t.Fatalf("approve output = %q, want preset %q", got, tc.preset)
				}
			} else {
				if !errors.Is(err, remoteclient.ErrApprovalDenied) {
					t.Fatalf("Wait after deny err = %v, want ErrApprovalDenied", err)
				}
				if res.Token != "" {
					t.Fatalf("denied request returned a token: %+v", res)
				}
			}
		})
	}
}

func TestInteractiveApprovalNoPendingDoesNothing(t *testing.T) {
	dir := setupServerCLI(t)
	appr := newHeadlessConsoleApprover(io.Discard, "work", false)
	startCLIPairServer(t, dir, appr)
	var out bytes.Buffer
	runApprovalLoop(context.Background(), strings.NewReader("y\n"), &out, dir, "work")
	if out.Len() != 0 {
		t.Fatalf("output with no pending requests = %q, want empty", out.String())
	}
}

// TestCLIApproveAndDeny exercises fabrik-server approve --list, approve by SAS, approve
// the sole pending request, and deny against a live server with control IPC.
func TestCLIApproveAndDeny(t *testing.T) {
	dir := setupServerCLI(t)
	var approverOut syncBuffer
	appr := newHeadlessConsoleApprover(&approverOut, "work", false)
	srv, addr := startCLIPairServer(t, dir, appr)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	// --list shows the pending request with SAS, device name and IP.
	pending, err := remoteclient.StartApproval(ctx, "https://"+addr, "Pixel 9", "dev-cli-1")
	if err != nil {
		t.Fatalf("StartApproval: %v", err)
	}
	waitFor(t, "approver output", func() bool {
		return strings.Contains(approverOut.String(), "requested pairing")
	})
	out, errOut := captureCLI(t)
	if code := runServerCLI([]string{"approve", "--list"}); code != 0 {
		t.Fatalf("approve --list exit = %d, stderr = %s", code, errOut.String())
	}
	listOut := out.String()
	for _, want := range []string{"SAS", "DEVICE", "IP", "EXPIRES", pending.Code(), "Pixel 9", "127.0.0.1"} {
		if !strings.Contains(listOut, want) {
			t.Fatalf("approve --list output missing %q:\n%s", want, listOut)
		}
	}

	// Approve by SAS code with an explicit preset.
	out, errOut = captureCLI(t)
	if code := runServerCLI([]string{"approve", "--preset", "view", pending.Code()}); code != 0 {
		t.Fatalf("approve by SAS exit = %d, stderr = %s", code, errOut.String())
	}
	if got := out.String(); !strings.Contains(got, "Approved Pixel 9") || !strings.Contains(got, "with preset view") {
		t.Fatalf("approve output = %q", got)
	}
	res, err := pending.Wait(ctx)
	if err != nil || !strings.HasPrefix(res.Token, "fbt_") {
		t.Fatalf("Wait after approve = %+v, %v", res, err)
	}
	var foundView bool
	for _, d := range srv.Devices() {
		if d.ID == "dev-cli-1" {
			foundView = d.Permissions.Preset == "view"
		}
	}
	if !foundView {
		t.Fatalf("device dev-cli-1 was not created with preset view: %+v", srv.Devices())
	}

	// With a single pending request, approve with no SAS argument.
	pending2, err := remoteclient.StartApproval(ctx, "https://"+addr, "Laptop", "dev-cli-2")
	if err != nil {
		t.Fatalf("StartApproval 2: %v", err)
	}
	out, errOut = captureCLI(t)
	if code := runServerCLI([]string{"approve"}); code != 0 {
		t.Fatalf("approve sole exit = %d, stderr = %s", code, errOut.String())
	}
	if got := out.String(); !strings.Contains(got, "Approved Laptop") || !strings.Contains(got, "with preset work") {
		t.Fatalf("approve sole output = %q", got)
	}
	if _, err := pending2.Wait(ctx); err != nil {
		t.Fatalf("Wait after sole approve: %v", err)
	}

	// Deny by SAS code.
	pending3, err := remoteclient.StartApproval(ctx, "https://"+addr, "Phone", "dev-cli-3")
	if err != nil {
		t.Fatalf("StartApproval 3: %v", err)
	}
	waitFor(t, "approver output 3", func() bool {
		return strings.Contains(approverOut.String(), "Phone (")
	})
	out, errOut = captureCLI(t)
	if code := runServerCLI([]string{"deny", pending3.Code()}); code != 0 {
		t.Fatalf("deny exit = %d, stderr = %s", code, errOut.String())
	}
	if got := out.String(); !strings.Contains(got, "Denied Phone") {
		t.Fatalf("deny output = %q", got)
	}
	if _, err := pending3.Wait(ctx); !errors.Is(err, remoteclient.ErrApprovalDenied) {
		t.Fatalf("Wait after deny err = %v, want ErrApprovalDenied", err)
	}
}

// TestCLIPairShortCodeRedeemsOverPAKE checks that fabrik-server pair prints a short code,
// pair link and QR, and that the printed short code redeems through a live PAKE server.
func TestCLIPairShortCodeRedeemsOverPAKE(t *testing.T) {
	dir := setupServerCLI(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	root := t.TempDir()
	cfg := remoteserver.Config{Addr: addr, Roots: []string{root}}
	if err := remoteserver.SaveConfig(dir, cfg); err != nil {
		t.Fatal(err)
	}
	deps := remoteserver.Deps{
		Dispatcher:        remoteserver.NewDispatcher(map[string]any{}, nil),
		Broadcaster:       remoteserver.NewBroadcaster(100, time.Minute),
		AppVersion:        "test",
		Access:            remoteserver.AccessTable{},
		Resolver:          cliPairResolver{},
		Approver:          newHeadlessConsoleApprover(io.Discard, "work", false),
		EnableControlIPC:  true,
		ConsolePairPreset: "work",
	}
	srv, err := remoteserver.New(dir, cfg, deps)
	if err != nil {
		_ = ln.Close()
		t.Fatalf("remoteserver.New: %v", err)
	}
	if err := srv.Serve(context.Background(), ln); err != nil {
		t.Fatalf("Serve: %v", err)
	}
	t.Cleanup(func() { _ = srv.Close() })

	out, errOut := captureCLI(t)
	if code := runServerCLI([]string{"pair", "--preset", "work"}); code != 0 {
		t.Fatalf("pair exit = %d, stderr = %s", code, errOut.String())
	}
	got := out.String()
	short := cliOutputValue(t, got, "Short code:")
	if _, err := remoteserver.NormalizeShortCode(short); err != nil {
		t.Fatalf("Short code output %q is not a 6-digit code: %v\n%s", short, err, got)
	}
	link := cliOutputValue(t, got, "Pair link:")
	if !strings.HasPrefix(link, "fabrik://pair?") || !strings.Contains(link, "wss%3A%2F%2F"+strings.ReplaceAll(addr, ":", "%3A")) {
		t.Fatalf("Pair link output = %q", link)
	}
	code := cliOutputValue(t, got, "Code:")
	if !strings.HasPrefix(code, "fbk-") {
		t.Fatalf("Code output = %q, want fbk- pair code", code)
	}
	if !strings.ContainsAny(got, "▀▄█") {
		t.Fatalf("pair output has no QR code:\n%s", got)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	res, fp, err := remoteclient.PairWithShortCode(ctx, "https://"+addr, short, "Phone", "dev-pair-pake")
	if err != nil {
		t.Fatalf("PairWithShortCode with printed code: %v", err)
	}
	if fp != srv.Fingerprint() {
		t.Fatalf("fingerprint seen %q, want %q", fp, srv.Fingerprint())
	}
	if !strings.HasPrefix(res.Token, "fbt_") || res.ServerID == "" {
		t.Fatalf("pair result = %+v", res)
	}
	devices := srv.Devices()
	if len(devices) != 1 || devices[0].ID != "dev-pair-pake" || devices[0].Permissions.Preset != "work" {
		t.Fatalf("devices = %+v, want dev-pair-pake with work preset", devices)
	}
	// Redeeming the short code consumes the linked fbk- pair code too.
	store, err := remoteserver.OpenDeviceStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := remoteserver.OpenPairCodes(dir).Redeem(code, "Other", "dev-other", "127.0.0.1", time.Now(), store); !errors.Is(err, remoteserver.ErrPairInvalid) {
		t.Fatalf("linked pair code redeem err = %v, want ErrPairInvalid", err)
	}
}
