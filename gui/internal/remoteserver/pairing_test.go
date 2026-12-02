package remoteserver

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

var pairTestNow = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

func redeemAt(codes *PairCodes, code, ip string, now time.Time, devices *DeviceStore) (string, Device, error) {
	return codes.Redeem(code, "laptop", testDeviceID, ip, now, devices)
}

func TestPairCodeFormat(t *testing.T) {
	codes := OpenPairCodes(t.TempDir())
	code, expires, err := codes.Create(pairTestNow, testWorkPerms(t))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(code, "fbk-") {
		t.Fatalf("code %q lacks fbk- prefix", code)
	}
	body := strings.TrimPrefix(code, "fbk-")
	// 16 bytes in unpadded base32 is 26 characters.
	if len(body) != 26 {
		t.Fatalf("code body length = %d, want 26", len(body))
	}
	for _, r := range body {
		if !(r >= 'a' && r <= 'z') && !(r >= '2' && r <= '7') {
			t.Fatalf("code body %q has non-base32-lowercase rune %q", body, r)
		}
	}
	if want := pairTestNow.Add(10 * time.Minute); !expires.Equal(want) {
		t.Fatalf("expires = %v, want %v", expires, want)
	}
}

func TestPairRedeemOnce(t *testing.T) {
	dir := t.TempDir()
	devices := mustOpenDevices(t, dir)
	codes := OpenPairCodes(dir)
	code, _, err := codes.Create(pairTestNow, testWorkPerms(t))
	if err != nil {
		t.Fatal(err)
	}
	token, dev, err := redeemAt(codes, code, "10.0.0.5", pairTestNow, devices)
	if err != nil {
		t.Fatalf("first redeem: %v", err)
	}
	if !strings.HasPrefix(token, "fbt_") || dev.ID != testDeviceID {
		t.Fatalf("first redeem returned token=%q device=%+v", token, dev)
	}
	if _, _, err := redeemAt(codes, code, "10.0.0.6", pairTestNow, devices); !errors.Is(err, ErrPairInvalid) {
		t.Fatalf("second redeem err = %v, want ErrPairInvalid", err)
	}
}

func TestPairExpires(t *testing.T) {
	dir := t.TempDir()
	devices := mustOpenDevices(t, dir)
	codes := OpenPairCodes(dir)
	code, _, err := codes.Create(pairTestNow, testWorkPerms(t))
	if err != nil {
		t.Fatal(err)
	}
	late := pairTestNow.Add(10*time.Minute + time.Second)
	if _, _, err := redeemAt(codes, code, "10.0.0.5", late, devices); !errors.Is(err, ErrPairInvalid) {
		t.Fatalf("expired redeem err = %v, want ErrPairInvalid", err)
	}
}

func TestPairValidCodeJustBeforeExpiry(t *testing.T) {
	dir := t.TempDir()
	devices := mustOpenDevices(t, dir)
	codes := OpenPairCodes(dir)
	code, _, err := codes.Create(pairTestNow, testWorkPerms(t))
	if err != nil {
		t.Fatal(err)
	}
	almost := pairTestNow.Add(10*time.Minute - time.Second)
	if _, _, err := redeemAt(codes, code, "10.0.0.5", almost, devices); err != nil {
		t.Fatalf("redeem 1s before expiry: %v", err)
	}
}

func TestPairCrossProcess(t *testing.T) {
	dir := t.TempDir()
	devices := mustOpenDevices(t, dir)

	// The CLI process creates the code; the server process redeems it.
	cli := OpenPairCodes(dir)
	code, _, err := cli.Create(pairTestNow, testWorkPerms(t))
	if err != nil {
		t.Fatal(err)
	}
	server := OpenPairCodes(dir)
	if _, _, err := redeemAt(server, code, "10.0.0.5", pairTestNow, devices); err != nil {
		t.Fatalf("cross-process redeem: %v", err)
	}

	// A server that loaded state before the CLI wrote must still see new codes.
	stale := OpenPairCodes(dir)
	if _, _, err := redeemAt(stale, "fbk-wrongwrongwrongwrongwrong", "10.0.0.9", pairTestNow, devices); !errors.Is(err, ErrPairInvalid) {
		t.Fatalf("wrong code err = %v, want ErrPairInvalid", err)
	}
	code2, _, err := cli.Create(pairTestNow, testWorkPerms(t))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := redeemAt(stale, code2, "10.0.0.9", pairTestNow, devices); err != nil {
		t.Fatalf("stale server did not reload the CLI-created code: %v", err)
	}
}

func TestPairPerIPRateLimit(t *testing.T) {
	dir := t.TempDir()
	devices := mustOpenDevices(t, dir)
	codes := OpenPairCodes(dir)
	valid, _, err := codes.Create(pairTestNow, testWorkPerms(t))
	if err != nil {
		t.Fatal(err)
	}

	for i := 0; i < 5; i++ {
		_, _, err := redeemAt(codes, fmt.Sprintf("fbk-wrong%02d", i), "10.0.0.5", pairTestNow, devices)
		if !errors.Is(err, ErrPairInvalid) {
			t.Fatalf("wrong attempt %d err = %v, want ErrPairInvalid", i+1, err)
		}
	}
	if _, _, err := redeemAt(codes, valid, "10.0.0.5", pairTestNow, devices); !errors.Is(err, ErrPairRateLimited) {
		t.Fatalf("6th attempt from blocked IP err = %v, want ErrPairRateLimited", err)
	}
	// A different IP is unaffected.
	if _, _, err := redeemAt(codes, valid, "10.0.0.6", pairTestNow, devices); err != nil {
		t.Fatalf("other IP redeem: %v", err)
	}

	// After 15 minutes the blocked IP may try again with a fresh code.
	later := pairTestNow.Add(15*time.Minute + time.Second)
	fresh, _, err := codes.Create(later, testWorkPerms(t))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := redeemAt(codes, fresh, "10.0.0.5", later, devices); err != nil {
		t.Fatalf("redeem after 15 min block: %v", err)
	}
}

func TestPairGlobalLockdown(t *testing.T) {
	dir := t.TempDir()
	devices := mustOpenDevices(t, dir)
	codes := OpenPairCodes(dir)
	audit, err := OpenAudit(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer audit.Close()
	codes.SetAudit(audit)

	valid, _, err := codes.Create(pairTestNow, testWorkPerms(t))
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 20; i++ {
		ip := fmt.Sprintf("10.0.1.%d", i+1)
		if _, _, err := redeemAt(codes, fmt.Sprintf("fbk-wrong%02d", i), ip, pairTestNow, devices); !errors.Is(err, ErrPairInvalid) {
			t.Fatalf("wrong attempt %d err = %v, want ErrPairInvalid", i+1, err)
		}
	}
	if _, _, err := redeemAt(codes, valid, "10.0.2.1", pairTestNow, devices); !errors.Is(err, ErrPairInvalid) {
		t.Fatalf("valid code after lockdown err = %v, want ErrPairInvalid", err)
	}

	raw, err := os.ReadFile(filepath.Join(dir, "audit.log"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"event":"pair_lockdown"`) {
		t.Fatalf("audit.log has no pair_lockdown event:\n%s", raw)
	}
}

func TestPairVerifiesIssuedToken(t *testing.T) {
	dir := t.TempDir()
	devices := mustOpenDevices(t, dir)
	codes := OpenPairCodes(dir)
	code, _, err := codes.Create(pairTestNow, testWorkPerms(t))
	if err != nil {
		t.Fatal(err)
	}
	token, _, err := redeemAt(codes, code, "10.0.0.5", pairTestNow, devices)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := devices.Verify(token); !ok {
		t.Fatal("token issued by Redeem does not verify")
	}
}

func TestPairCodeNotStoredPlaintext(t *testing.T) {
	dir := t.TempDir()
	codes := OpenPairCodes(dir)
	code, _, err := codes.Create(pairTestNow, testWorkPerms(t))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "pending-pairs.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), code) || strings.Contains(string(raw), strings.TrimPrefix(code, "fbk-")) {
		t.Fatal("pending-pairs.json contains the plaintext pair code")
	}
}

func TestPairExpiredEntriesPurged(t *testing.T) {
	dir := t.TempDir()
	codes := OpenPairCodes(dir)
	if _, _, err := codes.Create(pairTestNow, testWorkPerms(t)); err != nil {
		t.Fatal(err)
	}
	later := pairTestNow.Add(11 * time.Minute)
	if _, _, err := codes.Create(later, testWorkPerms(t)); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "pending-pairs.json"))
	if err != nil {
		t.Fatal(err)
	}
	var file pendingFile
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	if len(file.Pending) != 1 {
		t.Fatalf("pending entries = %d, want 1 (expired purged on save)", len(file.Pending))
	}
}

func TestPairFileModes(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("file modes are not meaningful on Windows")
	}
	dir := filepath.Join(t.TempDir(), "server")
	codes := OpenPairCodes(dir)
	if _, _, err := codes.Create(pairTestNow, testWorkPerms(t)); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(dir, "pending-pairs.json"))
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Fatalf("pending-pairs.json mode = %o, want 600", got)
	}
}

func TestCorruptPendingFileNeverOverwritten(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "pending-pairs.json")
	devices := mustOpenDevices(t, dir)
	codes := OpenPairCodes(dir)
	garbage := []byte("{garbage")
	if err := os.WriteFile(path, garbage, 0o600); err != nil {
		t.Fatal(err)
	}

	if _, _, err := codes.Create(pairTestNow, testWorkPerms(t)); err == nil {
		t.Fatal("Create succeeded against an unparseable pending-pairs.json")
	}
	if _, _, err := redeemAt(codes, "fbk-anything", "10.0.0.5", pairTestNow, devices); err == nil {
		t.Fatal("Redeem succeeded against an unparseable pending-pairs.json")
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(garbage) {
		t.Fatalf("unparseable pending-pairs.json was overwritten: %q", got)
	}
}

func TestRedeemedCodeNotResurrected(t *testing.T) {
	dir := t.TempDir()
	devices := mustOpenDevices(t, dir)
	a := OpenPairCodes(dir)
	b := OpenPairCodes(dir)

	code1, _, err := a.Create(pairTestNow, testWorkPerms(t))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := redeemAt(b, code1, "10.0.4.1", pairTestNow, devices); err != nil {
		t.Fatalf("redeem via instance B: %v", err)
	}
	// A still caches code1 in memory; its next write must not bring it back.
	if _, _, err := a.Create(pairTestNow, testWorkPerms(t)); err != nil {
		t.Fatal(err)
	}
	if _, _, err := redeemAt(a, code1, "10.0.4.2", pairTestNow, devices); !errors.Is(err, ErrPairInvalid) {
		t.Fatalf("consumed code resurrected: err = %v, want ErrPairInvalid", err)
	}
}

// TestConcurrentRedeemSingleWinner covers the case where many clients race
// to redeem the same code. Exactly one may succeed.
func TestConcurrentRedeemSingleWinner(t *testing.T) {
	dir := t.TempDir()
	devices := mustOpenDevices(t, dir)
	code, _, err := OpenPairCodes(dir).Create(pairTestNow, testWorkPerms(t))
	if err != nil {
		t.Fatal(err)
	}

	const n = 10
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			codes := OpenPairCodes(dir) // separate instance, like a second process
			ip := fmt.Sprintf("10.0.3.%d", i+1)
			_, _, errs[i] = codes.Redeem(code, "laptop", testDeviceID, ip, pairTestNow, devices)
		}(i)
	}
	wg.Wait()

	wins := 0
	for i, err := range errs {
		switch {
		case err == nil:
			wins++
		case errors.Is(err, ErrPairInvalid):
		default:
			t.Errorf("goroutine %d: unexpected error %v", i, err)
		}
	}
	if wins != 1 {
		t.Fatalf("successful redeems = %d, want exactly 1", wins)
	}
}

// testWorkPerms returns the work preset, the permissions a pair code carries when the caller chooses none.
func testWorkPerms(t *testing.T) Permissions {
	t.Helper()
	p, err := PresetPermissions("work")
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestPairRedeemStoresRequestedPermissions(t *testing.T) {
	dir := t.TempDir()
	codes := OpenPairCodes(dir)
	view, err := PresetPermissions("view")
	if err != nil {
		t.Fatal(err)
	}
	code, _, err := codes.Create(pairTestNow, view)
	if err != nil {
		t.Fatal(err)
	}
	devices := mustOpenDevices(t, dir)
	if _, _, err := redeemAt(codes, code, "10.0.4.1", pairTestNow, devices); err != nil {
		t.Fatal(err)
	}
	list := devices.List()
	if len(list) != 1 || list[0].Permissions.Preset != "view" || capsString(list[0].Permissions.Caps) != "view" {
		t.Fatalf("stored permissions = %+v, want view preset", list)
	}
}

func TestPairPendingWithoutPermissionsRedeemsAsWork(t *testing.T) {
	dir := t.TempDir()
	// A pending entry written before permissions existed has no "permissions" key.
	code := "fbk-legacyentry"
	raw := fmt.Sprintf(`{"pending":[{"hash":%q,"expires_at":%q}]}`,
		sha256Hex(code), pairTestNow.Add(time.Minute).Format(time.RFC3339Nano))
	if err := os.WriteFile(filepath.Join(dir, pendingPairsFileName), []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	devices := mustOpenDevices(t, dir)
	if _, _, err := redeemAt(OpenPairCodes(dir), code, "10.0.4.2", pairTestNow, devices); err != nil {
		t.Fatal(err)
	}
	list := devices.List()
	if len(list) != 1 || list[0].Permissions.Preset != "work" {
		t.Fatalf("legacy pending entry stored %+v, want work preset", list)
	}
}
