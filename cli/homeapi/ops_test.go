package homeapi

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/quickreach"
)

// isolateHomeEnv points every store the built-in ops touch at a temp dir and
// returns the Quick Reach database path.
func isolateHomeEnv(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("FABRIK_HOME_DIR", filepath.Join(dir, "home"))
	t.Setenv("FABRIK_QUICK_REACH_DB", filepath.Join(dir, "qr", "quick-reach.db"))
	t.Setenv("FABRIK_CANVAS_DIR", filepath.Join(dir, "canvas"))
	t.Setenv("FABRIK_MEMORY_DIR", filepath.Join(dir, "memory"))
	return filepath.Join(dir, "qr", "quick-reach.db")
}

func TestDefaultRegistryHasAllOps(t *testing.T) {
	want := map[string]Risk{
		"docs.list":              RiskRead,
		"docs.read":              RiskRead,
		"system.info":            RiskRead,
		"projects.list":          RiskRead,
		"projects.defaultParent": RiskRead,
		"projects.create":        RiskAdditive,
		"quickreach.listGroups":  RiskRead,
		"quickreach.listItems":   RiskRead,
		"quickreach.addGroup":    RiskAdditive,
		"quickreach.addItem":     RiskAdditive,
		"quickreach.updateItem":  RiskChange,
		"quickreach.removeItem":  RiskDestructive,
		"quickreach.removeGroup": RiskDestructive,
		"settings.get":           RiskRead,
		"settings.set":           RiskChange,
		"issues.list":            RiskRead,
		"issues.create":          RiskAdditive,
		"memory.search":          RiskRead,
		"memory.save":            RiskAdditive,
		"memory.delete":          RiskDestructive,
	}
	reg := Default()
	for name, risk := range want {
		op, ok := reg.Lookup(name)
		if !ok {
			t.Errorf("op %s not registered", name)
			continue
		}
		if op.Risk != risk {
			t.Errorf("op %s risk = %s, want %s", name, op.Risk, risk)
		}
		if op.Doc == "" {
			t.Errorf("op %s has no Doc", name)
		}
	}
}

func TestProjectsCreateViaExec(t *testing.T) {
	isolateHomeEnv(t)
	parent := t.TempDir()
	repo := filepath.Join(t.TempDir(), "recent")
	requireDir(t, repo)
	res := Exec(context.Background(), Default(),
		`return fabrik.projects.create({name:'demo-app', parent_dir:'`+filepath.ToSlash(parent)+
			`', git_init:false, fabrik_init:false})`, ExecOptions{})
	if !res.OK {
		t.Fatalf("projects.create: OK=false Error=%q", res.Error)
	}
	m, ok := res.Result.(map[string]any)
	if !ok {
		t.Fatalf("result type = %T, want object", res.Result)
	}
	path, _ := m["path"].(string)
	if path == "" {
		t.Fatalf("missing path in %v", m)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("project folder not created: %v", err)
	}

	ctx := context.Background()
	projects, err := canvasstore.ListProjects(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(projects) != 1 {
		t.Fatalf("projects = %+v, want one", projects)
	}
	boards, err := canvasstore.ListBoards(ctx, projects[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(boards) != 1 || boards[0].Title != "Main" {
		t.Fatalf("boards = %+v, want Main", boards)
	}

	if err := canvasstore.SetGUIState(ctx, "fabrik.workspace.v1",
		`{"recents":["`+filepath.ToSlash(repo)+`"]}`); err != nil {
		t.Fatal(err)
	}
	got := Exec(ctx, Default(), `return fabrik.projects.defaultParent()`, ExecOptions{})
	if !got.OK {
		t.Fatalf("defaultParent: OK=false Error=%q", got.Error)
	}
	parentGot, _ := got.Result.(string)
	if filepath.Clean(parentGot) != filepath.Clean(filepath.Dir(repo)) {
		t.Fatalf("defaultParent = %q, want %q", parentGot, filepath.Dir(repo))
	}
}

func TestProjectsCreateEmitsProjectAddedHook(t *testing.T) {
	isolateHomeEnv(t)
	var got []ProjectAddedEvent
	SetProjectAddedHook(func(ev ProjectAddedEvent) { got = append(got, ev) })
	t.Cleanup(func() { SetProjectAddedHook(nil) })
	parent := t.TempDir()
	res := Exec(context.Background(), Default(),
		`return fabrik.projects.create({name:'hooked-app', parent_dir:'`+filepath.ToSlash(parent)+
			`', title:'Hooked App', git_init:false, fabrik_init:false})`, ExecOptions{})
	if !res.OK {
		t.Fatalf("projects.create: OK=false Error=%q", res.Error)
	}
	m, ok := res.Result.(map[string]any)
	if !ok {
		t.Fatalf("result type = %T, want object", res.Result)
	}
	if len(got) != 1 {
		t.Fatalf("project added hook calls = %d, want 1", len(got))
	}
	ev := got[0]
	if ev.BoardID != m["board_id"] || ev.ProjectID != m["project_id"] {
		t.Fatalf("hook event = %+v, want matching result ids %v", ev, m)
	}
	if ev.Title != "Hooked App" || ev.RepoPath != filepath.Join(parent, "hooked-app") || !ev.SwitchTo {
		t.Fatalf("hook event = %+v, want title/repo/switch_to set", ev)
	}
}

func requireDir(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
}

func TestQuickReachAddItemViaExec(t *testing.T) {
	dbPath := isolateHomeEnv(t)
	ctx := context.Background()
	reg := Default()

	res := Exec(ctx, reg, `return fabrik.quickreach.addItem({target:'https://example.com', group:'Links'})`, ExecOptions{})
	if !res.OK {
		t.Fatalf("OK=false, Error=%q", res.Error)
	}
	if res.ChangeSet == nil || len(res.ChangeSet.Changes) != 1 {
		t.Fatalf("change set = %+v, want one change", res.ChangeSet)
	}
	if res.ChangeSet.Changes[0].Undo == nil {
		t.Fatalf("addItem change has no undo")
	}
	if got := res.ChangeSet.Changes[0].Summary; got != `Quick Reach › Links › add "example.com"` {
		t.Errorf("summary = %q", got)
	}

	store, err := quickreach.OpenAt(ctx, dbPath)
	if err != nil {
		t.Fatal(err)
	}
	items, err := store.ListItems(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Kind != "url" {
		t.Fatalf("items = %+v, want one url item", items)
	}
	groups, err := store.ListGroups(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(groups) != 1 || groups[0].Name != "Links" {
		t.Fatalf("groups = %+v, want one group Links", groups)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	if _, err := UndoChangeSet(ctx, reg, res.ChangeSet.ID); err != nil {
		t.Fatalf("undo: %v", err)
	}
	if got := itemCount(t, dbPath); got != 0 {
		t.Fatalf("after undo items = %d, want 0", got)
	}
}

func TestQuickReachRemoveIsStaged(t *testing.T) {
	dbPath := isolateHomeEnv(t)
	ctx := context.Background()
	store, err := quickreach.OpenAt(ctx, dbPath)
	if err != nil {
		t.Fatal(err)
	}
	it, err := store.UpsertItem(ctx, quickreach.Item{Label: "keep", Kind: "url", Target: "https://a.test"})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	res := Exec(ctx, Default(), `return fabrik.quickreach.removeItem({id: '`+it.ID+`'})`, ExecOptions{})
	if !res.OK || res.ChangeSet == nil {
		t.Fatalf("removeItem: OK=%v err=%q cs=%v", res.OK, res.Error, res.ChangeSet)
	}
	if got := itemCount(t, dbPath); got != 1 {
		t.Fatalf("after staging items = %d, want 1", got)
	}
	if _, err := ApplyChangeSet(ctx, Default(), res.ChangeSet.ID); err != nil {
		t.Fatalf("apply: %v", err)
	}
	if got := itemCount(t, dbPath); got != 0 {
		t.Fatalf("after apply items = %d, want 0", got)
	}
}

func itemCount(t *testing.T, dbPath string) int {
	t.Helper()
	store, err := quickreach.OpenAt(context.Background(), dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if cerr := store.Close(); cerr != nil {
			t.Errorf("close quick reach store: %v", cerr)
		}
	}()
	items, err := store.ListItems(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return len(items)
}

func TestKindInference(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "tool.exe")
	txt := filepath.Join(dir, "notes.txt")
	for _, p := range []string{exe, txt} {
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cases := []struct {
		name, target, want string
	}{
		{"url", "https://example.com", "url"},
		{"dir", dir, "dir"},
		{"exe", exe, "binary"},
		{"file", txt, "file"},
		{"missing", filepath.Join(dir, "nope"), "command"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := inferItemKind(tc.target); got != tc.want {
				t.Errorf("inferItemKind(%q) = %q, want %q", tc.target, got, tc.want)
			}
		})
	}
}

func TestSettingsSetRefusesSecrets(t *testing.T) {
	isolateHomeEnv(t)
	ctx := context.Background()
	res := Exec(ctx, Default(),
		`return fabrik.settings.set({path:'acp.providers.opencode.api_key', value:'x'})`, ExecOptions{})
	if res.OK {
		t.Fatalf("OK=true, want refusal")
	}
	if res.ChangeSet != nil {
		t.Fatalf("refused call produced change set %+v", res.ChangeSet)
	}
	sets, err := ListChangeSets("")
	if err != nil {
		t.Fatal(err)
	}
	if len(sets) != 0 {
		t.Fatalf("change set files = %d, want 0", len(sets))
	}
}

func TestSettingsSetStagesAndApplies(t *testing.T) {
	isolateHomeEnv(t)
	ctx := context.Background()
	res := Exec(ctx, Default(),
		`return fabrik.settings.set({path:'acp.default_provider', value:'opencode'})`, ExecOptions{})
	if !res.OK || res.ChangeSet == nil {
		t.Fatalf("settings.set: OK=%v err=%q", res.OK, res.Error)
	}
	if res.ChangeSet.Status != "pending" {
		t.Fatalf("status = %s, want pending", res.ChangeSet.Status)
	}
	if got := res.ChangeSet.Changes[0].Summary; got != `Settings › acp.default_provider = "opencode"` {
		t.Errorf("summary = %q", got)
	}
	if _, err := ApplyChangeSet(ctx, Default(), res.ChangeSet.ID); err != nil {
		t.Fatalf("apply: %v", err)
	}
	cfg, err := canvasstore.GetCanvasConfig(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ACP.DefaultProvider != "opencode" {
		t.Fatalf("DefaultProvider = %q, want opencode", cfg.ACP.DefaultProvider)
	}
}

func TestDocsListAndRead(t *testing.T) {
	isolateHomeEnv(t)
	res := Exec(context.Background(), Default(), `
		const l = fabrik.docs.list();
		return {n: l.length, first: l[0], text: fabrik.docs.read(l[0])};`, ExecOptions{})
	if !res.OK {
		t.Fatalf("OK=false, Error=%q", res.Error)
	}
	m, ok := res.Result.(map[string]any)
	if !ok {
		t.Fatalf("Result type = %T", res.Result)
	}
	n, ok := m["n"].(float64)
	if !ok || n < 1 {
		t.Fatalf("docs.list empty")
	}
	text, ok := m["text"].(string)
	if !ok || strings.TrimSpace(text) == "" {
		t.Fatalf("docs.read returned empty text for %v", m["first"])
	}
}

func TestIssuesRequireExistingRepo(t *testing.T) {
	isolateHomeEnv(t)
	missing := filepath.ToSlash(filepath.Join(t.TempDir(), "missing"))
	res := Exec(context.Background(), Default(), `return fabrik.issues.list({repo: '`+missing+`'})`, ExecOptions{})
	if res.OK {
		t.Fatalf("OK=true for missing repo, want error")
	}
}

func TestSystemInfoAndSettingsGet(t *testing.T) {
	isolateHomeEnv(t)
	res := Exec(context.Background(), Default(),
		`return {info: fabrik.system.info(), cfg: fabrik.settings.get()}`, ExecOptions{})
	if !res.OK {
		t.Fatalf("OK=false, Error=%q", res.Error)
	}
	m, ok := res.Result.(map[string]any)
	if !ok {
		t.Fatalf("settings.get result type = %T, want object", res.Result)
	}
	info, ok := m["info"].(map[string]any)
	if !ok {
		t.Fatalf("system.info result type = %T, want object", m["info"])
	}
	if _, ok := info["quick_reach_db"]; !ok {
		t.Errorf("system.info missing quick_reach_db: %v", info)
	}
	if _, ok := m["cfg"].(map[string]any); !ok {
		t.Errorf("settings.get result type = %T, want object", m["cfg"])
	}
}

func TestSettingsGetMasksProviderEnv(t *testing.T) {
	isolateHomeEnv(t)
	ctx := context.Background()
	cfg, err := canvasstore.GetCanvasConfig(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ACP.Providers == nil {
		cfg.ACP.Providers = map[string]canvasstore.ACPProviderConfig{}
	}
	p := cfg.ACP.Providers["opencode"]
	p.Env = map[string]string{"ANTHROPIC_API_KEY": "sk-real"}
	p.ExtraArgs = []string{"--token=abc", "--verbose", "--api-key", "sk-split"}
	cfg.ACP.Providers["opencode"] = p
	dm := cfg.Decision.Models[canvasstore.DecisionModelJev]
	dm.APIKey = "sk-decision-real"
	cfg.Decision.Models[canvasstore.DecisionModelJev] = dm
	if _, serr := canvasstore.SaveCanvasConfig(ctx, canvasstore.SaveCanvasConfigInput{Config: cfg}); serr != nil {
		t.Fatal(serr)
	}

	res := Exec(ctx, Default(), `return fabrik.settings.get()`, ExecOptions{})
	if !res.OK {
		t.Fatalf("OK=false, Error=%q", res.Error)
	}
	out, err := json.Marshal(res.Result)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(out), "sk-real") {
		t.Fatalf("settings.get leaked provider env secret: %s", out)
	}
	if strings.Contains(string(out), "abc") {
		t.Fatalf("settings.get leaked token extra arg: %s", out)
	}
	if strings.Contains(string(out), "sk-split") {
		t.Fatalf("settings.get leaked value after a secret flag in extra args: %s", out)
	}
	if strings.Contains(string(out), "sk-decision-real") || strings.Contains(string(out), "api_key_preview") {
		t.Fatalf("settings.get leaked decision api key or preview: %s", out)
	}
	if !strings.Contains(string(out), `"api_key_set":true`) {
		t.Fatalf("settings.get dropped api_key_set for decision model: %s", out)
	}
	if !strings.Contains(string(out), "ANTHROPIC_API_KEY") {
		t.Fatalf("settings.get dropped env key name: %s", out)
	}
	if !strings.Contains(string(out), "--verbose") {
		t.Fatalf("settings.get dropped harmless extra arg: %s", out)
	}
}

func TestIssuesListDoesNotCreateStore(t *testing.T) {
	isolateHomeEnv(t)
	repo := t.TempDir()
	script := `return fabrik.issues.list({repo: '` + filepath.ToSlash(repo) + `'})`
	res := Exec(context.Background(), Default(), script, ExecOptions{})
	if res.OK {
		t.Fatalf("OK=true for repo without issue store, want error")
	}
	if _, err := os.Stat(filepath.Join(repo, ".fabrik")); !os.IsNotExist(err) {
		t.Fatalf(".fabrik created by issues.list (stat err=%v)", err)
	}
}

func TestSettingsSetRejectsMaskedValue(t *testing.T) {
	cases := []string{
		`{"path":"acp.default_provider","value":"••••"}`,
		`{"path":"acp.providers.opencode.env.FOO","value":"prefix ••••"}`,
		`{"path":"acp.providers.opencode.extra_args","value":["--x","••••"]}`,
		`{"path":"acp.default_provider","value":{"a":["ok",{"b":"••••"}]}}`,
	}
	for _, c := range cases {
		err := validateSetArgs(json.RawMessage(c))
		if err == nil {
			t.Errorf("validateSetArgs(%s) = nil, want masked placeholder error", c)
			continue
		}
		if !strings.Contains(err.Error(), "masked placeholder") {
			t.Errorf("validateSetArgs(%s) error = %q, want masked placeholder message", c, err)
		}
	}
	if err := validateSetArgs(json.RawMessage(`{"path":"acp.providers.opencode.env.FOO","value":"real"}`)); err != nil {
		t.Errorf("real value rejected: %v", err)
	}
}

func TestSettingsSetRejectsProviderObjectReplace(t *testing.T) {
	refused := []string{
		`{"path":"acp.providers","value":{}}`,
		`{"path":"acp.providers.opencode","value":{"env":{}}}`,
		`{"path":"acp.providers.opencode.env","value":{"A":"b"}}`,
		`{"path":"acp.providers.opencode.extra_args","value":{}}`,
	}
	for _, c := range refused {
		err := validateSetArgs(json.RawMessage(c))
		if err == nil {
			t.Errorf("validateSetArgs(%s) = nil, want whole-object refusal", c)
			continue
		}
		if !strings.Contains(err.Error(), "set individual keys") {
			t.Errorf("validateSetArgs(%s) error = %q, want individual-keys message", c, err)
		}
	}
	if err := validateSetArgs(json.RawMessage(`{"path":"acp.providers.opencode.env.FOO","value":"bar"}`)); err != nil {
		t.Errorf("leaf provider env key rejected: %v", err)
	}
}
