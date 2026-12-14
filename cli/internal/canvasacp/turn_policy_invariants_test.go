package canvasacp

import (
	"strings"
	"testing"
)

// restrictedPolicies is the closed set of turn policies that may restrict a
// turn: every non-empty policy must land in it.
//
//nolint:gochecknoglobals // read-only table, intentionally package-level.
var restrictedPolicies = []string{TurnPolicyRead, TurnPolicyTools, TurnPolicyAgent}

// denyAllTools are the provider tool surfaces a restricted or agent-policy turn
// must never keep. A missing entry means the deny-by-default map silently lost a
// mutating capability.
//
//nolint:gochecknoglobals // read-only table, intentionally package-level.
var denyAllTools = []string{
	"edit", "write", "patch", "bash", "webfetch", "external_directory",
}

// FuzzNormalizeTurnPolicy proves the fail-closed contract: any string with at
// least one non-space character is a restriction. It must never normalize to
// TurnPolicyRegular, and the handle must report turnRestricted() so an unknown
// host value or a typo cannot grant the regular (writing) permissions.
func FuzzNormalizeTurnPolicy(f *testing.F) {
	for _, seed := range []string{
		"read", "tools", "agent", "READ", "  Agent  ", "write", "full", "implement",
		"read-only", "regular", "\x00", "r\x00ead", "agent-turn", "restricted",
		"read\ntools", "\t\n", "0", "-", "*", "ALLOW", "deny", "read ",
	} {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, raw string) {
		policy := normalizeTurnPolicy(raw)
		restricted := SessionHandle{TurnPolicy: raw}.turnRestricted()

		if strings.TrimSpace(raw) == "" {
			// An empty or blank policy is the documented exception: it keeps the
			// session's own access mode.
			if policy != TurnPolicyRegular || restricted {
				t.Fatalf("blank policy %q normalized to %q restricted=%v, want regular/unrestricted",
					raw, policy, restricted)
			}
			return
		}

		if policy == TurnPolicyRegular {
			t.Fatalf("policy %q normalized to TurnPolicyRegular, want a restriction", raw)
		}
		if !restricted {
			t.Fatalf("policy %q is not turnRestricted(), want fail-closed", raw)
		}
		known := false
		for _, want := range restrictedPolicies {
			if policy == want {
				known = true
				break
			}
		}
		if !known {
			t.Fatalf("policy %q normalized to undeclared %q", raw, policy)
		}
		if got := (SessionHandle{TurnPolicy: raw}).turnPolicy(); got != policy {
			t.Fatalf("turnPolicy() = %q, normalizeTurnPolicy() = %q for %q", got, policy, raw)
		}

		// A restricted turn never resolves to the session's own role agent.
		handle := SessionHandle{
			Agent: "build", AccessMode: "full", Model: "anthropic/claude-sonnet-4",
			ProviderSessionID: "ses-regular", TurnPolicy: raw,
		}
		if agent := resolveOpenCodeTurnAgent(handle); agent == "build" || agent == "" {
			t.Fatalf("policy %q resolved the regular agent %q", raw, agent)
		}
	})
}

// TestTurnAgentPermissionMapsDenyMutatingTools checks the actual agent specs the
// OpenCode runtime materializes. Both primary agents of a restricted turn must
// carry the deny-by-default envelope, so neither a resumed session nor a Full
// access setting can reach a shell, an edit, the web or a subagent.
func TestTurnAgentPermissionMapsDenyMutatingTools(t *testing.T) {
	specs := []openCodeAgentSpec{
		openCodeRestrictedAgentSpec(),
		openCodeAgentTurnAgentSpec(),
	}
	wantNames := []string{openCodeRestrictedAgent, openCodeAgentTurnAgent}

	for i, spec := range specs {
		if spec.name != wantNames[i] {
			t.Fatalf("spec %d is %q, want %q", i, spec.name, wantNames[i])
		}
		if spec.mode != "primary" {
			t.Errorf("%s: mode = %q, want primary", spec.name, spec.mode)
		}
		if strings.TrimSpace(spec.body) == "" {
			t.Errorf("%s: empty system prompt", spec.name)
		}

		deny := func(tool string) {
			t.Helper()
			if got := spec.perm[tool]; got != "deny" {
				t.Errorf("%s: permission %q = %v, want deny", spec.name, tool, got)
			}
		}
		deny("*")
		for _, tool := range denyAllTools {
			deny(tool)
		}
		if task, ok := spec.perm["task"].(map[string]any); !ok || task["*"] != "deny" {
			t.Errorf("%s: task permission = %v, want {*: deny}", spec.name, spec.perm["task"])
		}

		// The bounded reads and the Fabrik discovery pair are the only allows.
		for _, tool := range []string{"glob", "grep", "list", "fabrik_search", "fabrik_call"} {
			if got := spec.perm[tool]; got != "allow" {
				t.Errorf("%s: permission %q = %v, want allow", spec.name, tool, got)
			}
		}
		read, ok := spec.perm["read"].(map[string]any)
		if !ok {
			t.Fatalf("%s: read permission = %v, want the bounded secret policy", spec.name, spec.perm["read"])
		}
		if read["*"] != "allow" {
			t.Errorf("%s: read[*] = %v, want allow", spec.name, read["*"])
		}
	}

	// Both specs are materialized next to the regular canvas agents.
	names := map[string]bool{}
	for _, spec := range openCodeCanvasAgentSpecs("board-1", ProviderOpenCode, RuntimeProfile{}) {
		names[spec.name] = true
	}
	for _, want := range wantNames {
		if !names[want] {
			t.Errorf("openCodeCanvasAgentSpecs does not materialize %q", want)
		}
	}
}

// TestRestrictedSessionPermissionDeniesMutatingTools: the flat session payload
// sent for every restricted policy mirrors the agent envelope, so an adapter
// that only honors session permissions still refuses the same tools.
func TestRestrictedSessionPermissionDeniesMutatingTools(t *testing.T) {
	for _, policy := range restrictedPolicies {
		for _, access := range []string{"", "read", "full"} {
			perm := openCodeSessionPermission(SessionHandle{AccessMode: access, TurnPolicy: policy})
			if perm["*"] != "deny" {
				t.Fatalf("policy %q access %q: wildcard = %v, want deny", policy, access, perm["*"])
			}
			for _, tool := range denyAllTools {
				if got := perm[tool]; got != "deny" {
					t.Errorf("policy %q access %q: permission %q = %v, want deny", policy, access, tool, got)
				}
			}
			if perm["task"] != "deny" {
				t.Errorf("policy %q access %q: task = %v, want deny", policy, access, perm["task"])
			}
			if perm["read"] != "allow" {
				t.Errorf("policy %q access %q: read = %v, want allow", policy, access, perm["read"])
			}
		}
	}
}

// TestRegularTurnKeepsSessionAccess: the invariant above must not change what a
// regular turn does. An unset policy keeps the access-mode envelope, which is
// nil for a restricted access mode.
func TestRegularTurnKeepsSessionAccess(t *testing.T) {
	if got := openCodeSessionPermission(SessionHandle{AccessMode: "read"}); got != nil {
		t.Errorf("regular turn permission = %v, want the access-mode default", got)
	}
	if got := resolveOpenCodeTurnAgent(SessionHandle{Agent: "build"}); got != "build" {
		t.Errorf("regular turn agent = %q, want build", got)
	}
}
