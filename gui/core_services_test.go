package main

import (
	"reflect"
	"sort"
	"strings"
	"testing"
)

// newTestCoreServices returns a coreServices with every remote-capable service populated.
func newTestCoreServices() *coreServices {
	return &coreServices{
		Workspace:     &WorkspaceService{},
		Issues:        &IssueService{},
		Memory:        &MemoryService{},
		Graph:         &GraphService{},
		Git:           &GitService{},
		Terminal:      &TerminalService{},
		Canvas:        &CanvasService{},
		Chat:          &ChatService{},
		Scheduler:     &SchedulerService{},
		Workflows:     &WorkflowService{},
		Home:          &HomeService{},
		Files:         &FilesService{},
		ProjectConfig: &ProjectConfigService{},
		Sync:          &SyncService{},
		Team:          &TeamService{},
	}
}

func TestRemoteServiceMapNames(t *testing.T) {
	c := newTestCoreServices()

	got := make([]string, 0)
	for k := range c.remoteServiceMap(true) {
		got = append(got, k)
	}
	sort.Strings(got)
	want := []string{
		"CanvasService", "ChatService", "FilesService", "GitService", "GraphService", "HomeService",
		"IssueService", "MemoryService", "ProjectConfigService", "SchedulerService", "SyncService",
		"TeamService", "TerminalService", "WorkflowService", "WorkspaceService",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("remoteServiceMap(true) keys = %v, want %v", got, want)
	}

	disabled := c.remoteServiceMap(false)
	if _, ok := disabled["TerminalService"]; ok {
		t.Fatal("remoteServiceMap(false) must omit TerminalService")
	}
	if len(disabled) != len(want)-1 {
		t.Fatalf("remoteServiceMap(false) has %d keys, want %d", len(disabled), len(want)-1)
	}
}

func TestRemoteDeniedMethodsExist(t *testing.T) {
	m := newTestCoreServices().remoteServiceMap(true)
	if len(remoteDeniedMethods) == 0 {
		t.Fatal("remoteDeniedMethods is empty")
	}
	for entry := range remoteDeniedMethods {
		svcName, method, ok := strings.Cut(entry, ".")
		if !ok {
			t.Fatalf("denied entry %q is not Svc.Method", entry)
		}
		svc, found := m[svcName]
		if !found {
			t.Fatalf("denied entry %q: no service %q in remoteServiceMap", entry, svcName)
		}
		if _, found := reflect.TypeOf(svc).MethodByName(method); !found {
			t.Fatalf("denied entry %q: method %q not found on %T", entry, method, svc)
		}
	}
	for _, must := range []string{
		"WorkspaceService.SelectDirectory",
		"WorkspaceService.SelectCLIBinary",
		"WorkspaceService.ClearCustomCLIPath",
		"WorkspaceService.SuggestDirectories",
		"SchedulerService.RecoverOrphans",
	} {
		if !remoteDeniedMethods[must] {
			t.Fatalf("remoteDeniedMethods must include %s", must)
		}
	}
}
