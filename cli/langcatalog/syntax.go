package langcatalog

import "strings"

// Syntax describes the comment and string delimiters a LOC counter needs to
// classify physical lines. It mirrors Tokei's per-language syntax table.
type Syntax struct {
	LineComments      []string
	BlockComments     [][2]string
	MultiLineQuotes   []string
	NestedBlock       bool
	DoubleQuoteString bool
	SingleQuoteString bool
}

// TokeiSyntax is the historical name for the LOC syntax descriptor.
type TokeiSyntax = Syntax

//nolint:gochecknoglobals // shared immutable syntax values, safe for concurrent reads.
var (
	synCStyle = Syntax{
		LineComments:      []string{"//"},
		BlockComments:     [][2]string{{"/*", "*/"}},
		DoubleQuoteString: true,
	}
	synScriptCStyle = Syntax{
		LineComments:      []string{"//"},
		BlockComments:     [][2]string{{"/*", "*/"}},
		MultiLineQuotes:   []string{"`"},
		DoubleQuoteString: true,
		SingleQuoteString: true,
	}
	synGoStyle = Syntax{
		LineComments:      []string{"//"},
		BlockComments:     [][2]string{{"/*", "*/"}},
		MultiLineQuotes:   []string{"`"},
		DoubleQuoteString: true,
	}
	synNestedCStyle = Syntax{
		LineComments:      []string{"//"},
		BlockComments:     [][2]string{{"/*", "*/"}},
		NestedBlock:       true,
		DoubleQuoteString: true,
	}
	synHashStyle = Syntax{
		LineComments:      []string{"#"},
		DoubleQuoteString: true,
		SingleQuoteString: true,
	}
	synSFCStyle = Syntax{
		LineComments:      []string{"//"},
		BlockComments:     [][2]string{{"<!--", "-->"}, {"/*", "*/"}},
		MultiLineQuotes:   []string{"`"},
		DoubleQuoteString: true,
		SingleQuoteString: true,
	}
	synMarkupStyle = Syntax{
		BlockComments:     [][2]string{{"<!--", "-->"}},
		DoubleQuoteString: true,
		SingleQuoteString: true,
	}
	synProseStyle = Syntax{
		BlockComments: [][2]string{{"<!--", "-->"}},
	}
)

//nolint:gochecknoglobals // immutable syntax table, safe for concurrent reads.
var syntaxByName = map[string]Syntax{
	"Go":         synGoStyle,
	"TypeScript": synScriptCStyle,
	"JavaScript": synScriptCStyle,
	"Rust":       synNestedCStyle,
	"Kotlin":     synNestedCStyle,
	"Swift":      synNestedCStyle,
	"C":          synCStyle,
	"C++":        synCStyle,
	"Java":       synCStyle,
	"C#":         synCStyle,
	"SCSS": {
		LineComments:      []string{"//"},
		BlockComments:     [][2]string{{"/*", "*/"}},
		DoubleQuoteString: true,
		SingleQuoteString: true,
	},
	"CSS": {
		BlockComments:     [][2]string{{"/*", "*/"}},
		DoubleQuoteString: true,
		SingleQuoteString: true,
	},
	"Python": {
		LineComments:      []string{"#"},
		MultiLineQuotes:   []string{`"""`, `'''`},
		DoubleQuoteString: true,
		SingleQuoteString: true,
	},
	"Ruby": {
		LineComments:      []string{"#"},
		BlockComments:     [][2]string{{"=begin", "=end"}},
		DoubleQuoteString: true,
		SingleQuoteString: true,
	},
	"PHP": {
		LineComments:      []string{"//", "#"},
		BlockComments:     [][2]string{{"/*", "*/"}},
		DoubleQuoteString: true,
		SingleQuoteString: true,
	},
	"PowerShell": {
		LineComments:      []string{"#"},
		BlockComments:     [][2]string{{"<#", "#>"}},
		DoubleQuoteString: true,
		SingleQuoteString: true,
	},
	"SQL": {
		LineComments:      []string{"--"},
		BlockComments:     [][2]string{{"/*", "*/"}},
		DoubleQuoteString: true,
		SingleQuoteString: true,
	},
	"Batchfile": {
		LineComments:      []string{"::"},
		DoubleQuoteString: true,
	},
	"Shell":      synHashStyle,
	"Bash":       synHashStyle,
	"YAML":       synHashStyle,
	"TOML":       synHashStyle,
	"Dockerfile": synHashStyle,
	"Makefile":   synHashStyle,
	"Svelte":     synSFCStyle,
	"Vue":        synSFCStyle,
	"HTML":       synMarkupStyle,
	"XML":        synMarkupStyle,
	"JSON":       synCStyle,
	"Markdown":   synProseStyle,
	"Text":       {},

	"Dart": {
		LineComments:      []string{"//"},
		BlockComments:     [][2]string{{"/*", "*/"}},
		MultiLineQuotes:   []string{`"""`, `'''`},
		NestedBlock:       true,
		DoubleQuoteString: true,
		SingleQuoteString: true,
	},
	"Elixir": {
		LineComments:      []string{"#"},
		MultiLineQuotes:   []string{`"""`, `'''`},
		DoubleQuoteString: true,
		SingleQuoteString: true,
	},
	"Erlang": {
		LineComments:      []string{"%"},
		DoubleQuoteString: true,
		SingleQuoteString: true,
	},
	"Scala": {
		LineComments:      []string{"//"},
		BlockComments:     [][2]string{{"/*", "*/"}},
		NestedBlock:       true,
		DoubleQuoteString: true,
		SingleQuoteString: true,
	},
	"Clojure": {
		LineComments:      []string{";"},
		DoubleQuoteString: true,
	},
	"Haskell": {
		LineComments:      []string{"--"},
		BlockComments:     [][2]string{{"{-", "-}"}},
		NestedBlock:       true,
		DoubleQuoteString: true,
		SingleQuoteString: true,
	},
	"OCaml": {
		BlockComments:     [][2]string{{"(*", "*)"}},
		NestedBlock:       true,
		DoubleQuoteString: true,
	},
	"F#": {
		LineComments:      []string{"//"},
		BlockComments:     [][2]string{{"(*", "*)"}},
		NestedBlock:       true,
		DoubleQuoteString: true,
	},
	"Lua": {
		LineComments:      []string{"--"},
		BlockComments:     [][2]string{{"--[[", "]]"}},
		DoubleQuoteString: true,
		SingleQuoteString: true,
	},
	"Luau": {
		LineComments:      []string{"--"},
		BlockComments:     [][2]string{{"--[[", "]]"}},
		DoubleQuoteString: true,
		SingleQuoteString: true,
	},
	"Perl": {
		LineComments:      []string{"#"},
		DoubleQuoteString: true,
		SingleQuoteString: true,
	},
	"R": {
		LineComments:      []string{"#"},
		DoubleQuoteString: true,
		SingleQuoteString: true,
	},
	"Julia": {
		LineComments:      []string{"#"},
		BlockComments:     [][2]string{{"#=", "=#"}},
		MultiLineQuotes:   []string{`"""`},
		NestedBlock:       true,
		DoubleQuoteString: true,
	},
	"Zig": {
		LineComments:      []string{"//"},
		DoubleQuoteString: true,
	},
	"Nim": {
		LineComments:      []string{"#"},
		BlockComments:     [][2]string{{"#[", "]#"}},
		MultiLineQuotes:   []string{`"""`},
		NestedBlock:       true,
		DoubleQuoteString: true,
	},
	"Crystal": {
		LineComments:      []string{"#"},
		DoubleQuoteString: true,
		SingleQuoteString: true,
	},
	"D": {
		LineComments:      []string{"//"},
		BlockComments:     [][2]string{{"/*", "*/"}, {"/+", "+/"}},
		NestedBlock:       true,
		DoubleQuoteString: true,
		SingleQuoteString: true,
	},
	"Objective-C": {
		LineComments:      []string{"//"},
		BlockComments:     [][2]string{{"/*", "*/"}},
		DoubleQuoteString: true,
		SingleQuoteString: true,
	},
	"MATLAB": {
		LineComments:      []string{"%"},
		BlockComments:     [][2]string{{"%{", "%}"}},
		DoubleQuoteString: true,
		SingleQuoteString: true,
	},
	"Groovy": synScriptCStyle,
	"Solidity": {
		LineComments:      []string{"//"},
		BlockComments:     [][2]string{{"/*", "*/"}},
		DoubleQuoteString: true,
		SingleQuoteString: true,
	},
	"Gleam": {
		LineComments:      []string{"//"},
		DoubleQuoteString: true,
	},
	"Elm": {
		LineComments:      []string{"--"},
		BlockComments:     [][2]string{{"{-", "-}"}},
		NestedBlock:       true,
		DoubleQuoteString: true,
	},
	"ReScript": synScriptCStyle,
	"Nix": {
		LineComments:      []string{"#"},
		BlockComments:     [][2]string{{"/*", "*/"}},
		DoubleQuoteString: true,
	},
	"HCL": {
		LineComments:      []string{"#", "//"},
		BlockComments:     [][2]string{{"/*", "*/"}},
		DoubleQuoteString: true,
	},
	"CUE": {
		LineComments:      []string{"//"},
		BlockComments:     [][2]string{{"/*", "*/"}},
		DoubleQuoteString: true,
	},
	"Odin": {
		LineComments:      []string{"//"},
		BlockComments:     [][2]string{{"/*", "*/"}},
		NestedBlock:       true,
		DoubleQuoteString: true,
		SingleQuoteString: true,
	},
	"Fortran": {
		LineComments:      []string{"!"},
		DoubleQuoteString: true,
		SingleQuoteString: true,
	},
	"COBOL": {
		LineComments:      []string{"*"},
		DoubleQuoteString: true,
		SingleQuoteString: true,
	},
	"Assembly": {
		LineComments:      []string{";", "#", "//"},
		DoubleQuoteString: true,
	},
	"Awk": {
		LineComments:      []string{"#"},
		DoubleQuoteString: true,
	},
	"GDScript": {
		LineComments:      []string{"#"},
		MultiLineQuotes:   []string{`"""`, `'''`},
		DoubleQuoteString: true,
		SingleQuoteString: true,
	},
	"Hare": {
		LineComments:      []string{"//"},
		BlockComments:     [][2]string{{"/*", "*/"}},
		DoubleQuoteString: true,
	},
	"Haxe": synScriptCStyle,
	"Janet": {
		LineComments:      []string{"#"},
		DoubleQuoteString: true,
	},
	"Pascal": {
		LineComments:      []string{"//"},
		BlockComments:     [][2]string{{"{", "}"}, {"(*", "*)"}},
		DoubleQuoteString: true,
		SingleQuoteString: true,
	},
	"Prolog": {
		LineComments:      []string{"%"},
		BlockComments:     [][2]string{{"/*", "*/"}},
		DoubleQuoteString: true,
		SingleQuoteString: true,
	},
	"PureScript": {
		LineComments:      []string{"--"},
		BlockComments:     [][2]string{{"{-", "-}"}},
		NestedBlock:       true,
		DoubleQuoteString: true,
	},
	"Tcl": {
		LineComments:      []string{"#"},
		DoubleQuoteString: true,
	},
	"V": {
		LineComments:      []string{"//"},
		BlockComments:     [][2]string{{"/*", "*/"}},
		DoubleQuoteString: true,
		SingleQuoteString: true,
	},
	"WebAssembly": {
		LineComments:  []string{";;"},
		BlockComments: [][2]string{{"(;", ";)"}},
		NestedBlock:   true,
	},
	"Yuck": {
		LineComments:      []string{";"},
		DoubleQuoteString: true,
	},
	"Fish":     synHashStyle,
	"Nu":       synHashStyle,
	"Starlark": synHashStyle,
	"CMake": {
		LineComments:      []string{"#"},
		BlockComments:     [][2]string{{"#[[", "]]"}},
		DoubleQuoteString: true,
	},
	"Meson":         synHashStyle,
	"Just":          synHashStyle,
	"Ninja":         synHashStyle,
	"Linker Script": synCStyle,
	"LLVM": {
		LineComments:      []string{";"},
		DoubleQuoteString: true,
	},
	"TableGen": synCStyle,
	"TLA": {
		LineComments:      []string{"\\*"},
		BlockComments:     [][2]string{{"(*", "*)"}},
		DoubleQuoteString: true,
	},
	"Thrift": synCStyle,
	"Teal":   synCStyle,
	"Uxntal": {
		LineComments: []string{"("},
	},

	// Markup additions.
	"Astro":    synSFCStyle,
	"Angular":  synSFCStyle,
	"Templ":    synSFCStyle,
	"Heex":     synSFCStyle,
	"HTML+EEX": synSFCStyle,
	"HTML+ERB": synSFCStyle,
	"Blade":    synSFCStyle,
	"Pug": {
		LineComments:      []string{"//"},
		DoubleQuoteString: true,
		SingleQuoteString: true,
	},
	"Jinja":   synMarkupStyle,
	"Liquid":  synMarkupStyle,
	"Twig":    synMarkupStyle,
	"Mermaid": synProseStyle,
	"Typst":   synProseStyle,
	"Less":    synScriptCStyle,

	// Data additions.
	"JSON5":                       synScriptCStyle,
	"GraphQL":                     synHashStyle,
	"Protocol Buffer":             synCStyle,
	"Protocol Buffer Text Format": synCStyle,
	"Prisma":                      synScriptCStyle,
	"CSV":                         {},
	"INI": {
		LineComments:      []string{"#", ";"},
		DoubleQuoteString: true,
		SingleQuoteString: true,
	},
	"KDL": {
		LineComments:      []string{"//"},
		BlockComments:     [][2]string{{"/*", "*/"}},
		NestedBlock:       true,
		DoubleQuoteString: true,
	},
	"Dhall": {
		LineComments:      []string{"--"},
		BlockComments:     [][2]string{{"{-", "-}"}},
		NestedBlock:       true,
		DoubleQuoteString: true,
	},
	"Jsonnet": {
		LineComments:      []string{"//", "#"},
		BlockComments:     [][2]string{{"/*", "*/"}},
		DoubleQuoteString: true,
	},
	"Nickel": synHashStyle,
	"EditorConfig": {
		LineComments: []string{"#", ";"},
	},
	"Git Config": {
		LineComments: []string{"#", ";"},
	},
	"Gitattributes": {
		LineComments: []string{"#"},
	},
	"Gitignore": {
		LineComments: []string{"#"},
	},
	"Git Commit": {
		LineComments: []string{"#"},
	},
	"Git Rebase": {
		LineComments: []string{"#"},
	},
	"SSH Config":       synHashStyle,
	"Pip Requirements": synHashStyle,
	"Go Module":        synCStyle,
	"RON":              synCStyle,
	"CPON":             synCStyle,
	"EBNF":             synCStyle,
	"Ledger": {
		LineComments: []string{";"},
	},
	"Beancount": {
		LineComments: []string{";"},
	},
	"SPARQL": synHashStyle,
	"Turtle": synHashStyle,
	"PEM": {
		LineComments: []string{"#"},
	},
	"desktop": {
		LineComments: []string{"#"},
	},
	"HTTP":           synHashStyle,
	"Hurl":           synHashStyle,
	"jq":             synHashStyle,
	"PromQL":         synHashStyle,
	"Diff":           synProseStyle,
	"Nginx":          synHashStyle,
	"Caddyfile":      synHashStyle,
	"Godot Resource": synHashStyle,
	"Hyprlang":       synHashStyle,
	"Tmux":           synHashStyle,
	"SSH":            synHashStyle,

	// Prose additions.
	"reStructuredText": synProseStyle,
	"Org":              synProseStyle,
	"Djot":             synProseStyle,
	"Norg":             synProseStyle,
	"BibTeX": {
		LineComments: []string{"%"},
	},
	"Vim Help File": synProseStyle,
	"Todotxt":       synProseStyle,
	"TeX":           synProseStyle,
	"AsciiDoc":      synProseStyle,
}

// SyntaxForLanguage returns the LOC syntax for any language. Unknown names
// fall back to a category-appropriate style so the counter never panics.
func SyntaxForLanguage(language string) Syntax {
	key := strings.TrimSpace(language)
	if syn, ok := syntaxByName[key]; ok {
		return syn
	}
	for name, syn := range syntaxByName {
		if strings.EqualFold(name, key) {
			return syn
		}
	}
	switch CategoryForName(key) {
	case CategoryProgramming:
		return synScriptCStyle
	case CategoryMarkup:
		return synMarkupStyle
	case CategoryProse:
		return synProseStyle
	case CategoryData, CategoryHelper:
		return synHashStyle
	default:
		return synHashStyle
	}
}

// TokeiSyntaxForLanguage is an alias for SyntaxForLanguage kept for callers
// that use the Tokei vocabulary.
func TokeiSyntaxForLanguage(language string) Syntax {
	return SyntaxForLanguage(language)
}
