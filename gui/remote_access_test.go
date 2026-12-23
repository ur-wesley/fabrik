package main

import (
	"context"
	"reflect"
	"testing"

	"github.com/ur-wesley/fabrik/gui/internal/events"
	"github.com/ur-wesley/fabrik/gui/internal/remoteserver"
)

// dispatcherForRemote builds the dispatcher exactly as startRemoteServer does, with the terminal on.
func dispatcherForRemote(t *testing.T) *remoteserver.Dispatcher {
	t.Helper()
	isolateEngineState(t)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	hub := events.NewHub(events.NewMulti())
	core := newCoreServices(ctx, hub, "test")
	t.Cleanup(core.shutdown)
	cfg := remoteserver.Config{Terminal: true}
	return remoteserver.NewDispatcher(buildRemoteServiceMap(core, "test", cfg, nil), remoteDeniedMethods)
}

func TestEveryRemoteMethodClassified(t *testing.T) {
	d := dispatcherForRemote(t)
	methods := d.Methods()
	if len(methods) == 0 {
		t.Fatal("dispatcher has no methods")
	}
	for _, m := range methods {
		access, ok := remoteAccess[m]
		if !ok {
			t.Errorf("%s has no access entry", m)
			continue
		}
		switch access.Scope {
		case remoteserver.ScopeResource:
			if len(access.Resources) == 0 {
				t.Errorf("%s is ScopeResource with no resources", m)
			}
		case remoteserver.ScopeFiltered:
			if remoteResultFilters[m] == nil {
				t.Errorf("%s is ScopeFiltered but has no result filter", m)
			}
		case remoteserver.ScopeGlobal:
		default:
			t.Errorf("%s has unknown scope %q", m, access.Scope)
		}
		if access.Cap == "" {
			t.Errorf("%s has no capability", m)
		}
	}
	for m := range remoteResultFilters {
		if access, ok := remoteAccess[m]; !ok || access.Scope != remoteserver.ScopeFiltered {
			t.Errorf("result filter %s has no ScopeFiltered access entry", m)
		}
	}
}

func TestDeniedMethodsStayDenied(t *testing.T) {
	d := dispatcherForRemote(t)
	if len(remoteDeniedMethods) == 0 {
		t.Fatal("remoteDeniedMethods is empty")
	}
	for m := range remoteDeniedMethods {
		if d.Has(m) {
			t.Errorf("denied method %s is dispatchable", m)
		}
	}
}

// globalNonViewAllowed lists every dispatchable global method that needs a capability above view. Each
// one changes machine-wide state that no single project owns, so none can be checked per project. A new
// method of that kind fails TestGlobalNonViewMethodsAreReviewed until it is reviewed and listed here.
//
//nolint:gochecknoglobals // review list read by the test only.
var globalNonViewAllowed = map[string]string{
	"CanvasService.ResetConfig":             "resets the machine-wide canvas config file",
	"CanvasService.SaveConfig":              "writes the machine-wide canvas config file",
	"CanvasService.TestDecisionModel":       "runs a decision-model probe with the host's provider settings",
	"ChatService.InstallOrUpdateProvider":   "installs an agent CLI into the host's tool directory",
	"ChatService.UpdateAllProviders":        "updates every agent CLI installed on the host",
	"ChatService.LogoutProvider":            "logs a provider CLI out of the host's account",
	"ChatService.StartProviderAuthSession":  "starts an interactive provider login/logout PTY on the host",
	"ChatService.WriteProviderAuthSession":  "types into an interactive provider login/logout PTY on the host",
	"ChatService.ResizeProviderAuthSession": "resizes an interactive provider login/logout PTY on the host",
	"ChatService.CloseProviderAuthSession":  "closes an interactive provider login/logout PTY on the host",
	"ChatService.UpdateT3EngineConfig":      "updates t3 engine baseDir and binaryPath in settings.toml and restarts the engine",
	"ChatService.RestartT3Engine":           "restarts the local t3 engine process on the host",
	"ChatService.InstallOrUpdateT3Engine":   "installs or updates the t3 binary on the host",
	"ChatService.RefreshT3Providers":        "triggers a live provider probe in the host t3 engine",
	"ChatService.UpdateT3ServerSettings":    "updates host-wide t3 server settings",
	"TerminalService.DetectShells":          "lists the shells installed on the host; gated by the terminal capability",
	"ServerInfoService.ListListeningPorts":  "lists the host's listening TCP ports; gated by the port-forward capability and server ceiling",
	"SyncService.GlobalInit":                "configures and clones the host's personal global sync repo",
	"SyncService.GlobalPull":                "imports the host's personal global memory, canvas, and flows",
	"SyncService.GlobalPush":                "exports and pushes the host's personal global memory, canvas, and flows",
	"SyncService.GlobalSync":                "pulls then pushes the host's personal global sync repo",
	"WorkflowService.UnkernelCacheDir":      "creates the shared ~/.fabrik/cache/unkernel directory for the flow runner",
	"WorkspaceService.InstallOrUpdateRTK":   "installs or updates the RTK binary on the host",
	"TeamService.AddSquadMember":            "manages machine-wide squad roster entries in ~/.fabrik/canvas.db",
	"TeamService.ArchiveAgent":              "archives a machine-wide agent profile in ~/.fabrik/canvas.db",
	"TeamService.ArchiveSquad":              "archives a machine-wide squad in ~/.fabrik/canvas.db",
	"TeamService.CreateAgent":               "creates a machine-wide agent profile in ~/.fabrik/canvas.db",
	"TeamService.CreateSkill":               "creates a machine-wide skill in ~/.fabrik/canvas.db",
	"TeamService.CreateSquad":               "creates a machine-wide squad in ~/.fabrik/canvas.db",
	"TeamService.DeleteSkill":               "deletes a machine-wide skill in ~/.fabrik/canvas.db",
	"TeamService.DeleteSkillFile":           "deletes a supporting file from a machine-wide skill",
	"TeamService.DuplicateAgent":            "duplicates a machine-wide agent profile in ~/.fabrik/canvas.db",
	"TeamService.ImportLocalSkillDir":       "imports a skill directory from the host into ~/.fabrik/canvas.db",
	"TeamService.ImportSkillURL":            "imports a skill from a URL into ~/.fabrik/canvas.db",
	"TeamService.RefreshSkillFromSource":    "refreshes an imported skill from its upstream source URL",
	"TeamService.RemoveSquadMember":         "removes a member from a machine-wide squad in ~/.fabrik/canvas.db",
	"TeamService.RestoreAgent":              "restores an archived machine-wide agent profile",
	"TeamService.SetAgentSkillEnabled":      "toggles a skill binding on a machine-wide agent profile",
	"TeamService.SetSquadLeader":            "updates the lead agent of a machine-wide squad",
	"TeamService.UpdateAgent":               "updates a machine-wide agent profile in ~/.fabrik/canvas.db",
	"TeamService.UpdateSkill":               "updates a machine-wide skill in ~/.fabrik/canvas.db",
	"TeamService.UpdateSquad":               "updates a machine-wide squad in ~/.fabrik/canvas.db",
	"TeamService.UpsertSkillFile":           "creates or updates a supporting file in a machine-wide skill",
	"TeamService.CreateQuickAction":         "creates a machine-wide quick action in ~/.fabrik/canvas.db",
	"TeamService.UpdateQuickAction":         "updates a machine-wide quick action in ~/.fabrik/canvas.db",
	"TeamService.ArchiveQuickAction":        "archives a machine-wide quick action",
	"TeamService.RestoreQuickAction":        "restores a machine-wide quick action",
	"TeamService.DraftAgentWithAI":          "runs a paid LLM CLI on the host to draft an agent profile",
}

func TestGlobalNonViewMethodsAreReviewed(t *testing.T) {
	d := dispatcherForRemote(t)
	for _, m := range d.Methods() {
		access, ok := remoteAccess[m]
		if !ok || access.Scope != remoteserver.ScopeGlobal || access.Cap == remoteserver.CapView {
			continue
		}
		if _, reviewed := globalNonViewAllowed[m]; !reviewed {
			t.Errorf("%s is global with capability %s: deny it in remoteDeniedMethods or review it in globalNonViewAllowed", m, access.Cap)
		}
	}
	for m := range globalNonViewAllowed {
		access, ok := remoteAccess[m]
		if !d.Has(m) || !ok || access.Scope != remoteserver.ScopeGlobal || access.Cap == remoteserver.CapView {
			t.Errorf("globalNonViewAllowed entry %s is stale: it is not a dispatchable global non-view method", m)
		}
	}
}

// TestWorkflowTriggerAndSaveRequireRepo (R33): the table must keep the repo arguments of TestFireTrigger and Save
// required, so an empty repo cannot run in the server's working directory or write a machine-wide workflow.
func TestWorkflowTriggerAndSaveRequireRepo(t *testing.T) {
	for _, m := range []string{"WorkflowService.TestFireTrigger", "WorkflowService.Save"} {
		access, ok := remoteAccess[m]
		if !ok {
			t.Fatalf("%s has no access entry", m)
		}
		for _, ra := range access.Resources {
			if ra.Optional && (ra.Kind == remoteserver.ResPath || ra.Kind == remoteserver.ResProject) {
				t.Errorf("%s argument %d (%s) must not be Optional (R33)", m, ra.Index, ra.Kind)
			}
		}
	}
}

// TestReadOnlyMethodsAreView: these methods only read, so a view device must be able to call them. They were
// classified by the service default (edit, run) before, which denied every read-only remote device.
func TestReadOnlyMethodsAreView(t *testing.T) {
	for _, m := range []string{
		"MemoryService.Detail",
		"MemoryService.Stats",
		"MemoryService.Diagnostics",
		"MemoryService.Timeline",
		"IssueService.Ready",
		"GraphService.GodNodes",
	} {
		access, ok := remoteAccess[m]
		if !ok {
			t.Fatalf("%s has no access entry", m)
		}
		if access.Cap != remoteserver.CapView {
			t.Errorf("%s capability = %s, want view", m, access.Cap)
		}
		if access.Scope != remoteserver.ScopeResource || len(access.Resources) != 1 ||
			access.Resources[0] != (remoteserver.ResourceArg{Index: 0, Kind: remoteserver.ResPath}) {
			t.Errorf("%s = %+v, want the repo path resource at index 0", m, access)
		}
	}
}

// TestTeamServiceRunQuickActionIsRepoScoped: running a quick action hands work to the scheduler for one repo, so
// the repo path is checked and the capability is run rather than edit.
func TestTeamServiceRunQuickActionIsRepoScoped(t *testing.T) {
	want := remoteserver.MethodAccess{
		Cap:       remoteserver.CapRun,
		Scope:     remoteserver.ScopeResource,
		Resources: []remoteserver.ResourceArg{{Index: 1, Kind: remoteserver.ResPath}},
	}
	if got := remoteAccess["TeamService.RunQuickAction"]; !reflect.DeepEqual(got, want) {
		t.Fatalf("TeamService.RunQuickAction = %+v, want %+v", got, want)
	}
}

// TestTeamServiceListSquadActivityIsFiltered: squad activity rows name a repo, so the answer is filtered per device
// instead of being sent unfiltered to every device.
func TestTeamServiceListSquadActivityIsFiltered(t *testing.T) {
	want := remoteserver.MethodAccess{Cap: remoteserver.CapView, Scope: remoteserver.ScopeFiltered}
	if got := remoteAccess["TeamService.ListSquadActivity"]; !reflect.DeepEqual(got, want) {
		t.Fatalf("TeamService.ListSquadActivity = %+v, want %+v", got, want)
	}
	if remoteResultFilters["TeamService.ListSquadActivity"] == nil {
		t.Fatal("TeamService.ListSquadActivity has no result filter")
	}
}

// TestTeamServiceDraftAgentWithAIRequiresChat: drafting spends a paid LLM call on the host, so it needs chat.
func TestTeamServiceDraftAgentWithAIRequiresChat(t *testing.T) {
	access, ok := remoteAccess["TeamService.DraftAgentWithAI"]
	if !ok {
		t.Fatal("TeamService.DraftAgentWithAI has no access entry")
	}
	if access.Cap != remoteserver.CapChat {
		t.Fatalf("TeamService.DraftAgentWithAI capability = %s, want chat", access.Cap)
	}
}

// TestOptionalGlobalRepoPathRPCs: these methods answer machine-wide questions when the repo path is empty, so the
// argument is Optional; a non-empty path is still checked like any other repo resource.
func TestOptionalGlobalRepoPathRPCs(t *testing.T) {
	for m, index := range map[string]int{
		"WorkspaceService.GetMCPHostStatus":  0,
		"WorkspaceService.RegisterFabrikMCP": 1,
		"WorkspaceService.GetRTKGain":        0,
		"ChatService.UsageAndErrorAnalytics": 0,
	} {
		access, ok := remoteAccess[m]
		if !ok {
			t.Fatalf("%s has no access entry", m)
		}
		found := false
		for _, ra := range access.Resources {
			if ra.Index != index || ra.Kind != remoteserver.ResPath {
				continue
			}
			found = true
			if !ra.Optional {
				t.Errorf("%s argument %d must be Optional: an empty repo path means machine-wide", m, index)
			}
		}
		if !found {
			t.Errorf("%s has no repo path resource at argument %d: %+v", m, index, access.Resources)
		}
	}
}
