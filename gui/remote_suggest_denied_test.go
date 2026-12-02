package main

import "testing"

// Remote clients reach folder suggestions only through ServerInfoService.SuggestDirectories, which
// is confined to the shared roots. The core WorkspaceService method is denied and has no path table.
func TestSuggestDirectoriesIsDeniedForRemotesOnly(t *testing.T) {
	if !remoteDeniedMethods["WorkspaceService.SuggestDirectories"] {
		t.Fatal("WorkspaceService.SuggestDirectories must be denied to remote callers")
	}
	if _, ok := remotePathArgs["WorkspaceService.SuggestDirectories"]; ok {
		t.Fatal("remotePathArgs must not list WorkspaceService.SuggestDirectories (denied, see the generator's excluded set)")
	}
}
