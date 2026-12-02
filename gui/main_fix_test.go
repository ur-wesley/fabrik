//go:build !headless

package main

import (
	"errors"
	"reflect"
	"testing"
)

// Without a server directory the engine still starts (fail-open), but no lock, no sharing.
func TestBootEngineFailsOpenWithoutServerDir(t *testing.T) {
	var calls []string
	acquire := func(string) bool { calls = append(calls, "acquire"); return true }
	start := func() { calls = append(calls, "start") }
	auto := func() { calls = append(calls, "autostart") }

	bootEngine("", errors.New("no data dir"), acquire, start, auto)
	if want := []string{"start"}; !reflect.DeepEqual(calls, want) {
		t.Fatalf("calls without dir = %v, want %v", calls, want)
	}

	calls = nil
	bootEngine(t.TempDir(), nil, acquire, start, auto)
	if want := []string{"acquire", "start", "autostart"}; !reflect.DeepEqual(calls, want) {
		t.Fatalf("calls with lock = %v, want %v", calls, want)
	}

	calls = nil
	bootEngine(t.TempDir(), nil, func(string) bool { calls = append(calls, "acquire"); return false }, start, auto)
	if want := []string{"acquire"}; !reflect.DeepEqual(calls, want) {
		t.Fatalf("calls when lock busy = %v, want %v", calls, want)
	}
}
