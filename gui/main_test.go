//go:build !headless

package main

import "testing"

func TestMainWindowOptions(t *testing.T) {
	opts := mainWindowOptions()

	if !opts.Frameless {
		t.Fatal("expected Frameless to be true")
	}
	if !opts.EnableFileDrop {
		t.Fatal("expected EnableFileDrop to be true")
	}
	if !opts.Windows.WebView2CompositionHosting {
		t.Fatal("expected Windows.WebView2CompositionHosting for native resize and hit-testing")
	}
	if opts.DisableResize {
		t.Fatal("expected DisableResize to be false")
	}
	if opts.MinWidth <= 0 || opts.MinHeight <= 0 {
		t.Fatalf("expected positive min size, got %dx%d", opts.MinWidth, opts.MinHeight)
	}
}
