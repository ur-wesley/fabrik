//go:build !headless

package main

import (
	"bytes"
	"log"
	"strings"
	"testing"
	"time"

	"github.com/ur-wesley/fabrik/gui/internal/events"
)

const deepLinkTestPair = "fabrik://pair?u=wss://pair.example.test:7420&fp=" +
	"abababababababababababababababababababababababababababababababab" +
	"&c=fbk-abcdefghijklmnopqrstuvwxyz"

func TestExtractDeepLink(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want string
		ok   bool
	}{
		{name: "none", args: nil},
		{name: "plain flags only", args: []string{"--debug", "-v"}},
		{name: "http is not ours", args: []string{"https://example.test/x"}},
		{name: "flags before link", args: []string{"--debug", deepLinkTestPair}, want: deepLinkTestPair, ok: true},
		{name: "uppercase scheme", args: []string{"FABRIK://pair?u=x"}, want: "FABRIK://pair?u=x", ok: true},
		{name: "mixed case scheme", args: []string{"Fabrik://pair?u=x"}, want: "Fabrik://pair?u=x", ok: true},
		{name: "surrounding space is trimmed", args: []string{"  " + deepLinkTestPair + "\t"}, want: deepLinkTestPair, ok: true},
		{name: "first link wins", args: []string{"fabrik://a", "fabrik://b"}, want: "fabrik://a", ok: true},
		{name: "scheme without authority is ignored", args: []string{"fabrik:pair"}},
		{name: "fabrik as a path is ignored", args: []string{"x/fabrik://y"}},
		{name: "over 2048 chars is ignored", args: []string{"fabrik://" + strings.Repeat("a", 2048)}},
		{name: "over-long link does not hide a later one", args: []string{
			"fabrik://" + strings.Repeat("a", 2048), "fabrik://ok",
		}, want: "fabrik://ok", ok: true},
		{name: "exactly 2048 chars is kept", args: []string{"fabrik://" + strings.Repeat("a", 2048-len("fabrik://"))},
			want: "fabrik://" + strings.Repeat("a", 2048-len("fabrik://")), ok: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := extractDeepLink(tc.args)
			if ok != tc.ok || got != tc.want {
				t.Fatalf("extractDeepLink(%q) = (%q, %v), want (%q, %v)", tc.args, got, ok, tc.want, tc.ok)
			}
		})
	}
}

func TestDeepLinkQueuedUntilReady(t *testing.T) {
	rec := &recordEmitter{}
	q := newDeepLinkQueue()
	a := &App{deepLinks: q, emit: events.NewHub(rec)}

	a.handleDeepLink("fabrik://one")
	a.handleDeepLink("fabrik://two")
	if n := rec.count("deeplink:open"); n != 0 {
		t.Fatalf("emits before ready = %d, want 0 (queue only)", n)
	}

	got := q.takeReady()
	if len(got) != 2 || got[0] != "fabrik://one" || got[1] != "fabrik://two" {
		t.Fatalf("takeReady = %q, want the two queued links in order", got)
	}
	if again := q.takeReady(); len(again) != 0 {
		t.Fatalf("second takeReady = %q, want empty", again)
	}

	// After the first ready call a link is emitted once and never queued, so a reload cannot replay it.
	a.handleDeepLink("fabrik://three")
	if n := rec.count("deeplink:open"); n != 1 {
		t.Fatalf("emits after ready = %d, want 1", n)
	}
	if again := q.takeReady(); len(again) != 0 {
		t.Fatalf("takeReady after live delivery = %q, want empty (no double delivery)", again)
	}
	data, ok := rec.last("deeplink:open")
	if !ok {
		t.Fatal("no deeplink:open emitted")
	}
	if payload, _ := data.(deepLinkOpenPayload); payload.URL != "fabrik://three" {
		t.Fatalf("deeplink:open payload = %#v, want url fabrik://three", data)
	}
}

func TestDeepLinkDedupesIdenticalLinksWithinTwoSeconds(t *testing.T) {
	rec := &recordEmitter{}
	q := newDeepLinkQueue()
	clock := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	q.now = func() time.Time { return clock }
	a := &App{deepLinks: q, emit: events.NewHub(rec)}

	// Before ready: a cold start can deliver the same link twice; only one is queued.
	a.handleDeepLink(deepLinkTestPair)
	clock = clock.Add(1500 * time.Millisecond)
	a.handleDeepLink(deepLinkTestPair)
	if got := q.takeReady(); len(got) != 1 {
		t.Fatalf("queued duplicates = %q, want one", got)
	}

	// After ready: a repeat inside the window is not emitted again.
	clock = clock.Add(time.Second)
	a.handleDeepLink(deepLinkTestPair)
	clock = clock.Add(500 * time.Millisecond)
	a.handleDeepLink(deepLinkTestPair)
	if n := rec.count("deeplink:open"); n != 1 {
		t.Fatalf("emits for repeats within 2s = %d, want 1", n)
	}

	clock = clock.Add(3 * time.Second)
	a.handleDeepLink(deepLinkTestPair)
	if n := rec.count("deeplink:open"); n != 2 {
		t.Fatalf("emits after the window = %d, want 2", n)
	}
}

func TestDeepLinkHandlingIsNilSafe(t *testing.T) {
	a := &App{}
	a.handleDeepLink("fabrik://pair?x=1")
	a.showMainWindow()
}

func TestDeepLinkFocusesWindowEvenForDuplicates(t *testing.T) {
	rec := &recordEmitter{}
	focused := 0
	a := &App{deepLinks: newDeepLinkQueue(), emit: events.NewHub(rec)}
	a.deepLinks.focus = func() { focused++ }

	a.handleDeepLink(deepLinkTestPair)
	a.handleDeepLink(deepLinkTestPair)
	if focused != 2 {
		t.Fatalf("focus calls = %d, want 2", focused)
	}
}

func TestParsePairLinkView(t *testing.T) {
	rig := newEnvRig(t)
	var logs bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(prev) })

	view, err := rig.svc.ParsePairLink(deepLinkTestPair)
	if err != nil {
		t.Fatalf("ParsePairLink: %v", err)
	}
	if view.Host != "pair.example.test:7420" {
		t.Fatalf("Host = %q", view.Host)
	}
	if view.Fingerprint != strings.Repeat("ab", 32) {
		t.Fatalf("Fingerprint = %q", view.Fingerprint)
	}
	if view.FingerprintShort != "abababababa…ababab" {
		t.Fatalf("FingerprintShort = %q", view.FingerprintShort)
	}
	if view.Code != "fbk-abcdefghijklmnopqrstuvwxyz" {
		t.Fatalf("Code = %q", view.Code)
	}

	if _, err := rig.svc.ParsePairLink("fabrik://pair?u=wss://x:1&fp=nope&c=fbk-abcdefghijklmnopqrstuvwxyz"); err == nil {
		t.Fatal("malformed link: want error")
	}
	// Malformed links, including one url.Parse rejects, must not echo the code in their error text.
	for _, bad := range []string{
		"fabrik://pair?u=wss://x:1&fp=nope&c=fbk-abcdefghijklmnopqrstuvwxyz",
		"fabrik://pair?u=%zz&c=fbk-abcdefghijklmnopqrstuvwxyz",
		"fabrik://pair?u=wss://x:1&fp=" + strings.Repeat("ab", 32) + "&c=fbk-tooshort",
	} {
		_, err := rig.svc.ParsePairLink(bad)
		if err == nil {
			t.Fatalf("ParsePairLink(%q): want error", bad)
		}
		if strings.Contains(err.Error(), "fbk-") {
			t.Fatalf("error text echoes the pair code: %q", err.Error())
		}
		if err.Error() != "invalid pair link" {
			t.Fatalf("error = %q, want fixed message", err.Error())
		}
	}
	if strings.Contains(logs.String(), "fbk-") {
		t.Fatalf("pair code leaked into logs: %q", logs.String())
	}
}

func TestHostLocalDeepLinkNeverReachesRemote(t *testing.T) {
	scope := remoteEventScope(newAccessResolver(nil))
	if _, _, err := scope("deeplink:open", []byte(`{"url":"fabrik://pair?c=x"}`)); err == nil {
		t.Fatal("deeplink:open reached remote scope")
	}
	if !localOnlyEvent("deeplink:open") {
		t.Fatal("deeplink:open must reach the local frontend while a remote environment is active")
	}
}
