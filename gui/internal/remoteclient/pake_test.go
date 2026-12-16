package remoteclient

import (
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ur-wesley/fabrik/gui/internal/remoteserver"
)

// shortCodeWorkPerms returns the work preset for short code creation.
func shortCodeWorkPerms(t *testing.T) remoteserver.Permissions {
	t.Helper()
	perms, err := remoteserver.PresetPermissions("work")
	if err != nil {
		t.Fatal(err)
	}
	return perms
}

// newShortCodeServer starts a live remoteserver on loopback rooted in its own temp
// dir and returns the server, its address and the dir holding pending-pairs.json.
func newShortCodeServer(t *testing.T) (*remoteserver.Server, string, string) {
	t.Helper()
	dir := t.TempDir()
	ln := listenLoopback(t)
	srv := serveOn(t, dir, t.TempDir(), ln, nil, "2.1.0")
	return srv, ln.Addr().String(), dir
}

// createTestShortCode writes a wildcard 6-digit PAKE short code into dir.
func createTestShortCode(t *testing.T, dir string) string {
	t.Helper()
	short, _, err := remoteserver.OpenPairCodes(dir).CreateShortCode(time.Now(), shortCodeWorkPerms(t), "")
	if err != nil {
		t.Fatalf("CreateShortCode: %v", err)
	}
	return short
}

// otherShortCode returns a valid 6-digit short code different from good.
func otherShortCode(t *testing.T, good string) string {
	t.Helper()
	norm, err := remoteserver.NormalizeShortCode(good)
	if err != nil {
		t.Fatal(err)
	}
	for _, digits := range []string{"000000", "111111", "222222", "333333", "999999"} {
		if digits != norm {
			return digits[:3] + "-" + digits[3:]
		}
	}
	t.Fatal("no alternate short code available")
	return ""
}

func TestPairWithShortCodeHappy(t *testing.T) {
	srv, addr, dir := newShortCodeServer(t)
	short := createTestShortCode(t, dir)
	ctx := approvalTestCtx(t)

	// Spaces instead of the dash exercise NormalizeShortCode.
	spaced := strings.ReplaceAll(short, "-", " ")
	res, fp, err := PairWithShortCode(ctx, "https://"+addr, spaced, "Laptop", "dev-pake-1")
	if err != nil {
		t.Fatalf("PairWithShortCode: %v", err)
	}
	if fp != srv.Fingerprint() {
		t.Fatalf("fingerprint seen %q, want server fingerprint", fp)
	}
	if !strings.HasPrefix(res.Token, "fbt_") || res.ServerID == "" {
		t.Fatalf("result = %+v", res)
	}
	devices := srv.Devices()
	if len(devices) != 1 || devices[0].ID != "dev-pake-1" || devices[0].Name != "Laptop" {
		t.Fatalf("devices = %+v, want dev-pake-1 Laptop", devices)
	}
	if devices[0].Permissions.Preset != "work" {
		t.Fatalf("device preset = %q, want work", devices[0].Permissions.Preset)
	}
}

func TestPairWithShortCodeWrongCode(t *testing.T) {
	srv, addr, dir := newShortCodeServer(t)
	short := createTestShortCode(t, dir)
	ctx := approvalTestCtx(t)

	res, _, err := PairWithShortCode(ctx, "https://"+addr, otherShortCode(t, short), "Laptop", "dev-pake-wrong")
	if !errors.Is(err, ErrPairCodeInvalid) {
		t.Fatalf("PairWithShortCode err = %v, want ErrPairCodeInvalid", err)
	}
	if res.Token != "" || res.ServerID != "" {
		t.Fatalf("credentials returned on wrong code: %+v", res)
	}
	if len(srv.Devices()) != 0 {
		t.Fatalf("devices = %+v, want none", srv.Devices())
	}
}

func TestPairWithShortCodeBurnsAfterThreeFailures(t *testing.T) {
	srv, addr, dir := newShortCodeServer(t)
	short := createTestShortCode(t, dir)
	bad := otherShortCode(t, short)
	ctx := approvalTestCtx(t)

	for i := 0; i < 3; i++ {
		res, _, err := PairWithShortCode(ctx, "https://"+addr, bad, "Laptop", "dev-pake-burn")
		if !errors.Is(err, ErrPairCodeInvalid) {
			t.Fatalf("attempt %d err = %v, want ErrPairCodeInvalid", i+1, err)
		}
		if res.Token != "" {
			t.Fatalf("attempt %d returned a token", i+1)
		}
	}
	if _, err := remoteserver.OpenPairCodes(dir).FindShortCode(time.Now(), "dev-pake-burn"); !errors.Is(err, remoteserver.ErrPairInvalid) {
		t.Fatalf("short code still active after 3 failures: %v", err)
	}
	// Even the right code no longer starts a PAKE session once burned.
	if _, _, err := PairWithShortCode(ctx, "https://"+addr, short, "Laptop", "dev-pake-burn"); !errors.Is(err, ErrPairCodeInvalid) {
		t.Fatalf("valid code after burn err = %v, want ErrPairCodeInvalid", err)
	}
	if len(srv.Devices()) != 0 {
		t.Fatalf("devices = %+v, want none", srv.Devices())
	}
}

// TestPairWithShortCodeThroughRelayFails puts a TLS relay between client and server. The
// client derives its SPAKE2 password from the relay's fingerprint, so its key confirmation
// cannot match the real server's and no device is created.
func TestPairWithShortCodeThroughRelayFails(t *testing.T) {
	srv, addr, dir := newShortCodeServer(t)
	short := createTestShortCode(t, dir)
	relayAddr, relayFP := startMITMRelay(t, addr)
	if relayFP == srv.Fingerprint() {
		t.Fatal("relay fingerprint equals server fingerprint")
	}
	ctx := approvalTestCtx(t)

	res, _, err := PairWithShortCode(ctx, "https://"+relayAddr, short, "Laptop", "dev-pake-mitm")
	if !errors.Is(err, ErrPairCodeInvalid) {
		t.Fatalf("PairWithShortCode through relay err = %v, want ErrPairCodeInvalid", err)
	}
	if res.Token != "" || res.ServerID != "" {
		t.Fatalf("credentials returned through relay: %+v", res)
	}
	if len(srv.Devices()) != 0 {
		t.Fatalf("devices = %+v, want none", srv.Devices())
	}
}

// TestPairWithShortCodeRejectsBadServerConfirm runs a fake server that completes the PAKE
// start correctly but answers finish with a wrong server_confirm and a token. The client
// must refuse the token.
func TestPairWithShortCodeRejectsBadServerConfirm(t *testing.T) {
	const short = "739-418"
	cert, fp := selfSignedCert(t)
	var mu sync.Mutex
	var expectedClientConfirm []byte
	handler := http.NewServeMux()
	handler.HandleFunc("/v1/pair/pake/start", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			ClientShare string `json:"client_share"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		share, err := hex.DecodeString(body.ClientShare)
		if err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		state, err := remoteserver.Spake2ServerExchange(short, fp, share, nil)
		if err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		mu.Lock()
		expectedClientConfirm = append([]byte(nil), state.ClientConfirm...)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{
			"pake_id":      "fake-pake-id",
			"server_share": hex.EncodeToString(state.ServerShare),
		})
	})
	handler.HandleFunc("/v1/pair/pake/finish", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			ClientConfirm string `json:"client_confirm"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		want := append([]byte(nil), expectedClientConfirm...)
		mu.Unlock()
		got, err := hex.DecodeString(body.ClientConfirm)
		if err != nil || len(got) != len(want) || string(got) != string(want) {
			http.Error(w, `{"error":"invalid_code"}`, http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{
			"server_confirm": hex.EncodeToString(make([]byte, 32)),
			"token":          "fbt_should_not_leak",
			"server_id":      "srv-evil",
		})
	})
	base := startFakeTLSServer(t, &tls.Config{Certificates: []tls.Certificate{cert}}, handler)
	ctx := approvalTestCtx(t)

	res, _, err := PairWithShortCode(ctx, base, short, "Laptop", "dev-pake-bad-confirm")
	if err == nil {
		t.Fatalf("PairWithShortCode accepted a bad server_confirm; result = %+v", res)
	}
	if !strings.Contains(err.Error(), "confirmation") {
		t.Fatalf("err = %v, want a server confirmation mismatch", err)
	}
	if res.Token != "" || res.ServerID != "" {
		t.Fatalf("credentials returned despite bad server_confirm: %+v", res)
	}
}

func TestPairWithCodeRoutesShortCode(t *testing.T) {
	srv, addr, dir := newShortCodeServer(t)
	short := createTestShortCode(t, dir)
	ctx := approvalTestCtx(t)

	res, fp, err := PairWithCode(ctx, "https://"+addr, short, "Laptop", "dev-pake-auto")
	if err != nil {
		t.Fatalf("PairWithCode with short code: %v", err)
	}
	if fp != srv.Fingerprint() || !strings.HasPrefix(res.Token, "fbt_") || res.ServerID == "" {
		t.Fatalf("PairWithCode result = %+v, fp = %q", res, fp)
	}
	devices := srv.Devices()
	if len(devices) != 1 || devices[0].ID != "dev-pake-auto" {
		t.Fatalf("devices = %+v, want dev-pake-auto", devices)
	}
}

func TestPairWithShortCodeRejectsBadInput(t *testing.T) {
	ctx := approvalTestCtx(t)
	if _, _, err := PairWithShortCode(ctx, "http://127.0.0.1:7420", "739-418", "L", "d"); err == nil {
		t.Fatal("http:// base URL accepted")
	}
	if _, _, err := PairWithShortCode(ctx, "https://127.0.0.1:7420", "not-a-code", "L", "d"); err == nil {
		t.Fatal("malformed short code accepted")
	}
}
