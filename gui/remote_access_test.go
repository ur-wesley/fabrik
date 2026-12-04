package main

import (
	"context"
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
	"CanvasService.ResetConfig":            "resets the machine-wide canvas config file",
	"CanvasService.SaveConfig":             "writes the machine-wide canvas config file",
	"CanvasService.TestDecisionModel":      "runs a decision-model probe with the host's provider settings",
	"ChatService.InstallOrUpdateProvider":  "installs an agent CLI into the host's tool directory",
	"ChatService.UpdateAllProviders":       "updates every agent CLI installed on the host",
	"TerminalService.DetectShells":         "lists the shells installed on the host; gated by the terminal capability",
	"ServerInfoService.ListListeningPorts": "lists the host's listening TCP ports; gated by the port-forward capability and server ceiling",
	"SyncService.GlobalInit":               "configures and clones the host's personal global sync repo",
	"SyncService.GlobalPull":               "imports the host's personal global memory, canvas, and flows",
	"SyncService.GlobalPush":               "exports and pushes the host's personal global memory, canvas, and flows",
	"SyncService.GlobalSync":               "pulls then pushes the host's personal global sync repo",
	"WorkflowService.UnkernelCacheDir":     "creates the shared ~/.fabrik/cache/unkernel directory for the flow runner",
	"WorkspaceService.InstallOrUpdateRTK":  "installs or updates the RTK binary on the host",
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
