package main

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestWorkspaceServiceCheckRTKAndGain(t *testing.T) {
	useTempCanvasDir(t)

	dir := t.TempDir()
	var fakeRTK string
	if runtime.GOOS == "windows" {
		fakeRTK = filepath.Join(dir, "rtk.cmd")
		script := `@echo off
if "%~1"=="--version" (
  echo rtk 0.48.0
  exit /b 0
)
if "%~1"=="gain" (
  echo {"summary":{"total_commands":7,` +
			`"total_input":1000,"total_output":250,` +
			`"total_saved":750,"avg_savings_pct":75.0,"total_time_ms":100,"avg_time_ms":14}}
  exit /b 0
)
`
		if err := os.WriteFile(fakeRTK, []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	} else {
		fakeRTK = filepath.Join(dir, "rtk")
		script := `#!/bin/sh
if [ "$1" = "--version" ]; then
  echo "rtk 0.48.0"
  exit 0
fi
if [ "$1" = "gain" ]; then
  echo '{"summary":{"total_commands":7,` +
			`"total_input":1000,"total_output":250,` +
			`"total_saved":750,"avg_savings_pct":75.0,"total_time_ms":100,"avg_time_ms":14}}'
  exit 0
fi
`
		if err := os.WriteFile(fakeRTK, []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("RTK_BIN", fakeRTK)

	svc := &WorkspaceService{}
	st := svc.CheckRTK()
	if !st.Installed || st.Version != "0.48.0" || st.Source != "env" {
		t.Fatalf("CheckRTK = %+v, want installed=true version=0.48.0 source=env", st)
	}
	if !st.Enabled || !st.AutoRewriteWorkflows {
		t.Fatalf("expected default enabled + auto_rewrite_workflows true, got %+v", st)
	}

	gain := svc.GetRTKGain("")
	if !gain.Available || gain.TotalCommands != 7 || gain.TotalSaved != 750 {
		t.Fatalf("GetRTKGain = %+v", gain)
	}
}
