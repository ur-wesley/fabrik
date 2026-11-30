//go:build windows

package desktop

import "testing"

func TestWindowsExplorerCmdLines(t *testing.T) {
	sel := buildWindowsExplorerSelectCmdLine(`C:\My Repo\src\file 1.go`)
	wantSel := `explorer.exe /select,"C:\My Repo\src\file 1.go"`
	if sel != wantSel {
		t.Fatalf("select cmdline = %q, want %q", sel, wantSel)
	}

	dir := buildWindowsExplorerDirCmdLine(`C:\My Repo\src\`)
	wantDir := `explorer.exe "C:\My Repo\src"`
	if dir != wantDir {
		t.Fatalf("dir cmdline = %q, want %q", dir, wantDir)
	}
}
