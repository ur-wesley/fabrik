//go:build !headless

package main

import "testing"

func TestMainWindowOptions(t *testing.T) {
	opts := mainWindowOptions(false)

	if opts.Hidden {
		t.Fatal("expected Hidden to be false")
	}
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
	if !mainWindowOptions(true).Hidden {
		t.Fatal("expected Hidden to be true in background mode")
	}
}

func TestHasBackgroundFlag(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want bool
	}{
		{name: "none", args: nil, want: false},
		{name: "os flag", args: []string{"-psn_0_12345", "--debug"}, want: false},
		{name: "background", args: []string{"--background"}, want: true},
		{name: "hidden", args: []string{"--hidden"}, want: true},
		{name: "mixed", args: []string{"-psn_0_1", "--background"}, want: true},
		{name: "background true", args: []string{"--background=true"}, want: true},
		{name: "background false", args: []string{"--background=false"}, want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := hasBackgroundFlag(tc.args); got != tc.want {
				t.Fatalf("hasBackgroundFlag(%q) = %v, want %v", tc.args, got, tc.want)
			}
		})
	}
}
