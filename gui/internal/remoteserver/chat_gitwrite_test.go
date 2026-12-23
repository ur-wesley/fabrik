package remoteserver

import (
	"context"
	"encoding/json"
	"testing"
)

// TestRemoteGitWriteCeiling covers the trusted per-call ceiling: a local call has
// no marker and keeps Git write ability; a remote call is bounded by the grant
// recorded for that request only.
func TestRemoteGitWriteCeiling(t *testing.T) {
	//lint:ignore SA1012 intentionally testing nil context handling
	if allowed, remote := RemoteGitWrite(nil); !allowed || remote {
		t.Fatalf("nil ctx = (%v,%v), want (true,false)", allowed, remote)
	}
	if allowed, remote := RemoteGitWrite(context.Background()); !allowed || remote {
		t.Fatalf("background ctx = (%v,%v), want (true,false)", allowed, remote)
	}
	if allowed, remote := RemoteGitWrite(WithRemoteGitWrite(context.Background(), true)); !allowed || !remote {
		t.Fatalf("remote grant = (%v,%v), want (true,true)", allowed, remote)
	}
	if allowed, remote := RemoteGitWrite(WithRemoteGitWrite(context.Background(), false)); allowed || !remote {
		t.Fatalf("remote denial = (%v,%v), want (false,true)", allowed, remote)
	}
	// A nil context still gets a usable marker rather than panicking.
	//lint:ignore SA1012 intentionally testing nil context handling
	if allowed, remote := RemoteGitWrite(WithRemoteGitWrite(nil, false)); allowed || !remote {
		t.Fatalf("nil remote denial = (%v,%v), want (false,true)", allowed, remote)
	}
}

type gitWriteProbeSvc struct{}

// Probe reports the ceiling the dispatcher injected, never a client argument.
func (gitWriteProbeSvc) Probe(ctx context.Context) (bool, bool) {
	return RemoteGitWrite(ctx)
}

// TestDispatchInjectsRemoteGitWrite proves the ceiling reaches a service through
// the dispatcher's context injection, so it cannot be forged by call arguments.
func TestDispatchInjectsRemoteGitWrite(t *testing.T) {
	d := NewDispatcher(map[string]any{"Probe": gitWriteProbeSvc{}}, nil)

	cases := []struct {
		name string
		ctx  context.Context
		want [2]bool
	}{
		{"local", context.Background(), [2]bool{true, false}},
		{"remote grant", WithRemoteGitWrite(context.Background(), true), [2]bool{true, true}},
		{"remote denial", WithRemoteGitWrite(context.Background(), false), [2]bool{false, true}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := d.Call(tc.ctx, "Probe.Probe", nil)
			if err != nil {
				t.Fatalf("Call: %v", err)
			}
			var got [2]bool
			if err := json.Unmarshal(raw, &got); err != nil {
				t.Fatalf("unmarshal %s: %v", raw, err)
			}
			if got != tc.want {
				t.Fatalf("ceiling = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestChatGateIsIndependentOfGitWrite proves the Git-write ceiling is applied
// separately from CapChat: a device that may chat but may not write Git still
// passes the chat gate. The ceiling later caps only the Git writes the agent
// requests, so ordinary chat is never denied.
func TestChatGateIsIndependentOfGitWrite(t *testing.T) {
	perms := Permissions{Preset: "custom", AllProjects: true, Caps: []Capability{CapChat}}
	if perms.Has(CapGitWrite) {
		t.Fatal("test device must not have git_write")
	}
	acc := MethodAccess{Cap: CapChat, Scope: ScopeGlobal}
	if err := authorize(perms, Config{}, nil, acc, nil, nil); err != nil {
		t.Fatalf("chat gate denied a chat-only device: %v", err)
	}
}
