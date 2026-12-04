// Package langcatalog is the single source of truth for language recognition
// across Fabrik. It wraps github.com/odvcencio/gotreesitter/grammars, which
// bundles 206 tree-sitter grammars, and adds the small set of languages Fabrik
// tracks without a tree-sitter grammar (Text, Sass, TeX, ...).
//
// The catalog backs CLI code-graph scanning, CLI wiki path validation, GUI
// Linguist/Tokei telemetry, and frontend language labels, so all components
// agree on names, extensions, categories, and colors.
package langcatalog

import (
	"path"
	"path/filepath"
	"strings"
	"sync"

	"github.com/odvcencio/gotreesitter/grammars"
)

// Category classifies a language the way Linguist does for eligibility.
type Category string

const (
	CategoryProgramming Category = "programming"
	CategoryMarkup      Category = "markup"
	CategoryData        Category = "data"
	CategoryProse       Category = "prose"
	CategoryHelper      Category = "helper"
)

// LanguageSpec is the catalog's public view of one language.
type LanguageSpec struct {
	Name     string
	Category Category
	Color    string
}

// extraLanguage describes a language Fabrik recognizes without a bundled
// tree-sitter grammar.
type extraLanguage struct {
	Name     string
	Category Category
	Color    string
}

//nolint:gochecknoglobals // immutable catalog tables, safe for concurrent reads.
var extraLanguages = []extraLanguage{
	{Name: "Text", Category: CategoryProse, Color: "#8B949E"},
	{Name: "Sass", Category: CategoryMarkup, Color: "#A53B70"},
	{Name: "Handlebars", Category: CategoryMarkup, Color: "#F7931E"},
	{Name: "EJS", Category: CategoryMarkup, Color: "#A91E50"},
	{Name: "TeX", Category: CategoryProse, Color: "#3D6117"},
	{Name: "AsciiDoc", Category: CategoryProse, Color: "#73A0C5"},
	{Name: "QML", Category: CategoryMarkup, Color: "#44A51C"},
}

// extraExt maps extensions that must override grammars.DetectLanguage (either
// because no grammar covers them or because the bundled match is wrong for
// Fabrik's Linguist model). Values are canonical display names.
//
//nolint:gochecknoglobals // immutable catalog table, safe for concurrent reads.
var extraExt = map[string]string{
	".txt":        "Text",
	".mdx":        "Markdown",
	".svg":        "XML",
	".jsonc":      "JSON",
	".sass":       "Sass",
	".hbs":        "Handlebars",
	".handlebars": "Handlebars",
	".ejs":        "EJS",
	".tex":        "TeX",
	".sty":        "TeX",
	".adoc":       "AsciiDoc",
	".asciidoc":   "AsciiDoc",
	".zon":        "Zig",
	".bicepparam": "Bicep",
	".qml":        "QML",
	".bat":        "Batchfile",
	".cmd":        "Batchfile",
	".psm1":       "PowerShell",
	".conf":       "INI",
	".fs":         "F#",
	".tsx":        "TypeScript",
	".jsx":        "JavaScript",
}

// exactFilename overrides. Keys are lower-case basenames.
//
//nolint:gochecknoglobals // immutable catalog table, safe for concurrent reads.
var exactFilename = map[string]string{
	"dockerfile":    "Dockerfile",
	"containerfile": "Dockerfile",
	"makefile":      "Makefile",
	"gnumakefile":   "Makefile",
	"rakefile":      "Ruby",
	"gemfile":       "Ruby",
	"justfile":      "Just",
	".bashrc":       "Shell",
	".zshrc":        "Shell",
}

// graphCoreLanguages keeps the exact language IDs the code graph has always
// emitted for its specialized extractors.
//
//nolint:gochecknoglobals // immutable catalog table, safe for concurrent reads.
var graphCoreLanguages = map[string]string{
	".go":   "go",
	".rs":   "rust",
	".ts":   "typescript",
	".tsx":  "tsx",
	".js":   "javascript",
	".jsx":  "jsx",
	".mts":  "typescript",
	".cts":  "typescript",
	".mjs":  "javascript",
	".cjs":  "javascript",
	".py":   "python",
	".java": "java",
	".kt":   "kotlin",
	".kts":  "kotlin",
	".cs":   "c_sharp",
}

// graphComponentMarkup are markup grammars whose embedded code is worth
// indexing alongside programming languages.
//
//nolint:gochecknoglobals // immutable catalog table, safe for concurrent reads.
var graphComponentMarkup = map[string]bool{
	"angular":           true,
	"astro":             true,
	"blade":             true,
	"embedded_template": true,
	"eex":               true,
	"heex":              true,
	"qml":               true,
	"svelte":            true,
	"templ":             true,
	"vue":               true,
}

//nolint:gochecknoglobals // immutable catalog tables populated once by initCatalog.
var (
	initOnce   sync.Once
	allEntries []grammars.LangEntry
	extToEntry map[string]*grammars.LangEntry
	nameToSpec map[string]LanguageSpec
	knownExts  map[string]bool
)

//nolint:gochecknoglobals // immutable category table, safe for concurrent reads.
var categoryByName = map[string]Category{
	// Programming.
	"ada": CategoryProgramming, "agda": CategoryProgramming, "apex": CategoryProgramming,
	"arduino": CategoryProgramming, "asm": CategoryProgramming, "authzed": CategoryProgramming,
	"awk": CategoryProgramming, "bash": CategoryProgramming, "bass": CategoryProgramming,
	"bicep": CategoryProgramming, "bitbake": CategoryProgramming, "brightscript": CategoryProgramming,
	"c": CategoryProgramming, "c_sharp": CategoryProgramming, "cairo": CategoryProgramming,
	"capnp": CategoryProgramming, "circom": CategoryProgramming, "clojure": CategoryProgramming,
	"cmake": CategoryProgramming, "cobol": CategoryProgramming, "commonlisp": CategoryProgramming,
	"cooklang": CategoryProgramming, "corn": CategoryProgramming, "cpp": CategoryProgramming,
	"crystal": CategoryProgramming, "cuda": CategoryProgramming, "cue": CategoryProgramming,
	"d": CategoryProgramming, "dart": CategoryProgramming, "dockerfile": CategoryProgramming,
	"earthfile": CategoryProgramming, "elisp": CategoryProgramming, "elixir": CategoryProgramming,
	"elm": CategoryProgramming, "elsa": CategoryProgramming, "enforce": CategoryProgramming,
	"erlang": CategoryProgramming, "faust": CategoryProgramming, "fennel": CategoryProgramming,
	"firrtl": CategoryProgramming, "fish": CategoryProgramming, "forth": CategoryProgramming,
	"fortran": CategoryProgramming, "fsharp": CategoryProgramming, "gdscript": CategoryProgramming,
	"gleam": CategoryProgramming, "glsl": CategoryProgramming, "gn": CategoryProgramming,
	"go": CategoryProgramming, "groovy": CategoryProgramming, "hack": CategoryProgramming,
	"hare": CategoryProgramming, "haskell": CategoryProgramming, "haxe": CategoryProgramming,
	"hcl": CategoryProgramming, "hlsl": CategoryProgramming, "janet": CategoryProgramming,
	"java": CategoryProgramming, "javascript": CategoryProgramming, "just": CategoryProgramming,
	"kotlin": CategoryProgramming, "linkerscript": CategoryProgramming, "llvm": CategoryProgramming,
	"lua": CategoryProgramming, "luau": CategoryProgramming, "make": CategoryProgramming,
	"matlab": CategoryProgramming, "meson": CategoryProgramming, "mojo": CategoryProgramming,
	"move": CategoryProgramming, "nim": CategoryProgramming, "ninja": CategoryProgramming,
	"nix": CategoryProgramming, "nushell": CategoryProgramming, "objc": CategoryProgramming,
	"ocaml": CategoryProgramming, "odin": CategoryProgramming, "pascal": CategoryProgramming,
	"perl": CategoryProgramming, "php": CategoryProgramming, "pkl": CategoryProgramming,
	"powershell": CategoryProgramming, "prolog": CategoryProgramming, "puppet": CategoryProgramming,
	"purescript": CategoryProgramming, "python": CategoryProgramming, "ql": CategoryProgramming,
	"r": CategoryProgramming, "racket": CategoryProgramming, "rego": CategoryProgramming,
	"rescript": CategoryProgramming, "robot": CategoryProgramming, "ruby": CategoryProgramming,
	"rust": CategoryProgramming, "scala": CategoryProgramming, "scheme": CategoryProgramming,
	"smithy": CategoryProgramming, "solidity": CategoryProgramming, "squirrel": CategoryProgramming,
	"starlark": CategoryProgramming, "swift": CategoryProgramming, "tablegen": CategoryProgramming,
	"tcl": CategoryProgramming, "teal": CategoryProgramming, "thrift": CategoryProgramming,
	"tlaplus": CategoryProgramming, "tsx": CategoryProgramming, "typescript": CategoryProgramming,
	"uxntal": CategoryProgramming, "v": CategoryProgramming, "verilog": CategoryProgramming,
	"vhdl": CategoryProgramming, "wat": CategoryProgramming, "wgsl": CategoryProgramming,
	"wolfram": CategoryProgramming, "yuck": CategoryProgramming, "zig": CategoryProgramming,

	// Markup.
	"angular": CategoryMarkup, "astro": CategoryMarkup, "blade": CategoryMarkup,
	"css": CategoryMarkup, "eex": CategoryMarkup, "embedded_template": CategoryMarkup,
	"heex": CategoryMarkup, "html": CategoryMarkup, "jinja2": CategoryMarkup,
	"less": CategoryMarkup, "liquid": CategoryMarkup, "mermaid": CategoryMarkup,
	"pug": CategoryMarkup, "scss": CategoryMarkup, "svelte": CategoryMarkup,
	"templ": CategoryMarkup, "twig": CategoryMarkup, "typst": CategoryMarkup,
	"vue": CategoryMarkup,

	// Prose.
	"bibtex": CategoryProse, "djot": CategoryProse, "foam": CategoryProse,
	"markdown": CategoryProse, "norg": CategoryProse, "org": CategoryProse,
	"rst": CategoryProse, "todotxt": CategoryProse, "vimdoc": CategoryProse,

	// Helpers (embedded sub-grammars, never standalone detections).
	"comment": CategoryHelper, "disassembly": CategoryHelper, "doxygen": CategoryHelper,
	"jsdoc": CategoryHelper, "markdown_inline": CategoryHelper, "regex": CategoryHelper,
}

func initCatalog() {
	initOnce.Do(func() {
		allEntries = grammars.AllLanguages()

		extToEntry = make(map[string]*grammars.LangEntry, len(allEntries)*2)
		nameToSpec = make(map[string]LanguageSpec, len(allEntries)+len(extraLanguages))
		knownExts = make(map[string]bool, len(allEntries)*2)

		for i := range allEntries {
			entry := &allEntries[i]
			for _, ext := range entry.Extensions {
				ext = strings.ToLower(ext)
				if _, exists := extToEntry[ext]; !exists {
					extToEntry[ext] = entry
				}
				knownExts[ext] = true
			}
			if entry.Name == "" {
				continue
			}
			spec := specForEntry(entry)
			nameToSpec[strings.ToLower(spec.Name)] = spec
			nameToSpec[strings.ToLower(entry.Name)] = spec
		}

		for _, extra := range extraLanguages {
			spec := LanguageSpec{Name: extra.Name, Category: extra.Category, Color: extra.Color}
			nameToSpec[strings.ToLower(extra.Name)] = spec
		}

		for ext := range extraExt {
			knownExts[ext] = true
		}
		// Legacy citation extensions without a tree-sitter grammar.
		for _, ext := range []string{
			".mod", ".sum", ".lock", ".mk", ".gradle", ".tf", ".proto", ".ini",
			".yml", ".yaml", ".mdx", ".svg", ".jsonc", ".sass", ".tex", ".adoc",
		} {
			knownExts[ext] = true
		}
	})
}

func specForEntry(entry *grammars.LangEntry) LanguageSpec {
	display := displayName(entry)
	category, ok := categoryByName[entry.Name]
	if !ok {
		category = CategoryData
	}
	return LanguageSpec{
		Name:     display,
		Category: category,
		Color:    colorForName(display, entry.Name),
	}
}

// displayName overrides a few grammar display names for stable acronyms.
func displayName(entry *grammars.LangEntry) string {
	switch entry.Name {
	case "cpon":
		return "CPON"
	case "git_config":
		return "Git Config"
	case "pem":
		return "PEM"
	case "promql":
		return "PromQL"
	case "ssh_config":
		return "SSH Config"
	case "todotxt":
		return "Todotxt"
	case "tmux":
		return "Tmux"
	case "wat":
		return "WebAssembly"
	}
	if name := grammars.DisplayName(entry); name != "" {
		return name
	}
	return entry.Name
}

// AllLanguages returns every catalog language spec, sorted by name.
func AllLanguages() []LanguageSpec {
	initCatalog()
	out := make([]LanguageSpec, 0, len(allEntries)+len(extraLanguages))
	seen := make(map[string]bool, len(allEntries))
	for i := range allEntries {
		spec := specForEntry(&allEntries[i])
		if seen[spec.Name] {
			continue
		}
		seen[spec.Name] = true
		out = append(out, spec)
	}
	for _, extra := range extraLanguages {
		if seen[extra.Name] {
			continue
		}
		out = append(out, LanguageSpec{Name: extra.Name, Category: extra.Category, Color: extra.Color})
	}
	sortSpecs(out)
	return out
}

// SpecForName resolves any canonical name, alias, grammar name, or display
// name to its language spec. Unknown names return false.
func SpecForName(name string) (LanguageSpec, bool) {
	initCatalog()
	key := strings.ToLower(strings.TrimSpace(name))
	if key == "" {
		return LanguageSpec{}, false
	}
	if spec, ok := nameToSpec[key]; ok {
		return spec, true
	}
	if entry := grammars.DetectLanguageByName(name); entry != nil {
		spec := specForEntry(entry)
		nameToSpec[key] = spec
		return spec, true
	}
	return LanguageSpec{}, false
}

// CategoryForName returns the category for a known language, defaulting to
// data for unknown names so callers always get a usable value.
func CategoryForName(name string) Category {
	if spec, ok := SpecForName(name); ok {
		return spec.Category
	}
	return CategoryData
}

// ColorForLanguage returns the Linguist hex color for a language name.
func ColorForLanguage(name string) string {
	if spec, ok := SpecForName(name); ok {
		return spec.Color
	}
	return colorForName(name, name)
}

// IsKnownExtension reports whether ext (with or without a leading dot) belongs
// to any catalog language. It never loads parse tables.
func IsKnownExtension(ext string) bool {
	initCatalog()
	ext = strings.ToLower(strings.TrimSpace(ext))
	if ext == "" {
		return false
	}
	if !strings.HasPrefix(ext, ".") {
		ext = "." + ext
	}
	return knownExts[ext]
}

// DetectLanguage returns the bundled grammar entry for a filename after
// applying Fabrik's overrides. It returns nil for extra languages that have no
// tree-sitter grammar. The result is metadata-only.
func DetectLanguage(filename string) *grammars.LangEntry {
	initCatalog()
	base := strings.ToLower(path.Base(strings.ReplaceAll(filename, "\\", "/")))
	ext := strings.ToLower(path.Ext(base))
	if strings.HasPrefix(base, ".") && strings.Count(base, ".") == 1 {
		ext = ""
	}

	if _, ok := exactFilename[base]; ok {
		return grammars.DetectLanguage(filename)
	}
	if entry := overrideEntry(ext); entry != nil {
		return entry
	}
	if lang, ok := extraExt[ext]; ok && !hasGrammarForName(lang) {
		return nil
	}
	if entry := extToEntry[ext]; entry != nil {
		return entry
	}
	return grammars.DetectLanguage(filename)
}

// overrideEntry resolves extensions whose bundled grammar match is wrong for
// Fabrik's Linguist model.
func overrideEntry(ext string) *grammars.LangEntry {
	switch ext {
	case ".conf":
		return grammars.DetectLanguageByName("INI")
	case ".fs":
		return grammars.DetectLanguageByName("F#")
	case ".zon":
		return grammars.DetectLanguageByName("Zig")
	case ".bicepparam":
		return grammars.DetectLanguageByName("Bicep")
	case ".psm1":
		return grammars.DetectLanguageByName("PowerShell")
	case ".tsx":
		return grammars.DetectLanguageByName("TSX")
	case ".jsx":
		return grammars.DetectLanguageByName("JavaScript")
	}
	return nil
}

func hasGrammarForName(name string) bool {
	initCatalog()
	_, ok := nameToSpec[strings.ToLower(name)]
	if !ok {
		return false
	}
	for i := range allEntries {
		if strings.EqualFold(displayName(&allEntries[i]), name) || strings.EqualFold(allEntries[i].Name, name) {
			return true
		}
	}
	return false
}

// ResolveLanguageName returns the canonical display name for a filename,
// applying Fabrik's overrides and header heuristics. header may be nil when the
// caller has no file content. An empty result means unrecognized.
func ResolveLanguageName(filename, header string) string {
	base := strings.ToLower(path.Base(strings.ReplaceAll(filename, "\\", "/")))
	ext := strings.ToLower(filepath.Ext(base))
	if strings.HasPrefix(base, ".") && strings.Count(base, ".") == 1 {
		ext = ""
	}

	if override, ok := exactFilename[base]; ok {
		return override
	}
	if ext == ".h" {
		return cHeaderLanguage(header)
	}
	if ext == ".m" {
		return objectiveCLanguage(header)
	}
	if override, ok := extraExt[ext]; ok {
		return override
	}
	if ext == "" {
		if strings.HasPrefix(strings.TrimSpace(header), "#!") {
			if entry := grammars.DetectLanguageByShebang(firstLine(header)); entry != nil {
				return displayName(entry)
			}
		}
		return ""
	}
	if entry := grammars.DetectLanguage(filename); entry != nil {
		return displayName(entry)
	}
	return ""
}

func firstLine(header string) string {
	if i := strings.IndexByte(header, '\n'); i >= 0 {
		return header[:i]
	}
	return header
}

func cHeaderLanguage(header string) string {
	if strings.Contains(header, "namespace ") || strings.Contains(header, "template<") ||
		strings.Contains(header, "class ") || strings.Contains(header, "std::") {
		return "C++"
	}
	return "C"
}

func objectiveCLanguage(header string) string {
	if strings.Contains(header, "#import") || strings.Contains(header, "@interface") ||
		strings.Contains(header, "@implementation") || strings.Contains(header, "@protocol") {
		return "Objective-C"
	}
	return "MATLAB"
}

// DetectGraphLanguage returns the code-graph language ID for a path. Only
// programming grammars and component markup are indexed. The ten core language
// IDs are preserved exactly.
func DetectGraphLanguage(rel string) string {
	ext := strings.ToLower(filepath.Ext(strings.ReplaceAll(rel, "\\", "/")))
	if core, ok := graphCoreLanguages[ext]; ok {
		return core
	}
	base := strings.ToLower(path.Base(strings.ReplaceAll(rel, "\\", "/")))
	if _, ok := exactFilename[base]; ok {
		initCatalog()
		if entry := grammars.DetectLanguage(rel); entry != nil &&
			categoryByName[entry.Name] == CategoryProgramming {
			return entry.Name
		}
		return ""
	}
	switch ext {
	case ".zon":
		return "zig"
	case ".bicepparam":
		return "bicep"
	case ".fs":
		return "fsharp"
	case ".psm1":
		return "powershell"
	case ".ejs":
		return "embedded_template"
	}
	if _, ok := extraExt[ext]; ok {
		// Extra languages without a bundled grammar are not graph-indexed.
		return ""
	}
	initCatalog()
	entry := extToEntry[ext]
	if entry == nil {
		entry = grammars.DetectLanguage(rel)
	}
	if entry == nil {
		return ""
	}
	if categoryByName[entry.Name] == CategoryProgramming || graphComponentMarkup[entry.Name] {
		return entry.Name
	}
	return ""
}

// EntryForGraphLanguage returns the bundled grammar entry backing a graph
// language ID, or nil.
func EntryForGraphLanguage(name string) *grammars.LangEntry {
	initCatalog()
	for i := range allEntries {
		if allEntries[i].Name == name {
			return &allEntries[i]
		}
	}
	return nil
}

func sortSpecs(specs []LanguageSpec) {
	for i := 1; i < len(specs); i++ {
		for j := i; j > 0 && specs[j].Name < specs[j-1].Name; j-- {
			specs[j], specs[j-1] = specs[j-1], specs[j]
		}
	}
}
