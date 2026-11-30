package canvasapi

import (
	"reflect"
	"testing"
)

func TestGUIStateRoundTrip(t *testing.T) {
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	ResetForTest()
	t.Cleanup(ResetForTest)

	if err := SetGUIStateBatch(map[string]string{
		"fabrik.workspace.v1": `{"openTabs":["C:/repo/a"]}`,
		"fabrik.screen.v1":    "tasks",
	}); err != nil {
		t.Fatalf("SetGUIStateBatch: %v", err)
	}

	got, ok, err := GetGUIState("fabrik.screen.v1")
	if err != nil || !ok || got != "tasks" {
		t.Fatalf("GetGUIState: got (%q, %v, %v)", got, ok, err)
	}

	all, err := GetAllGUIState()
	if err != nil {
		t.Fatalf("GetAllGUIState: %v", err)
	}
	want := map[string]string{
		"fabrik.screen.v1":    "tasks",
		"fabrik.workspace.v1": `{"openTabs":["C:/repo/a"]}`,
	}
	if !reflect.DeepEqual(all, want) {
		t.Fatalf("GetAllGUIState: got %#v, want %#v", all, want)
	}

	if err := DeleteGUIStateKeys([]string{"fabrik.screen.v1"}); err != nil {
		t.Fatalf("DeleteGUIStateKeys: %v", err)
	}
	if _, ok, err := GetGUIState("fabrik.screen.v1"); err != nil || ok {
		t.Fatalf("expected deleted key, got ok=%v err=%v", ok, err)
	}
}
