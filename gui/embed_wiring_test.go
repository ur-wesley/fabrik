//go:build !headless

package main

import "testing"

func TestUIEventSinkUsesGateSinkWhenSet(t *testing.T) {
	rec := &recordEmitter{}
	a := &App{eventSink: rec}
	sink := a.uiEventSink(nil)
	if sink == nil {
		t.Fatal("uiEventSink returned nil")
	}
	sink.Emit("gate:only", map[string]any{"v": 1})
	names := rec.names()
	if len(names) != 1 || names[0] != "gate:only" {
		t.Fatalf("event sink got %v, want [gate:only]", names)
	}

	// Without a gate sink and without a Wails app the sink is a safe no-op.
	noop := (&App{}).uiEventSink(nil)
	noop.Emit("ignored", nil)
}
