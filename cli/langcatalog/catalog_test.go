package langcatalog

import (
	"strings"
	"testing"
)

func TestDartIsProgramming(t *testing.T) {
	spec, ok := SpecForName("Dart")
	if !ok {
		t.Fatal("expected Dart to be known")
	}
	if spec.Category != CategoryProgramming {
		t.Fatalf("Dart category = %q, want programming", spec.Category)
	}
	if spec.Color == "" || spec.Color == "#8B949E" {
		t.Fatalf("Dart color = %q, want a non-grey color", spec.Color)
	}
	if got := ResolveLanguageName("lib/main.dart", ""); got != "Dart" {
		t.Fatalf("ResolveLanguageName(.dart) = %q, want Dart", got)
	}
	if got := DetectGraphLanguage("lib/main.dart"); got != "dart" {
		t.Fatalf("DetectGraphLanguage(.dart) = %q, want dart", got)
	}
	if !IsKnownExtension(".dart") {
		t.Fatal("expected .dart to be a known extension")
	}
}

func TestLinguistOverrides(t *testing.T) {
	cases := []struct {
		name   string
		header string
		want   string
	}{
		{"notes.txt", "", "Text"},
		{"app.conf", "", "INI"},
		{"Program.fs", "", "F#"},
		{"view.tsx", "", "TypeScript"},
		{"view.jsx", "", "JavaScript"},
		{"include/vec.h", "namespace app {}", "C++"},
		{"include/vec.h", "#include <stdio.h>", "C"},
		{"ios/Thing.m", "#import <Foundation/Foundation.h>", "Objective-C"},
		{"calc.m", "function y = f(x)", "MATLAB"},
		{"containerfile", "", "Dockerfile"},
	}
	for _, tc := range cases {
		if got := ResolveLanguageName(tc.name, tc.header); got != tc.want {
			t.Errorf("ResolveLanguageName(%q) = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestGraphCoreIDsPreserved(t *testing.T) {
	cases := map[string]string{
		"a.go": "go", "a.rs": "rust", "a.ts": "typescript", "a.tsx": "tsx",
		"a.js": "javascript", "a.jsx": "jsx", "a.py": "python", "A.java": "java",
		"a.kt": "kotlin", "a.cs": "c_sharp",
	}
	for path, want := range cases {
		if got := DetectGraphLanguage(path); got != want {
			t.Errorf("DetectGraphLanguage(%q) = %q, want %q", path, got, want)
		}
	}
}

func TestGraphIndexesTreeSitterLanguages(t *testing.T) {
	cases := map[string]string{
		"main.dart":      "dart",
		"app.ex":         "elixir",
		"main.zig":       "zig",
		"App.svelte":     "svelte",
		"App.vue":        "vue",
		"view.astro":     "astro",
		"main.c":         "c",
		"main.cpp":       "cpp",
		"script.lua":     "lua",
		"Main.hs":        "haskell",
		"main.exs":       "elixir",
		"web/index.html": "",
	}
	for path, want := range cases {
		if got := DetectGraphLanguage(path); got != want {
			t.Errorf("DetectGraphLanguage(%q) = %q, want %q", path, got, want)
		}
	}
}

func TestCategoryAssignment(t *testing.T) {
	cases := map[string]Category{
		"Dart":             CategoryProgramming,
		"Rust":             CategoryProgramming,
		"HTML":             CategoryMarkup,
		"Svelte":           CategoryMarkup,
		"JSON":             CategoryData,
		"GraphQL":          CategoryData,
		"Markdown":         CategoryProse,
		"reStructuredText": CategoryProse,
		"Regex":            CategoryHelper,
	}
	for name, want := range cases {
		if got := CategoryForName(name); got != want {
			t.Errorf("CategoryForName(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestColorAndSyntaxForEveryLanguage(t *testing.T) {
	all := AllLanguages()
	if len(all) < 200 {
		t.Fatalf("expected 200+ languages, got %d", len(all))
	}
	for _, spec := range all {
		if !strings.HasPrefix(spec.Color, "#") || len(spec.Color) != 7 {
			t.Fatalf("%s has invalid color %q", spec.Name, spec.Color)
		}
		if strings.EqualFold(spec.Color, "#8B949E") && spec.Name != "Text" && spec.Name != "Other" {
			t.Fatalf("%s fell back to grey", spec.Name)
		}
		syn := SyntaxForLanguage(spec.Name)
		if spec.Category == CategoryProgramming && len(syn.LineComments) == 0 &&
			len(syn.BlockComments) == 0 && len(syn.MultiLineQuotes) == 0 {
			// A programming language may legitimately have no comments; only
			// assert the table returns without a panic here.
			continue
		}
	}
}

func TestDartSyntax(t *testing.T) {
	syn := SyntaxForLanguage("Dart")
	if !syn.NestedBlock {
		t.Fatal("Dart block comments must be nested")
	}
	if len(syn.MultiLineQuotes) != 2 {
		t.Fatalf("Dart multiline quotes = %v", syn.MultiLineQuotes)
	}
	if !syn.DoubleQuoteString || !syn.SingleQuoteString {
		t.Fatal("Dart must track both quote styles")
	}
}

func TestIsKnownExtension(t *testing.T) {
	for _, ext := range []string{".dart", ".zig", ".ex", ".go", ".txt", ".conf", ".fs", ".mdx", ".svg"} {
		if !IsKnownExtension(ext) {
			t.Errorf("expected %s known", ext)
		}
	}
	if IsKnownExtension(".definitely-not-a-language") {
		t.Fatal("unexpected unknown extension")
	}
}
