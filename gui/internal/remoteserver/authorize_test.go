package remoteserver

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeResolver maps "kind/id" to a repo path. A missing key is an unresolvable id.
type fakeResolver map[string]string

func (r fakeResolver) RepoFor(kind ResourceKind, id string) (string, error) {
	repo, ok := r[string(kind)+"/"+id]
	if !ok {
		return "", errors.New("not found")
	}
	return repo, nil
}

// globalResolver answers every id with the global-resource sentinel.
type globalResolver struct{}

func (globalResolver) RepoFor(ResourceKind, string) (string, error) {
	return "", ErrGlobalResource
}

// authFixture is a shared root with two projects A and B inside it, plus one folder outside it.
type authFixture struct {
	guard   *PathGuard
	cfg     Config
	repoA   string
	repoB   string
	outside string
	res     fakeResolver
}

func newAuthFixture(t *testing.T) authFixture {
	t.Helper()
	base := t.TempDir()
	root := filepath.Join(base, "shared")
	repoA := filepath.Join(root, "a")
	repoB := filepath.Join(root, "b")
	outside := filepath.Join(base, "private")
	for _, d := range []string{repoA, repoB, outside} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	guard, err := NewPathGuard([]string{root})
	if err != nil {
		t.Fatal(err)
	}
	return authFixture{
		guard:   guard,
		cfg:     Config{Terminal: true, Roots: []string{root}},
		repoA:   repoA,
		repoB:   repoB,
		outside: outside,
		res: fakeResolver{
			"project/pa": repoA,
			"project/pb": repoB,
			"board/ba":   repoA,
			"board/bb":   repoB,
			"path/out":   outside,
		},
	}
}

func fullPerms(t *testing.T) Permissions {
	t.Helper()
	p, err := PresetPermissions("full")
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func workPerms(t *testing.T) Permissions {
	t.Helper()
	p, err := PresetPermissions("work")
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func scopedPerms(t *testing.T, projects ...string) Permissions {
	t.Helper()
	p := fullPerms(t)
	p.AllProjects = false
	p.Projects = projects
	p.Preset = "custom"
	return p
}

func accessArgs(t *testing.T, vals ...any) []json.RawMessage {
	t.Helper()
	out := make([]json.RawMessage, 0, len(vals))
	for _, v := range vals {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, b)
	}
	return out
}

func wantDenied(t *testing.T, err error, prefix string) {
	t.Helper()
	if err == nil {
		t.Fatalf("authorize allowed the call, want denial starting %q", prefix)
	}
	if !errors.Is(err, ErrPermissionDenied) {
		t.Fatalf("err = %v, want ErrPermissionDenied", err)
	}
	if !strings.HasPrefix(err.Error(), prefix) {
		t.Fatalf("err = %q, want prefix %q", err.Error(), prefix)
	}
}

func TestAuthorizeUnclassifiedDenied(t *testing.T) {
	fx := newAuthFixture(t)
	err := authorize(fullPerms(t), fx.cfg, fx.guard, MethodAccess{}, nil, fx.res)
	wantDenied(t, err, "permission_denied: unknown method")
}

func TestAuthorizeMissingCap(t *testing.T) {
	fx := newAuthFixture(t)
	acc := MethodAccess{Cap: CapTerminal, Scope: ScopeGlobal}
	err := authorize(workPerms(t), fx.cfg, fx.guard, acc, nil, fx.res)
	wantDenied(t, err, "permission_denied: capability terminal")
}

func TestAuthorizeViewAlwaysOn(t *testing.T) {
	fx := newAuthFixture(t)
	acc := MethodAccess{Cap: CapView, Scope: ScopeGlobal}
	none := Permissions{Preset: "custom", AllProjects: true}
	if err := authorize(none, fx.cfg, fx.guard, acc, nil, fx.res); err != nil {
		t.Fatalf("view method denied on a device without view: %v", err)
	}
}

func TestAuthorizeTerminalCeiling(t *testing.T) {
	fx := newAuthFixture(t)
	fx.cfg.Terminal = false
	acc := MethodAccess{Cap: CapTerminal, Scope: ScopeGlobal}
	err := authorize(fullPerms(t), fx.cfg, fx.guard, acc, nil, fx.res)
	wantDenied(t, err, "permission_denied: capability terminal")
}

func TestAuthorizePortForwardCeiling(t *testing.T) {
	fx := newAuthFixture(t)
	off := false
	fx.cfg.PortForward = &off
	acc := MethodAccess{Cap: CapPortForward, Scope: ScopeGlobal}
	err := authorize(fullPerms(t), fx.cfg, fx.guard, acc, nil, fx.res)
	wantDenied(t, err, "permission_denied: capability port_forward")

	fx.cfg.PortForward = nil
	if err := authorize(fullPerms(t), fx.cfg, fx.guard, acc, nil, fx.res); err != nil {
		t.Fatalf("port-forward call denied with the ceiling on: %v", err)
	}
}

func TestAuthorizeProjectOutsideScope(t *testing.T) {
	fx := newAuthFixture(t)
	acc := MethodAccess{Cap: CapView, Scope: ScopeResource, Resources: []ResourceArg{{Index: 0, Kind: ResBoard}}}
	perms := scopedPerms(t, fx.repoA)
	err := authorize(perms, fx.cfg, fx.guard, acc, accessArgs(t, "bb"), fx.res)
	wantDenied(t, err, "permission_denied: project not permitted")

	if err := authorize(perms, fx.cfg, fx.guard, acc, accessArgs(t, "ba"), fx.res); err != nil {
		t.Fatalf("board in granted project denied: %v", err)
	}
}

func TestAuthorizeOutsideSharedFolders(t *testing.T) {
	fx := newAuthFixture(t)
	acc := MethodAccess{Cap: CapView, Scope: ScopeResource, Resources: []ResourceArg{{Index: 0, Kind: ResPath}}}
	err := authorize(fullPerms(t), fx.cfg, fx.guard, acc, accessArgs(t, "out"), fx.res)
	wantDenied(t, err, "permission_denied: project not permitted")
}

func TestAuthorizeEachArray(t *testing.T) {
	fx := newAuthFixture(t)
	fx.res["thought/t1"] = fx.repoA
	fx.res["thought/t2"] = fx.repoA
	fx.res["thought/t3"] = fx.repoB
	acc := MethodAccess{Cap: CapEdit, Scope: ScopeResource, Resources: []ResourceArg{{Index: 0, Kind: ResThought, Each: true}}}
	perms := scopedPerms(t, fx.repoA)

	err := authorize(perms, fx.cfg, fx.guard, acc, accessArgs(t, []string{"t1", "t2", "t3"}), fx.res)
	wantDenied(t, err, "permission_denied: project not permitted")

	if err := authorize(perms, fx.cfg, fx.guard, acc, accessArgs(t, []string{"t1", "t2"}), fx.res); err != nil {
		t.Fatalf("all-granted array denied: %v", err)
	}
}

func TestAuthorizeKeyedField(t *testing.T) {
	fx := newAuthFixture(t)
	fx.res["thought/t9"] = fx.repoB
	acc := MethodAccess{Cap: CapEdit, Scope: ScopeResource, Resources: []ResourceArg{{Index: 0, Kind: ResThought, Field: "thought_id"}}}
	perms := scopedPerms(t, fx.repoA)
	err := authorize(perms, fx.cfg, fx.guard, acc, accessArgs(t, map[string]string{"thought_id": "t9"}), fx.res)
	wantDenied(t, err, "permission_denied: project not permitted")
}

func TestAuthorizeUnresolvable(t *testing.T) {
	fx := newAuthFixture(t)
	acc := MethodAccess{Cap: CapView, Scope: ScopeResource, Resources: []ResourceArg{{Index: 0, Kind: ResBoard}}}
	err := authorize(fullPerms(t), fx.cfg, fx.guard, acc, accessArgs(t, "nope"), fx.res)
	wantDenied(t, err, "permission_denied: project <unresolved>")
}

func TestAuthorizeEmptyResourceSkipped(t *testing.T) {
	fx := newAuthFixture(t)
	acc := MethodAccess{Cap: CapEdit, Scope: ScopeResource, Resources: []ResourceArg{{Index: 0, Kind: ResBoard}, {Index: 1, Kind: ResBoard}}}
	// Index 0 is empty and index 1 is absent: nothing is checked, so edit must be denied.
	err := authorize(fullPerms(t), fx.cfg, fx.guard, acc, accessArgs(t, ""), fx.res)
	wantDenied(t, err, "permission_denied: project <none>")

	// A view method with no resource to check is allowed.
	view := MethodAccess{Cap: CapView, Scope: ScopeResource, Resources: []ResourceArg{{Index: 0, Kind: ResBoard}}}
	if err := authorize(fullPerms(t), fx.cfg, fx.guard, view, accessArgs(t, ""), fx.res); err != nil {
		t.Fatalf("view method with no resource denied: %v", err)
	}
}

func TestAuthorizeGlobalResource(t *testing.T) {
	fx := newAuthFixture(t)
	view := MethodAccess{Cap: CapView, Scope: ScopeResource, Resources: []ResourceArg{{Index: 0, Kind: ResWorkflow}}}
	if err := authorize(scopedPerms(t, fx.repoA), fx.cfg, fx.guard, view, accessArgs(t, "w1"), globalResolver{}); err != nil {
		t.Fatalf("view on global workflow denied: %v", err)
	}
	edit := MethodAccess{Cap: CapEdit, Scope: ScopeResource, Resources: []ResourceArg{{Index: 0, Kind: ResWorkflow}}}
	wantDenied(t, authorize(fullPerms(t), fx.cfg, fx.guard, edit, accessArgs(t, "w1"), globalResolver{}), "permission_denied")
}

func TestAuthorizeFilteredAndGlobalNeedOnlyCap(t *testing.T) {
	fx := newAuthFixture(t)
	acc := MethodAccess{Cap: CapView, Scope: ScopeFiltered}
	if err := authorize(scopedPerms(t, fx.repoA), fx.cfg, fx.guard, acc, nil, fx.res); err != nil {
		t.Fatalf("filtered view method denied: %v", err)
	}
	acc = MethodAccess{Cap: CapMachineSetup, Scope: ScopeGlobal}
	wantDenied(t, authorize(workPerms(t), fx.cfg, fx.guard, acc, nil, fx.res), "permission_denied: capability machine_setup")
}

// mixedResolver resolves path ids to themselves and other kinds through fakeResolver.
type mixedResolver struct{ fakeResolver }

func (r mixedResolver) RepoFor(kind ResourceKind, id string) (string, error) {
	if kind == ResPath {
		return id, nil
	}
	return r.fakeResolver.RepoFor(kind, id)
}

// terminalAccess is shaped like TerminalService.Create: one object argument carrying a project and a working dir.
var terminalAccess = MethodAccess{Cap: CapTerminal, Scope: ScopeResource, Resources: []ResourceArg{
	{Index: 0, Kind: ResProject, Field: "repo_path"},
	{Index: 0, Kind: ResPath, Field: "working_dir"},
}}

func TestAuthorizeCaseVariedKeyDenied(t *testing.T) {
	fx := newAuthFixture(t)
	res := mixedResolver{fx.res}
	perms := scopedPerms(t, fx.repoA)
	// The dispatcher decodes keys case-insensitively, so WORKING_DIR reaches the method and must be checked.
	args := accessArgs(t, map[string]string{"repo_path": "pa", "WORKING_DIR": fx.repoB})
	err := authorize(perms, fx.cfg, fx.guard, terminalAccess, args, res)
	wantDenied(t, err, "permission_denied: project not permitted")

	for _, key := range []string{"workingDir", "working_dir", "WorkingDir"} {
		ok := accessArgs(t, map[string]string{"repo_path": "pa", key: fx.repoA})
		if err := authorize(perms, fx.cfg, fx.guard, terminalAccess, ok, res); err != nil {
			t.Fatalf("in-scope %s denied: %v", key, err)
		}
		bad := accessArgs(t, map[string]string{"repo_path": "pa", key: fx.repoB})
		wantDenied(t, authorize(perms, fx.cfg, fx.guard, terminalAccess, bad, res), "permission_denied: project not permitted")
	}
}

func TestAuthorizeDuplicateKeysEveryValueChecked(t *testing.T) {
	fx := newAuthFixture(t)
	perms := scopedPerms(t, fx.repoA)
	acc := MethodAccess{Cap: CapEdit, Scope: ScopeResource, Resources: []ResourceArg{{Index: 0, Kind: ResProject, Field: "repo_path"}}}
	args := []json.RawMessage{json.RawMessage(`{"repo_path":"pa","REPO_PATH":"pb"}`)}
	wantDenied(t, authorize(perms, fx.cfg, fx.guard, acc, args, fx.res), "permission_denied: project not permitted")
}

func TestAuthorizeEachCaseVariedKeyDenied(t *testing.T) {
	fx := newAuthFixture(t)
	fx.res["thought/t1"] = fx.repoA
	fx.res["thought/t3"] = fx.repoB
	acc := MethodAccess{Cap: CapEdit, Scope: ScopeResource, Resources: []ResourceArg{{Index: 0, Kind: ResThought, Each: true, Field: "thought_id"}}}
	perms := scopedPerms(t, fx.repoA)
	args := accessArgs(t, []map[string]string{{"thought_id": "t1"}, {"THOUGHT_ID": "t3"}})
	wantDenied(t, authorize(perms, fx.cfg, fx.guard, acc, args, fx.res), "permission_denied: project not permitted")
}

func TestAuthorizeNonStringKeyedValueUnresolved(t *testing.T) {
	fx := newAuthFixture(t)
	acc := MethodAccess{Cap: CapEdit, Scope: ScopeResource, Resources: []ResourceArg{{Index: 0, Kind: ResPath, Field: "working_dir"}}}
	args := []json.RawMessage{json.RawMessage(`{"WORKING_DIR":5}`)}
	wantDenied(t, authorize(fullPerms(t), fx.cfg, fx.guard, acc, args, fx.res), "permission_denied: project <unresolved>")
}

func TestAuthorizeAuditDetailNamesResolvedPath(t *testing.T) {
	fx := newAuthFixture(t)
	acc := MethodAccess{Cap: CapView, Scope: ScopeResource, Resources: []ResourceArg{{Index: 0, Kind: ResBoard}}}
	err := authorize(scopedPerms(t, fx.repoA), fx.cfg, fx.guard, acc, accessArgs(t, "bb"), fx.res)
	wantDenied(t, err, "permission_denied: project not permitted")
	if strings.Contains(err.Error(), fx.repoB) {
		t.Fatalf("client text leaks host path: %q", err.Error())
	}
	if reason := auditReason(err); !strings.Contains(reason, fx.repoB) {
		t.Fatalf("audit reason %q does not name the resolved path %s", reason, fx.repoB)
	}
}

// TestAuthorizeEmptyProjectArgDenied: an empty or absent project path or project argument denies the call
// unless the argument is Optional, for view methods too (ruling R31).
func TestAuthorizeEmptyProjectArgDenied(t *testing.T) {
	fx := newAuthFixture(t)
	view := MethodAccess{Cap: CapView, Scope: ScopeResource, Resources: []ResourceArg{{Index: 0, Kind: ResPath}}}
	wantDenied(t, authorize(fullPerms(t), fx.cfg, fx.guard, view, accessArgs(t, ""), fx.res), "permission_denied: project <none>")
	wantDenied(t, authorize(fullPerms(t), fx.cfg, fx.guard, view, nil, fx.res), "permission_denied: project <none>")

	proj := MethodAccess{Cap: CapView, Scope: ScopeResource, Resources: []ResourceArg{{Index: 0, Kind: ResProject}}}
	wantDenied(t, authorize(fullPerms(t), fx.cfg, fx.guard, proj, accessArgs(t, ""), fx.res), "permission_denied: project <none>")

	keyed := MethodAccess{Cap: CapEdit, Scope: ScopeResource, Resources: []ResourceArg{{Index: 0, Kind: ResPath, Field: "repo_path"}}}
	wantDenied(t, authorize(fullPerms(t), fx.cfg, fx.guard, keyed, accessArgs(t, map[string]string{"working_dir": ""}), fx.res), "permission_denied: project <none>")
}

// TestAuthorizeOptionalEmptyArgSkipped: an Optional empty argument is skipped, while a non-empty one is still
// checked, and a call with no resource at all is still allowed only for view.
func TestAuthorizeOptionalEmptyArgSkipped(t *testing.T) {
	fx := newAuthFixture(t)
	fx.res = fakeResolver{"path/" + fx.repoA: fx.repoA, "path/" + fx.outside: fx.outside}
	withDir := MethodAccess{Cap: CapEdit, Scope: ScopeResource, Resources: []ResourceArg{
		{Index: 0, Kind: ResPath, Field: "repo_path"},
		{Index: 0, Kind: ResPath, Field: "working_dir", Optional: true},
	}}
	args := accessArgs(t, map[string]string{"repo_path": fx.repoA, "working_dir": ""})
	if err := authorize(fullPerms(t), fx.cfg, fx.guard, withDir, args, fx.res); err != nil {
		t.Fatalf("optional empty working_dir denied: %v", err)
	}
	outside := accessArgs(t, map[string]string{"repo_path": fx.repoA, "working_dir": fx.outside})
	if err := authorize(fullPerms(t), fx.cfg, fx.guard, withDir, outside, fx.res); err == nil {
		t.Fatal("optional working_dir outside the shared folders was not checked")
	}

	absent := MethodAccess{Cap: CapEdit, Scope: ScopeResource, Resources: []ResourceArg{
		{Index: 0, Kind: ResPath},
		{Index: 1, Kind: ResPath, Optional: true},
	}}
	if err := authorize(fullPerms(t), fx.cfg, fx.guard, absent, accessArgs(t, fx.repoA), fx.res); err != nil {
		t.Fatalf("optional absent argument denied: %v", err)
	}

	onlyOptional := MethodAccess{Cap: CapEdit, Scope: ScopeResource, Resources: []ResourceArg{{Index: 0, Kind: ResPath, Optional: true}}}
	wantDenied(t, authorize(fullPerms(t), fx.cfg, fx.guard, onlyOptional, accessArgs(t, ""), fx.res), "permission_denied: project <none>")
	viewOnlyOptional := MethodAccess{Cap: CapView, Scope: ScopeResource, Resources: []ResourceArg{{Index: 0, Kind: ResPath, Optional: true}}}
	if err := authorize(fullPerms(t), fx.cfg, fx.guard, viewOnlyOptional, accessArgs(t, ""), fx.res); err != nil {
		t.Fatalf("view method with only optional empty argument denied: %v", err)
	}
}

// TestAuthorizeWorkflowEmptyRepoDenied (R33): a trigger test with an empty repoPath and a Save with an empty
// repoRoot are denied even with every capability, because their path arguments are required.
func TestAuthorizeWorkflowEmptyRepoDenied(t *testing.T) {
	fx := newAuthFixture(t)
	fx.res = fakeResolver{"workflow/wf-1": fx.repoA}
	fire := MethodAccess{Cap: CapRun, Scope: ScopeResource, Resources: []ResourceArg{
		{Index: 0, Kind: ResWorkflow},
		{Index: 2, Kind: ResPath},
	}}
	wantDenied(t, authorize(fullPerms(t), fx.cfg, fx.guard, fire, accessArgs(t, "wf-1", "node-1", ""), fx.res),
		"permission_denied: project <none>")

	save := MethodAccess{Cap: CapRun, Scope: ScopeResource, Resources: []ResourceArg{
		{Index: 0, Kind: ResProject},
		{Index: 1, Kind: ResPath},
	}}
	wantDenied(t, authorize(fullPerms(t), fx.cfg, fx.guard, save, accessArgs(t, "", ""), fx.res),
		"permission_denied: project <none>")
}
