package remoteclient

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os/exec"
	"strings"
	"testing"
	"time"
)

const tailscaleFixture = `{"Peer":{
 "nodekey:aaa":{"Online":true,"TailscaleIPs":["100.100.1.2","fd7a:115c:a1e0::2"]},
 "nodekey:bbb":{"Online":false,"TailscaleIPs":["100.100.1.3"]},
 "nodekey:ccc":{"Online":true,"TailscaleIPs":["fd7a:115c:a1e0::4"]},
 "nodekey:ddd":{"Online":true,"TailscaleIPs":["100.100.1.4"]}
}}`

func TestTailscalePeersParse(t *testing.T) {
	peers, err := parseTailscalePeers([]byte(tailscaleFixture))
	if err != nil {
		t.Fatal(err)
	}
	got := make([]string, 0, len(peers))
	for _, p := range peers {
		got = append(got, p.String())
	}
	if strings.Join(got, ",") != "100.100.1.2,100.100.1.4" {
		t.Fatalf("peers = %v, want online 100.x peers only", got)
	}
}

func TestTailscalePeersCapsAtOneHundred(t *testing.T) {
	var b strings.Builder
	b.WriteString(`{"Peer":{`)
	for i := 0; i < 150; i++ {
		if i > 0 {
			b.WriteString(",")
		}
		fmt.Fprintf(&b, `"nodekey:%03d":{"Online":true,"TailscaleIPs":["100.100.%d.%d"]}`, i, i/200, i%200+1)
	}
	b.WriteString(`}}`)
	peers, err := parseTailscalePeers([]byte(b.String()))
	if err != nil {
		t.Fatal(err)
	}
	if len(peers) != 100 {
		t.Fatalf("got %d peers, want 100", len(peers))
	}
}

func withTailscaleRunner(t *testing.T, run func(context.Context) ([]byte, error)) {
	t.Helper()
	prev := runTailscaleStatus
	runTailscaleStatus = run
	t.Cleanup(func() { runTailscaleStatus = prev })
}

func TestTailscaleMissingBinaryIsErrNoTailscale(t *testing.T) {
	withTailscaleRunner(t, func(context.Context) ([]byte, error) {
		return nil, &exec.Error{Name: "tailscale", Err: exec.ErrNotFound}
	})
	_, err := TailscalePeers(context.Background())
	if err != ErrNoTailscale {
		t.Fatalf("err = %v, want ErrNoTailscale", err)
	}
}

func TestTailscalePeerCacheRunsAtMostOncePer30s(t *testing.T) {
	calls := 0
	withTailscaleRunner(t, func(context.Context) ([]byte, error) {
		calls++
		return []byte(tailscaleFixture), nil
	})
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	c := &peerCache{fetch: TailscalePeers, now: func() time.Time { return now }}
	for i := 0; i < 3; i++ {
		if _, err := c.get(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if calls != 1 {
		t.Fatalf("tailscale ran %d times within 30 s, want 1", calls)
	}
	now = now.Add(31 * time.Second)
	if _, err := c.get(context.Background()); err != nil {
		t.Fatal(err)
	}
	if calls != 2 {
		t.Fatalf("tailscale ran %d times after 31 s, want 2", calls)
	}
}

// TestTailscaleAbsentBinaryIsErrNoTailscale: a default install path that does not exist fails with
// fs.ErrNotExist, not exec.ErrNotFound. Both mean "tailscale is not installed", so discovery must skip it instead
// of reporting a broken install.
func TestTailscaleAbsentBinaryIsErrNoTailscale(t *testing.T) {
	withTailscaleRunner(t, func(context.Context) ([]byte, error) {
		return nil, &fs.PathError{Op: "fork/exec", Path: "/Applications/Tailscale.app/Contents/MacOS/Tailscale", Err: fs.ErrNotExist}
	})
	_, err := TailscalePeers(context.Background())
	if err != ErrNoTailscale {
		t.Fatalf("err = %v, want ErrNoTailscale", err)
	}
}

// TestTailscaleRealMissingBinaryKeepsNonMissingErrors: an unrelated failure stays a real error, so a broken
// install is reported rather than silently ignored.
func TestTailscaleStatusErrorIsNotErrNoTailscale(t *testing.T) {
	withTailscaleRunner(t, func(context.Context) ([]byte, error) {
		return nil, errors.New("tailscale: not logged in")
	})
	_, err := TailscalePeers(context.Background())
	if err == nil || err == ErrNoTailscale || !strings.Contains(err.Error(), "not logged in") {
		t.Fatalf("err = %v, want a wrapped status error", err)
	}
}
