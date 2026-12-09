package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

const fakeRPC = `package main

import "context"

type WorkspaceService struct{}

func (s *WorkspaceService) Grouped(a, repo string) {}

func (s *WorkspaceService) WithCtx(ctx context.Context, root string) {}

func (s *WorkspaceService) NotPath(name string, count int) {}

type GitService struct{}

func (s *GitService) Rel(reldir string, filePath string) {}

type UnlistedService struct{}

func (s *UnlistedService) Ignored(path string) {}
`

// fakeOverrides classifies the Workspace fixture methods, which have no default capability.
const fakeOverrides = `package main

var remoteAccessOverrides = map[string]remoteserver.MethodAccess{
	"WorkspaceService.Grouped": {Cap: remoteserver.CapView, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 1, Kind: remoteserver.ResPath}}},
	"WorkspaceService.WithCtx": {Cap: remoteserver.CapView, Scope: remoteserver.ScopeResource, Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResPath}}},
	"WorkspaceService.NotPath": {Cap: remoteserver.CapView, Scope: remoteserver.ScopeGlobal},
	"GitService.Rel":           {Cap: remoteserver.CapGitWrite, Scope: remoteserver.ScopeGlobal},
}
`

// fakeDenied is a remote_denied.go with an empty denied set. The generator requires the file.
const fakeDenied = "package main\n\nvar remoteDeniedMethods = map[string]bool{}\n"

// writeFixture writes files into a new temp dir. remote_denied.go is added unless files has one.
func writeFixture(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	if _, ok := files[deniedFile]; !ok {
		files[deniedFile] = fakeDenied
	}
	for name, src := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// overridesSrc wraps override entries and optional exemption entries in the two generator-read vars.
func overridesSrc(entries, exemptions string) string {
	return "package main\n\nvar remoteAccessOverrides = map[string]remoteserver.MethodAccess{\n" + entries + "}\n\n" +
		"var remoteAccessIDExemptions = map[string]map[string]string{\n" + exemptions + "}\n"
}

func TestGeneratorGroupedAndContextParams(t *testing.T) {
	dir := writeFixture(t, map[string]string{
		"rpc_fake.go":                fakeRPC,
		"remote_access_overrides.go": fakeOverrides,
	})
	out := filepath.Join(dir, "out.go")
	accessOut := filepath.Join(dir, "access.go")

	cmd := exec.Command("go", "run", ".", "-dir", dir, "-out", out, "-access-out", accessOut)
	cmd.Dir = "."
	if msg, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("generator failed: %v\n%s", err, msg)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	src := string(data)

	want := map[string]string{
		"grouped second name":     `"WorkspaceService\.Grouped":\s*\{\{Index: 1\}\}`,
		"leading ctx not counted": `"WorkspaceService\.WithCtx":\s*\{\{Index: 0\}\}`,
		"relative kind":           `"GitService\.Rel":\s*\{\{Index: 0, Relative: true\}, \{Index: 1, Relative: true\}\}`,
	}
	for name, pat := range want {
		if !regexp.MustCompile(pat).MatchString(src) {
			t.Errorf("%s: pattern %s not found in:\n%s", name, pat, src)
		}
	}
	for _, absent := range []string{"NotPath", "Ignored"} {
		if regexp.MustCompile(absent).MatchString(src) {
			t.Errorf("%s should not appear in generated table:\n%s", absent, src)
		}
	}
}

const fakeAccessRPC = `package main

import "context"

type ChatService struct{}

func (s *ChatService) Start(boardID, provider string) {}

type TerminalService struct{}

func (s *TerminalService) Write(sessionID, data string) {}

func (s *TerminalService) Buffer(sessionID string) {}

type GitService struct{}

func (s *GitService) GetLog(repoPath, ref string) {}

func (s *GitService) StashList(ctx context.Context, repoPath string) {}
`

func TestInferAccess(t *testing.T) {
	dir := writeFixture(t, map[string]string{"rpc_access.go": fakeAccessRPC})
	table, err := accessFromDir(dir)
	if err != nil {
		t.Fatalf("accessFromDir: %v", err)
	}
	want := map[string]accessSpec{
		"ChatService.Start": {Cap: "CapChat", Scope: "ScopeResource",
			Resources: []resourceSpec{{Index: 0, Kind: "ResBoard"}}},
		"TerminalService.Write": {Cap: "CapTerminal", Scope: "ScopeResource",
			Resources: []resourceSpec{{Index: 0, Kind: "ResTerminalSession"}}},
		"GitService.GetLog": {Cap: "CapView", Scope: "ScopeResource",
			Resources: []resourceSpec{{Index: 0, Kind: "ResPath"}}},
	}
	for key, spec := range want {
		got, ok := table[key]
		if !ok {
			t.Errorf("%s missing from table", key)
			continue
		}
		if !reflect.DeepEqual(got, spec) {
			t.Errorf("%s = %+v, want %+v", key, got, spec)
		}
	}
	if got := table["TerminalService.Buffer"]; got.Cap != "CapTerminal" {
		t.Errorf("TerminalService.Buffer cap = %s, want CapTerminal (terminal reads stay terminal)", got.Cap)
	}
	if got := table["GitService.StashList"]; got.Cap != "CapGitWrite" {
		t.Errorf("GitService.StashList cap = %s, want CapGitWrite (service default)", got.Cap)
	}
}

// relativeAccessRPC names the three relative path parameters. They are validated as relative paths by
// PathGuard and must not be emitted as project resources.
const relativeAccessRPC = `package main

type FilesService struct{}

func (s *FilesService) Preview(repoPath, fileRef string) {}

type GitService struct{}

func (s *GitService) StageFile(repoPath, filePath string) {}

type WorkspaceService struct{}

func (s *WorkspaceService) ListRepoDir(repo, relDir string) {}
`

// TestRelativePathArgsAreNotProjectResources is the regression for a cloned repo on a remote server: a
// relative file or dir argument (fileRef, filePath, relDir) must be a Relative path arg, never a ResPath
// project resource. A ResPath forces an absolute path and denied every call with project <unresolved>.
func TestRelativePathArgsAreNotProjectResources(t *testing.T) {
	dir := writeFixture(t, map[string]string{"rpc_rel.go": relativeAccessRPC})
	pathSrc, accessSrc, err := generate(dir)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}

	wantPaths := map[string]string{
		"file ref":     `"FilesService\.Preview":\s*\{\{Index: 0\}, \{Index: 1, Relative: true, FileRef: true\}\}`,
		"file path":    `"GitService\.StageFile":\s*\{\{Index: 0\}, \{Index: 1, Relative: true\}\}`,
		"relative dir": `"WorkspaceService\.ListRepoDir":\s*\{\{Index: 0\}, \{Index: 1, Relative: true\}\}`,
	}
	for name, pat := range wantPaths {
		if !regexp.MustCompile(pat).MatchString(string(pathSrc)) {
			t.Errorf("path args (%s): pattern %s not found in:\n%s", name, pat, pathSrc)
		}
	}

	wantAccess := map[string]accessSpec{
		"FilesService.Preview":         {Cap: "CapView", Scope: "ScopeResource", Resources: []resourceSpec{{Index: 0, Kind: "ResPath"}}},
		"GitService.StageFile":         {Cap: "CapGitWrite", Scope: "ScopeResource", Resources: []resourceSpec{{Index: 0, Kind: "ResPath"}}},
		"WorkspaceService.ListRepoDir": {Cap: "CapView", Scope: "ScopeResource", Resources: []resourceSpec{{Index: 0, Kind: "ResPath"}}},
	}
	table, err := accessFromDir(dir)
	if err != nil {
		t.Fatalf("accessFromDir: %v", err)
	}
	for key, spec := range wantAccess {
		got, ok := table[key]
		if !ok {
			t.Errorf("%s missing from access table", key)
			continue
		}
		if !reflect.DeepEqual(got, spec) {
			t.Errorf("%s = %+v, want %+v (the relative path must not be a ResPath resource)", key, got, spec)
		}
	}
	if strings.Contains(string(accessSrc), "path#1") {
		t.Errorf("access review table names path#1 as a resource:\n%s", accessSrc)
	}
}

func TestInferAccessReportsUnclassified(t *testing.T) {
	src := "package main\n\ntype WorkspaceService struct{}\n\nfunc (s *WorkspaceService) Foo() {}\n"
	dir := writeFixture(t, map[string]string{"rpc_foo.go": src})
	_, err := accessFromDir(dir)
	if err == nil || !strings.Contains(err.Error(), "WorkspaceService.Foo") {
		t.Fatalf("accessFromDir error = %v, want unclassified WorkspaceService.Foo", err)
	}
}

func TestOverrideForUnknownMethodFails(t *testing.T) {
	dir := writeFixture(t, map[string]string{
		"rpc_access.go":              fakeAccessRPC,
		"remote_access_overrides.go": overridesSrc("\t\"WikiActiveBuilds\": {Cap: remoteserver.CapView, Scope: remoteserver.ScopeFiltered},\n", ""),
	})
	_, err := accessFromDir(dir)
	if err == nil || !strings.Contains(err.Error(), "override for unknown method") {
		t.Fatalf("accessFromDir error = %v, want override for unknown method", err)
	}
	if !strings.Contains(err.Error(), "WikiActiveBuilds") {
		t.Fatalf("error %v should name the unknown override", err)
	}
}

func TestOverrideWinsOverInference(t *testing.T) {
	// ChatService.Start infers chat + board. The override must replace that entirely.
	dir := writeFixture(t, map[string]string{
		"rpc_access.go": fakeAccessRPC,
		"remote_access_overrides.go": overridesSrc(
			"\t\"ChatService.Start\": {Cap: remoteserver.CapView, Scope: remoteserver.ScopeResource, "+
				"Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResBoard}}},\n", ""),
	})
	table, err := accessFromDir(dir)
	if err != nil {
		t.Fatalf("accessFromDir: %v", err)
	}
	want := accessSpec{Cap: "CapView", Scope: "ScopeResource", Resources: []resourceSpec{{Index: 0, Kind: "ResBoard"}}}
	if got := table["ChatService.Start"]; !reflect.DeepEqual(got, want) {
		t.Fatalf("ChatService.Start = %+v, want override %+v", got, want)
	}
}

func TestOverrideScopeShapeRejected(t *testing.T) {
	cases := map[string]string{
		"resource scope without resources": "\t\"ChatService.Start\": {Cap: remoteserver.CapView, Scope: remoteserver.ScopeResource},\n",
		"global scope with resources": "\t\"ChatService.Start\": {Cap: remoteserver.CapView, Scope: remoteserver.ScopeGlobal, " +
			"Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResBoard}}},\n",
		"filtered scope with resources": "\t\"ChatService.Start\": {Cap: remoteserver.CapView, Scope: remoteserver.ScopeFiltered, " +
			"Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResBoard}}},\n",
	}
	for name, entry := range cases {
		t.Run(name, func(t *testing.T) {
			dir := writeFixture(t, map[string]string{
				"rpc_access.go":              fakeAccessRPC,
				"remote_access_overrides.go": overridesSrc(entry, ""),
			})
			if _, err := accessFromDir(dir); err == nil {
				t.Fatal("accessFromDir succeeded, want a scope/resource shape error")
			}
		})
	}
}

func TestMissingDeniedFileFails(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "rpc_access.go"), []byte(fakeAccessRPC), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := accessFromDir(dir)
	if err == nil || !strings.Contains(err.Error(), deniedVar) {
		t.Fatalf("accessFromDir error = %v, want a missing %s error", err, deniedVar)
	}
}

// idFixture is a Canvas method with an id-named parameter that no resource kind covers.
const idFixture = `package main

type CanvasService struct{}

func (s *CanvasService) Move(ids []string) {}
`

func TestUncoveredIDParamFails(t *testing.T) {
	dir := writeFixture(t, map[string]string{
		"rpc_chat.go": "package main\n\ntype ChatService struct{}\n\nfunc (s *ChatService) Reply(requestID string) {}\n",
		"remote_access_overrides.go": overridesSrc(
			"\t\"ChatService.Reply\": {Cap: remoteserver.CapChat, Scope: remoteserver.ScopeGlobal},\n", ""),
	})
	_, err := accessFromDir(dir)
	if err == nil || !strings.Contains(err.Error(), "ChatService.Reply (requestID)") {
		t.Fatalf("accessFromDir error = %v, want uncovered ChatService.Reply (requestID)", err)
	}
}

func TestIsIDName(t *testing.T) {
	for _, name := range []string{"id", "ID", "ids", "Ids", "requestID", "requestId", "sessionIds", "fooID", "fooIDs", "fooId", "fooIds"} {
		if !isIDName(name) {
			t.Errorf("isIDName(%q) = false, want true", name)
		}
	}
	for _, name := range []string{"valid", "paid", "path", "name", "idle", "identity"} {
		if isIDName(name) {
			t.Errorf("isIDName(%q) = true, want false", name)
		}
	}
}

// camelIDFixture has a camelCase id parameter (fooId) that no resource kind covers.
const camelIDFixture = `package main

type ChatService struct{}

func (s *ChatService) Reply(requestId string) {}
`

func TestUncoveredCamelCaseIDParamFails(t *testing.T) {
	dir := writeFixture(t, map[string]string{
		"rpc_chat.go": camelIDFixture,
		"remote_access_overrides.go": overridesSrc(
			"\t\"ChatService.Reply\": {Cap: remoteserver.CapChat, Scope: remoteserver.ScopeGlobal},\n", ""),
	})
	_, err := accessFromDir(dir)
	if err == nil || !strings.Contains(err.Error(), "ChatService.Reply (requestId)") {
		t.Fatalf("accessFromDir error = %v, want uncovered ChatService.Reply (requestId)", err)
	}
}

func TestUncoveredIDsListParamFails(t *testing.T) {
	dir := writeFixture(t, map[string]string{
		"rpc_canvas.go": idFixture,
		"remote_access_overrides.go": overridesSrc(
			"\t\"CanvasService.Move\": {Cap: remoteserver.CapEdit, Scope: remoteserver.ScopeGlobal},\n", ""),
	})
	_, err := accessFromDir(dir)
	if err == nil || !strings.Contains(err.Error(), "CanvasService.Move (ids)") {
		t.Fatalf("accessFromDir error = %v, want uncovered CanvasService.Move (ids)", err)
	}
}

func TestExemptedIDParamPasses(t *testing.T) {
	dir := writeFixture(t, map[string]string{
		"rpc_chat.go": "package main\n\ntype ChatService struct{}\n\nfunc (s *ChatService) Reply(requestID string) {}\n",
		"remote_access_overrides.go": overridesSrc(
			"\t\"ChatService.Reply\": {Cap: remoteserver.CapChat, Scope: remoteserver.ScopeGlobal},\n",
			"\t\"ChatService.Reply\": {\"requestID\": \"permission request of the session\"},\n"),
	})
	if _, err := accessFromDir(dir); err != nil {
		t.Fatalf("accessFromDir: %v", err)
	}
}

func TestCoveredIDParamPasses(t *testing.T) {
	dir := writeFixture(t, map[string]string{
		"rpc_canvas.go": idFixture,
		"remote_access_overrides.go": overridesSrc(
			"\t\"CanvasService.Move\": {Cap: remoteserver.CapEdit, Scope: remoteserver.ScopeResource, "+
				"Resources: []remoteserver.ResourceArg{{Index: 0, Kind: remoteserver.ResThought, Each: true}}},\n", ""),
	})
	if _, err := accessFromDir(dir); err != nil {
		t.Fatalf("accessFromDir: %v", err)
	}
}

func TestStaleIDExemptionFails(t *testing.T) {
	dir := writeFixture(t, map[string]string{
		"rpc_chat.go": "package main\n\ntype ChatService struct{}\n\nfunc (s *ChatService) Reply(requestID string) {}\n",
		"remote_access_overrides.go": overridesSrc(
			"\t\"ChatService.Reply\": {Cap: remoteserver.CapChat, Scope: remoteserver.ScopeGlobal},\n",
			"\t\"ChatService.Reply\": {\"requestID\": \"ok\", \"formID\": \"gone\"},\n"),
	})
	_, err := accessFromDir(dir)
	if err == nil || !strings.Contains(err.Error(), "stale id exemption") {
		t.Fatalf("accessFromDir error = %v, want stale id exemption", err)
	}
}

func TestIDExemptionNeedsReason(t *testing.T) {
	dir := writeFixture(t, map[string]string{
		"rpc_chat.go": "package main\n\ntype ChatService struct{}\n\nfunc (s *ChatService) Reply(requestID string) {}\n",
		"remote_access_overrides.go": overridesSrc(
			"\t\"ChatService.Reply\": {Cap: remoteserver.CapChat, Scope: remoteserver.ScopeGlobal},\n",
			"\t\"ChatService.Reply\": {\"requestID\": \"  \"},\n"),
	})
	if _, err := accessFromDir(dir); err == nil || !strings.Contains(err.Error(), "needs a reason") {
		t.Fatalf("accessFromDir error = %v, want a reason error", err)
	}
}

// pathTableRPC has an unexported method, a denied method, and an exported issueRepo path parameter.
const pathTableRPC = `package main

type IssueService struct{}

func (s *IssueService) Show(repo string) {}

func (s *IssueService) emitIssue(repo string) {}

type WorkspaceService struct{}

func (s *WorkspaceService) SelectDirectory(dir string) {}

type CanvasService struct{}

func (s *CanvasService) LinkThoughtIssue(id, issueRepo string) {}
`

// pathTableDenied hides SelectDirectory, the way remote_denied.go does for real.
const pathTableDenied = "package main\n\nvar remoteDeniedMethods = map[string]bool{\"WorkspaceService.SelectDirectory\": true}\n"

// TestPathTableSkipsUnexportedAndDenied: the path table is checked by PathGuard before a call is dispatched, so it
// must list only methods a remote client can reach. An unexported method is not on the wire and a denied one is
// never dispatched; both would otherwise carry a stale path check.
func TestPathTableSkipsUnexportedAndDenied(t *testing.T) {
	dir := writeFixture(t, map[string]string{
		"rpc_paths.go":               pathTableRPC,
		deniedFile:                   pathTableDenied,
		"remote_access_overrides.go": overridesSrc("", "\t\"CanvasService.LinkThoughtIssue\": {\"id\": \"thought id; the issue repo path is checked\"},\n"),
	})
	pathSrc, _, err := generate(dir)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	src := string(pathSrc)
	for name, pat := range map[string]string{
		"issueRepo is a path": `"CanvasService\.LinkThoughtIssue":\s*\{\{Index: 1\}\}`,
		"exported repo path":  `"IssueService\.Show":\s*\{\{Index: 0\}\}`,
	} {
		if !regexp.MustCompile(pat).MatchString(src) {
			t.Errorf("%s: pattern %s not found in:\n%s", name, pat, src)
		}
	}
	for _, absent := range []string{"emitIssue", "SelectDirectory"} {
		if regexp.MustCompile(absent).MatchString(src) {
			t.Errorf("%s must not appear in the path table:\n%s", absent, src)
		}
	}
}
