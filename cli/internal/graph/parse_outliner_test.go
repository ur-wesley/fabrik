package graph

import "testing"

func TestParseFileDartOutlinerSymbols(t *testing.T) {
	src := []byte(`import 'dart:async';

/// A widget.
class MyWidget extends StatelessWidget {
  final String title;
  MyWidget(this.title);

  @override
  Widget build(BuildContext context) {
    return Text(title);
  }
}

int add(int a, int b) => a + b;
`)
	fe := parseFile("lib/main.dart", "dart", src)
	if !fe.OK {
		t.Fatalf("dart parse failed: %+v", fe.Warn)
	}
	got := map[string]extractedSymbol{}
	for _, s := range fe.Symbols {
		got[s.Short] = s
	}
	for _, want := range []string{"MyWidget", "build", "add"} {
		if _, ok := got[want]; !ok {
			t.Fatalf("missing Dart symbol %q in %+v", want, fe.Symbols)
		}
	}
	if got["build"].Kind != "method" || got["build"].Parent != "MyWidget" {
		t.Fatalf("expected build as MyWidget.method, got %+v", got["build"])
	}
	if got["add"].Kind != "func" {
		t.Fatalf("expected add to be a func, got %+v", got["add"])
	}
}

func TestParseFileZigOutlinerSymbols(t *testing.T) {
	src := []byte(`const std = @import("std");

pub fn add(a: i32, b: i32) i32 {
    return a + b;
}

pub const Point = struct {
    x: i32,
    y: i32,
};
`)
	fe := parseFile("src/main.zig", "zig", src)
	if !fe.OK {
		t.Fatalf("zig parse failed: %+v", fe.Warn)
	}
	found := false
	for _, s := range fe.Symbols {
		if s.Short == "add" {
			found = true
		}
	}
	if !found {
		t.Fatalf("missing Zig function add in %+v", fe.Symbols)
	}
}
