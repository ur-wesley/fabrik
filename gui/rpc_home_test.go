package main

import (
	"context"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/ur-wesley/fabrik/cli/homeapi"
	"github.com/ur-wesley/fabrik/cli/quickreach"
	"github.com/ur-wesley/fabrik/gui/internal/events"
)

func TestIsHomeExecTool(t *testing.T) {
	yes := []string{"fabrik_exec", "fabrik_fabrik_exec", "mcp__fabrik__fabrik_exec", " FABRIK_EXEC "}
	for _, name := range yes {
		if !isHomeExecTool(name) {
			t.Errorf("isHomeExecTool(%q) = false, want true", name)
		}
	}
	no := []string{"fabrik_execute_flow", "exec", ""}
	for _, name := range no {
		if isHomeExecTool(name) {
			t.Errorf("isHomeExecTool(%q) = true, want false", name)
		}
	}
}

func TestHomeServiceApplyEmits(t *testing.T) {
	t.Setenv("FABRIK_HOME_DIR", t.TempDir())
	dbPath := filepath.Join(t.TempDir(), "quick-reach.db")
	t.Setenv("FABRIK_QUICK_REACH_DB", dbPath)
	useTempCanvasDir(t)
	ctx := context.Background()
	reg := homeapi.Default()

	// Additive op runs immediately and yields the item id.
	added := homeapi.Exec(ctx, reg,
		`return fabrik.quickreach.addItem({target:'https://example.com'})`, homeapi.ExecOptions{})
	if !added.OK {
		t.Fatalf("addItem: %s", added.Error)
	}
	store, err := quickreach.OpenAt(ctx, dbPath)
	if err != nil {
		t.Fatal(err)
	}
	items, err := store.ListItems(ctx)
	if closeErr := store.Close(); closeErr != nil {
		t.Fatalf("close: %v", closeErr)
	}
	if err != nil || len(items) != 1 {
		t.Fatalf("items = %+v, err = %v", items, err)
	}
	id := items[0].ID

	// Destructive op is staged as a pending change set.
	staged := homeapi.Exec(ctx, reg, "fabrik.quickreach.removeItem({id: '"+id+"'})", homeapi.ExecOptions{})
	if !staged.OK || staged.ChangeSet == nil {
		t.Fatalf("removeItem: ok=%v err=%q", staged.OK, staged.Error)
	}
	setID := staged.ChangeSet.ID

	var mu sync.Mutex
	var got []HomeChangedEvent
	rec := events.Func(func(name string, payload any) {
		if name != HomeEventChanged {
			return
		}
		mu.Lock()
		defer mu.Unlock()
		if ev, ok := payload.(HomeChangedEvent); ok {
			got = append(got, ev)
		}
	})

	svc := &HomeService{emit: rec}
	cs, err := svc.ApplyChangeSet(setID)
	if err != nil {
		t.Fatalf("ApplyChangeSet: %v", err)
	}
	if cs == nil || cs.Status != "applied" {
		t.Fatalf("change set = %+v, want applied", cs)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(got) != 1 {
		t.Fatalf("home-changed emits = %d, want 1", len(got))
	}
	if want := []string{"quickreach"}; !reflect.DeepEqual(got[0].Namespaces, want) {
		t.Errorf("namespaces = %v, want %v", got[0].Namespaces, want)
	}
}

func TestHomeChangeSetNamespaces(t *testing.T) {
	cs := homeapi.ChangeSet{Changes: []homeapi.Change{
		{Op: "quickreach.addItem"},
		{Op: "quickreach.removeItem"},
		{Op: "settings.set"},
	}}
	got := homeNamespaces(cs)
	if want := []string{"quickreach", "settings"}; !reflect.DeepEqual(got, want) {
		t.Errorf("homeNamespaces = %v, want %v", got, want)
	}
	if !strings.Contains(strings.Join(got, ","), "settings") {
		t.Error("expected settings namespace")
	}
}
