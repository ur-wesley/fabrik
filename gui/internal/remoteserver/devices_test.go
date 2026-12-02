package remoteserver

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"
)

const testDeviceID = "7f0c1d52-3a4b-4c8e-9d10-2b6f5e7a8c9d"

// bumpMtime moves a file's mtime forward so reload detection does not depend
// on the filesystem's timestamp resolution.
func bumpMtime(t *testing.T, path string) {
	t.Helper()
	future := time.Now().Add(time.Minute)
	if err := os.Chtimes(path, future, future); err != nil {
		t.Fatal(err)
	}
}

func mustOpenDevices(t *testing.T, dir string) *DeviceStore {
	t.Helper()
	store, err := OpenDeviceStore(dir)
	if err != nil {
		t.Fatalf("OpenDeviceStore: %v", err)
	}
	return store
}

func TestDeviceIDValidation(t *testing.T) {
	store := mustOpenDevices(t, t.TempDir())
	for _, id := range []string{"", "has space", "bad/slash", "dot.id", "uuid_underscore", strings.Repeat("a", 65)} {
		if _, _, err := store.add("laptop", id); !errors.Is(err, ErrPairInvalid) {
			t.Errorf("add(id=%q) err = %v, want ErrPairInvalid", id, err)
		}
	}
	if _, _, err := store.add("laptop", strings.Repeat("a", 64)); err != nil {
		t.Errorf("64-char id rejected: %v", err)
	}
}

func TestDeviceNameValidation(t *testing.T) {
	store := mustOpenDevices(t, t.TempDir())
	for _, name := range []string{"", "   ", "\x00\x01\x07", strings.Repeat("n", 65)} {
		if _, _, err := store.add(name, testDeviceID); !errors.Is(err, ErrPairInvalid) {
			t.Errorf("add(name=%q) err = %v, want ErrPairInvalid", name, err)
		}
	}
	_, dev, err := store.add("  My\tLaptop\n ", testDeviceID)
	if err != nil {
		t.Fatalf("add: %v", err)
	}
	if dev.Name != "MyLaptop" {
		t.Fatalf("name = %q, want %q (trimmed, control chars stripped)", dev.Name, "MyLaptop")
	}
}

func TestVerifyToken(t *testing.T) {
	dir := t.TempDir()
	store := mustOpenDevices(t, dir)
	token, _, err := store.add("laptop", testDeviceID)
	if err != nil {
		t.Fatalf("add: %v", err)
	}
	if !strings.HasPrefix(token, "fbt_") {
		t.Fatalf("token %q lacks fbt_ prefix", token)
	}
	// 32 bytes base64url without padding is 43 chars, plus the 4-char prefix.
	if len(token) != 47 {
		t.Fatalf("token length = %d, want 47", len(token))
	}

	got, ok := store.Verify(token)
	if !ok || got.ID != testDeviceID {
		t.Fatalf("Verify(valid) = (%+v, %v), want device %s", got, ok, testDeviceID)
	}

	last := token[len(token)-1]
	altered := token[:len(token)-1] + "A"
	if last == 'A' {
		altered = token[:len(token)-1] + "B"
	}
	if _, ok := store.Verify(altered); ok {
		t.Fatal("token with altered last char verified")
	}
	if _, ok := store.Verify(strings.TrimPrefix(token, "fbt_")); ok {
		t.Fatal("token without fbt_ prefix verified")
	}
	if _, ok := store.Verify(""); ok {
		t.Fatal("empty token verified")
	}

	raw, err := os.ReadFile(filepath.Join(dir, "devices.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), token) {
		t.Fatal("devices.json contains the plaintext token")
	}
}

func TestRepairReplacesToken(t *testing.T) {
	store := mustOpenDevices(t, t.TempDir())
	oldToken, _, err := store.add("laptop", testDeviceID)
	if err != nil {
		t.Fatal(err)
	}
	newToken, _, err := store.add("laptop", testDeviceID)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := store.Verify(oldToken); ok {
		t.Fatal("old token still verifies after re-pair")
	}
	if _, ok := store.Verify(newToken); !ok {
		t.Fatal("new token does not verify after re-pair")
	}
	if n := len(store.List()); n != 1 {
		t.Fatalf("List() has %d devices after re-pair, want 1", n)
	}
}

func TestRevokeReloads(t *testing.T) {
	dir := t.TempDir()
	first := mustOpenDevices(t, dir)
	token, _, err := first.add("laptop", testDeviceID)
	if err != nil {
		t.Fatal(err)
	}
	second := mustOpenDevices(t, dir)
	if err := second.Revoke(testDeviceID); err != nil {
		t.Fatalf("Revoke: %v", err)
	}
	bumpMtime(t, filepath.Join(dir, "devices.json"))

	if _, ok := first.Verify(token); ok {
		t.Fatal("revoked token still verifies in the first instance")
	}
	if err := second.Revoke(testDeviceID); !errors.Is(err, ErrUnknownDevice) {
		t.Fatalf("second Revoke err = %v, want ErrUnknownDevice", err)
	}
}

func TestReloadOnMtimeChangeSameSize(t *testing.T) {
	dir := t.TempDir()
	first := mustOpenDevices(t, dir)
	oldToken, _, err := first.add("laptop", testDeviceID)
	if err != nil {
		t.Fatal(err)
	}
	second := mustOpenDevices(t, dir)
	newToken, _, err := second.add("laptop", testDeviceID)
	if err != nil {
		t.Fatal(err)
	}
	bumpMtime(t, filepath.Join(dir, "devices.json"))

	if _, ok := first.Verify(oldToken); ok {
		t.Fatal("stale token verifies after another instance re-paired the device")
	}
	if _, ok := first.Verify(newToken); !ok {
		t.Fatal("fresh token does not verify in the first instance after reload")
	}
}

func TestTouchUpdatesLastSeen(t *testing.T) {
	store := mustOpenDevices(t, t.TempDir())
	if _, _, err := store.add("laptop", testDeviceID); err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 12, 1, 9, 30, 0, 0, time.UTC)
	store.Touch(testDeviceID, "100.64.1.2", at)

	devs := store.List()
	if len(devs) != 1 {
		t.Fatalf("List() len = %d, want 1", len(devs))
	}
	if devs[0].LastIP != "100.64.1.2" || !devs[0].LastSeenAt.Equal(at) {
		t.Fatalf("after Touch: last_ip=%q last_seen_at=%v", devs[0].LastIP, devs[0].LastSeenAt)
	}
}

func TestListOmitsTokenHash(t *testing.T) {
	store := mustOpenDevices(t, t.TempDir())
	if _, _, err := store.add("laptop", testDeviceID); err != nil {
		t.Fatal(err)
	}
	out, err := json.Marshal(store.List())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(out), "token_hash") || strings.Contains(string(out), "fbt_") {
		t.Fatalf("List output leaks token material: %s", out)
	}
}

func TestRevokeUnknownDevice(t *testing.T) {
	store := mustOpenDevices(t, t.TempDir())
	if err := store.Revoke(testDeviceID); !errors.Is(err, ErrUnknownDevice) {
		t.Fatalf("Revoke(unknown) err = %v, want ErrUnknownDevice", err)
	}
}

func TestDeviceFileModes(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("file modes are not meaningful on Windows")
	}
	dir := filepath.Join(t.TempDir(), "server")
	store := mustOpenDevices(t, dir)
	if _, _, err := store.add("laptop", testDeviceID); err != nil {
		t.Fatal(err)
	}
	dirInfo, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := dirInfo.Mode().Perm(); got != 0o700 {
		t.Errorf("dir mode = %o, want 700", got)
	}
	fileInfo, err := os.Stat(filepath.Join(dir, "devices.json"))
	if err != nil {
		t.Fatal(err)
	}
	if got := fileInfo.Mode().Perm(); got != 0o600 {
		t.Errorf("devices.json mode = %o, want 600", got)
	}
}

func TestCorruptDevicesFileNeverOverwritten(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "devices.json")
	store := mustOpenDevices(t, dir)
	token, _, err := store.add("laptop", testDeviceID)
	if err != nil {
		t.Fatal(err)
	}
	valid, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	garbage := []byte("{not json")
	if err := os.WriteFile(path, garbage, 0o600); err != nil {
		t.Fatal(err)
	}
	bumpMtime(t, path)

	if _, ok := store.Verify(token); ok {
		t.Fatal("Verify succeeded against an unparseable devices.json")
	}
	if _, _, err := store.add("phone", "11111111-2222-4333-8444-555555555555"); err == nil {
		t.Fatal("add succeeded against an unparseable devices.json")
	}
	if err := store.Revoke(testDeviceID); err == nil {
		t.Fatal("Revoke succeeded against an unparseable devices.json")
	}
	store.Touch(testDeviceID, "10.0.0.9", time.Now())

	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(garbage) {
		t.Fatalf("unparseable devices.json was overwritten: %q", got)
	}

	// Once the file is valid again, the store recovers without a reopen.
	if err := os.WriteFile(path, valid, 0o600); err != nil {
		t.Fatal(err)
	}
	bumpMtime(t, path)
	if _, ok := store.Verify(token); !ok {
		t.Fatal("store did not recover after devices.json became valid again")
	}
}

func TestTouchThrottled(t *testing.T) {
	dir := t.TempDir()
	store := mustOpenDevices(t, dir)
	if _, _, err := store.add("laptop", testDeviceID); err != nil {
		t.Fatal(err)
	}
	t0 := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	lastSeen := func() (time.Time, string) {
		d := mustOpenDevices(t, dir).List()[0]
		return d.LastSeenAt, d.LastIP
	}

	store.Touch(testDeviceID, "10.0.0.5", t0)
	store.Touch(testDeviceID, "10.0.0.5", t0.Add(10*time.Second))
	if at, ip := lastSeen(); !at.Equal(t0) || ip != "10.0.0.5" {
		t.Fatalf("touch within 60s wrote through: at=%v ip=%q", at, ip)
	}

	store.Touch(testDeviceID, "10.0.0.6", t0.Add(20*time.Second))
	if at, ip := lastSeen(); !at.Equal(t0.Add(20*time.Second)) || ip != "10.0.0.6" {
		t.Fatalf("IP change did not write through: at=%v ip=%q", at, ip)
	}

	store.Touch(testDeviceID, "10.0.0.6", t0.Add(90*time.Second))
	if at, _ := lastSeen(); !at.Equal(t0.Add(90 * time.Second)) {
		t.Fatalf("touch older than 60s did not write through: at=%v", at)
	}
}

// TestRevokedDeviceNotResurrectedByTouch: the CLI revokes while the server holds
// the device; the server's Touch with a changed IP must not write the stale copy back.
func TestRevokedDeviceNotResurrectedByTouch(t *testing.T) {
	dir := t.TempDir()
	server := mustOpenDevices(t, dir)
	token, _, err := server.add("laptop", testDeviceID)
	if err != nil {
		t.Fatal(err)
	}
	cli := mustOpenDevices(t, dir)
	if err := cli.Revoke(testDeviceID); err != nil {
		t.Fatalf("CLI Revoke: %v", err)
	}
	server.Touch(testDeviceID, "10.0.9.9", time.Now())

	fresh := mustOpenDevices(t, dir)
	if _, ok := fresh.Verify(token); ok {
		t.Fatal("revoked token verifies in a fresh instance after server Touch")
	}
	if _, ok := server.Verify(token); ok {
		t.Fatal("revoked token verifies in the server instance after Touch")
	}
}

// TestTouchReloadsUnderLockWhenStampMatches simulates a stale cache whose stamp
// still matches the file (same mtime and size). Only a forced reload inside the
// file lock can see the revoke.
func TestTouchReloadsUnderLockWhenStampMatches(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "devices.json")
	server := mustOpenDevices(t, dir)
	token, _, err := server.add("laptop", testDeviceID)
	if err != nil {
		t.Fatal(err)
	}
	stale := append([]Device(nil), server.devices...)
	cli := mustOpenDevices(t, dir)
	if err := cli.Revoke(testDeviceID); err != nil {
		t.Fatal(err)
	}
	// Pretend the server's cache is current: stale devices, stamp of the new file.
	stamp, err := statStamp(path)
	if err != nil {
		t.Fatal(err)
	}
	server.mu.Lock()
	server.devices = stale
	server.stamp = stamp
	server.mu.Unlock()

	server.Touch(testDeviceID, "10.0.9.9", time.Now())

	if _, ok := mustOpenDevices(t, dir).Verify(token); ok {
		t.Fatal("Touch wrote a stale device list back over a revoke")
	}
}

func TestLegacyDeviceLoadsAsFull(t *testing.T) {
	dir := t.TempDir()
	token := "fbt_legacy-token"
	legacy := `{"devices":[{"id":"legacy-dev","name":"Old","token_hash":"` + sha256Hex(token) + `","created_at":"2025-01-01T00:00:00Z","last_seen_at":"2025-01-01T00:00:00Z","last_ip":""}]}`
	path := filepath.Join(dir, devicesFileName)
	if err := os.WriteFile(path, []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}
	store := mustOpenDevices(t, dir)
	dev, found, err := store.Lookup(token)
	if err != nil || !found {
		t.Fatalf("Lookup = found %v, err %v", found, err)
	}
	if got := dev.EffectivePermissions().Preset; got != "full" {
		t.Fatalf("legacy preset = %q, want full", got)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != legacy {
		t.Fatal("opening a legacy devices.json rewrote it")
	}
}

func TestSetPermissionsPersistsAcrossReload(t *testing.T) {
	dir := t.TempDir()
	store := mustOpenDevices(t, dir)
	if _, _, err := store.add("laptop", testDeviceID); err != nil {
		t.Fatalf("add: %v", err)
	}
	view, err := PresetPermissions("view")
	if err != nil {
		t.Fatal(err)
	}
	pub, err := store.SetPermissions(testDeviceID, view)
	if err != nil {
		t.Fatalf("SetPermissions: %v", err)
	}
	if pub.Permissions.Preset != "view" {
		t.Fatalf("returned preset = %q, want view", pub.Permissions.Preset)
	}
	reopened := mustOpenDevices(t, dir)
	list := reopened.List()
	if len(list) != 1 || list[0].Permissions.Preset != "view" {
		t.Fatalf("after reload List = %+v, want one device with view preset", list)
	}
}

func TestNewDeviceGetsWorkPreset(t *testing.T) {
	store := mustOpenDevices(t, t.TempDir())
	if _, _, err := store.add("laptop", testDeviceID); err != nil {
		t.Fatalf("add: %v", err)
	}
	list := store.List()
	if len(list) != 1 || list[0].Permissions.Preset != "work" {
		t.Fatalf("new device List = %+v, want work preset", list)
	}
}

func TestSetPermissionsUnknownDevice(t *testing.T) {
	store := mustOpenDevices(t, t.TempDir())
	work, err := PresetPermissions("work")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.SetPermissions("missing", work); !errors.Is(err, ErrUnknownDevice) {
		t.Fatalf("SetPermissions(unknown) err = %v, want ErrUnknownDevice", err)
	}
}

func TestEffectivePermissionsReturnsCopies(t *testing.T) {
	store := mustOpenDevices(t, t.TempDir())
	if _, _, err := store.add("laptop", testDeviceID); err != nil {
		t.Fatalf("add: %v", err)
	}
	custom, err := Permissions{Projects: []string{filepath.Join(t.TempDir(), "repo")}, Caps: []Capability{CapChat}}.Normalize()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.SetPermissions(testDeviceID, custom); err != nil {
		t.Fatalf("SetPermissions: %v", err)
	}
	store.mu.Lock()
	stored := store.devices[0]
	store.mu.Unlock()

	got := stored.EffectivePermissions()
	wantCaps := append([]Capability(nil), got.Caps...)
	wantProjects := append([]string(nil), got.Projects...)
	got.Caps[0] = CapMachineSetup
	got.Projects[0] = "/mutated"

	again := stored.EffectivePermissions()
	if !reflect.DeepEqual(again.Caps, wantCaps) || !reflect.DeepEqual(again.Projects, wantProjects) {
		t.Fatalf("stored permissions changed after mutating a returned copy: caps %v projects %v", again.Caps, again.Projects)
	}
}
