//go:build !headless

package main

import (
	"strings"
	"sync"
	"testing"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/gui/internal/events"
)

type ideasEventSpy struct {
	mu     sync.Mutex
	names  []string
	values []any
}

func (s *ideasEventSpy) Emit(name string, data any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.names = append(s.names, name)
	s.values = append(s.values, data)
}

func (s *ideasEventSpy) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.names)
}

func setupIdeasGuiTest(t *testing.T) {
	t.Helper()
	t.Setenv("FABRIK_CANVAS_DIR", t.TempDir())
	t.Setenv("FABRIK_CANVAS_FAKE", "1")
	canvasapi.ResetForTest()
	t.Cleanup(func() {
		canvasapi.SetIdeasRunner(nil)
		canvasapi.ResetForTest()
	})
}

func TestIdeasServiceIsNotInRemoteServiceMap(t *testing.T) {
	m := newTestCoreServices().remoteServiceMap(true)
	if _, ok := m["IdeasService"]; ok {
		t.Fatal("IdeasService must stay desktop-only and out of remoteServiceMap")
	}
}

func TestIdeasChangedEventUsesUIHubOnly(t *testing.T) {
	uiSpy := &ideasEventSpy{}
	engineSpy := &ideasEventSpy{}
	uiHub := events.NewHub(uiSpy)
	app := &App{
		emit:  events.NewHub(engineSpy),
		ui:    uiHub,
		Ideas: &IdeasService{emit: uiHub},
	}
	app.emitIdeasChanged()

	if uiSpy.count() != 1 {
		t.Fatalf("ui hub got %d events, want 1", uiSpy.count())
	}
	if engineSpy.count() != 0 {
		t.Fatalf("shared engine hub got %d events, want 0", engineSpy.count())
	}
	if uiSpy.names[0] != IdeasEventChanged {
		t.Fatalf("event name = %q, want %q", uiSpy.names[0], IdeasEventChanged)
	}
	if payload, ok := uiSpy.values[0].(map[string]any); !ok || len(payload) != 0 {
		t.Fatalf("payload = %#v, want an empty map with no idea text", uiSpy.values[0])
	}
}

func TestIdeasServiceFacadeRoundTrip(t *testing.T) {
	setupIdeasGuiTest(t)
	svc := &IdeasService{}

	sheet, err := svc.SaveSheet(canvasapi.SaveIdeaSheetData{Paragraphs: []canvasapi.IdeaParagraph{
		{Body: "Beim Joggen kommen mir die besten Ideen"},
	}})
	if err != nil {
		t.Fatalf("SaveSheet: %v", err)
	}
	if len(sheet.Ideas) != 1 {
		t.Fatalf("saved ideas = %d, want 1", len(sheet.Ideas))
	}
	got, err := svc.GetSheet(sheet.ID)
	if err != nil || got.ID != sheet.ID {
		t.Fatalf("GetSheet = %+v, %v", got, err)
	}
	snap, err := svc.List()
	if err != nil || len(snap.Ideas) != 1 {
		t.Fatalf("List = %+v, %v", snap, err)
	}

	_, err = svc.SaveSheet(canvasapi.SaveIdeaSheetData{
		SheetID: sheet.ID, BaseRevision: 0,
		Paragraphs: []canvasapi.IdeaParagraph{{Body: "veraltet"}},
	})
	if err == nil || !strings.HasPrefix(err.Error(), "fabrik: idea sheet conflict") {
		t.Fatalf("stale save err = %v, want conflict prefix", err)
	}

	saved, err := svc.SaveSettings(canvasapi.IdeaSettings{
		AIEnabled: true, NoticeSeen: true, DailyLimit: 10,
	})
	if err != nil || saved.DailyLimit != 10 {
		t.Fatalf("SaveSettings = %+v, %v", saved, err)
	}
	status, err := svc.AIStatus()
	if err != nil {
		t.Fatalf("AIStatus: %v", err)
	}
	if status.ResolvedProvider == "" || status.ResolvedModel == "" {
		t.Fatalf("AIStatus resolution = %+v", status)
	}

	if count, err := svc.ExportMarkdown(); err != nil || count != 0 {
		t.Fatalf("ExportMarkdown without picker = %d, %v", count, err)
	}
	dir := t.TempDir()
	svc.pickDir = func() (string, error) { return dir, nil }
	count, err := svc.ExportMarkdown()
	if err != nil || count != 1 {
		t.Fatalf("ExportMarkdown = %d, %v, want 1 file", count, err)
	}
}
