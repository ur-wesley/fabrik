# Spec: Add Dart (Flutter) and All Tree-Sitter Languages Across Fabrik

Status: APPROVED

## Goal

Unify language recognition across the entire Fabrik application (`cli/internal/graph`, `cli/internal/wiki`, `gui/internal/workspace`, and `gui/frontend`) on `github.com/odvcencio/gotreesitter@v0.58.0/grammars` (which bundles 206 tree-sitter grammars), fixing the missing recognition of **Dart (Flutter)** and all other missing tree-sitter languages.

## Root Cause Summary

- `gui/internal/workspace/linguist.go` hardcodes 30 languages; `.dart` and most tree-sitter languages are absent, causing `EligibleForCode` to stay `false` and falling back to uppercased extensions (`"DART"`) under **All** (`AllLanguages`) instead of **Code** (`Languages`).
- `gui/internal/workspace/tokei.go` hardcodes comment/string syntax for those 30 languages only.
- `gui/internal/workspace/overview.go` lacks `.dart_tool`/`.fvm`/`_build`/`.zig-cache`/`zig-out` in `overviewIgnoredDirs`, lacks `pubspec.yaml` and ecosystem manifests in `overviewKeyFileSet`, and duplicates `extToLanguage` in `languageForFile`.
- `cli/internal/graph/scan.go` (`extLang`) only scans 10 languages and `extract.go` (`walkExtract`) drops any language without a specialized AST walker (`default: return` produces 0 symbols even though `parseFileBounded` already uses `grammars.DetectLanguage`).
- `cli/internal/wiki/validate.go` (`sourceExts`), `render_pages.go` (`toolchainFiles`), and `facts.go` (`discoverKeyFiles`) miss `.dart`, `pubspec.yaml`, and other tree-sitter extensions/manifests.
- `gui/frontend/src/lib/file-icons.ts` and `markdown-shiki.ts` miss Catppuccin icon entries (`dart`, `dart-generated`, `flutter`, `fvm`, `elixir`, `zig`, etc.) and Shiki aliases for tree-sitter display names.

## Proposed Changes

### 1. Shared Package `cli/langcatalog` (new public package in `cli`)
Create `cli/langcatalog/` (`catalog.go`, `colors.go`, `syntax.go`, `catalog_test.go`) backed by `github.com/odvcencio/gotreesitter/grammars`:
- Enumerate `grammars.AllLanguages()`, `grammars.DetectLanguage(filename)`, `grammars.DetectLanguageByShebang(firstLine)`, `grammars.DetectLanguageByName(name)`, and `grammars.DisplayName(entry)`.
- Classify every tree-sitter grammar into `Category`:
  - `CategoryProgramming` (coding languages: Dart, Elixir, Erlang, Scala, Clojure, Haskell, OCaml, F#, Lua, Luau, Perl, R, Julia, Zig, Nim, Crystal, D, Objective-C, MATLAB, Groovy, Solidity, Gleam, Elm, ReScript, Nix, HCL, Bicep, CUE, Odin, Fortran, COBOL, CUDA, GLSL, HLSL, WGSL, Verilog, VHDL, Racket, Scheme, Common Lisp, CMake, Meson, Starlark, Ada, Agda, Apex, Arduino, Assembly, Awk, Cairo, Cap'n Proto, Circom, Cooklang, Earthly, Emacs Lisp, Faust, Fennel, FIRRTL, Fish, Forth, GDScript, GN, Hack, Hare, Haxe, Janet, Just, Linker Script, LLVM, Mojo, Move, Ninja, Nu, Pascal, Pkl, Prolog, PureScript, CodeQL, RobotFramework, Smithy, Squirrel, TableGen, Tcl, Teal, TLA, Thrift, Uxntal, V, WebAssembly, Wolfram Language, Yuck, etc.)
  - `CategoryMarkup` (HTML, CSS, SCSS, Less, Astro, Svelte, Vue, Angular, Templ, QML, Pug, Jinja, Liquid, Twig, Blade, HTML+EEX, HTML+ERB, plus non-treesitter Sass, Handlebars, EJS)
  - `CategoryData` (JSON, JSON5, YAML, TOML, XML, SQL, GraphQL, Protocol Buffer, Protocol Buffer Text Format, Prisma, CSV, INI, Java Properties, KDL, Dhall, EditorConfig, Git Config, Gitattributes, Gitignore, Git Commit, Git Rebase, SSH Config, Pip Requirements, Go Module, RON, CPON, EBNF, Ledger, Beancount, SPARQL, Turtle, PEM, desktop, HTTP, Hurl, jq, PromQL, Diff, Nginx, Caddyfile, Godot Resource, Hyprlang, Jsonnet, Nickel, Tmux, etc.)
  - `CategoryProse` (Markdown, reStructuredText, Org, Djot, Norg, BibTeX, Vim Help File, todotxt, plus non-treesitter TeX, AsciiDoc, Text)
  - `CategoryHelper` (internal/embedded sub-grammars excluded from standalone file detection: `comment`, `doxygen`, `jsdoc`, `regex`, `markdown_inline`, `disassembly`)
- Apply explicit override rules before/around `grammars.DetectLanguage`:
  - `.txt` -> `"Text"` (`CategoryProse`), NOT `vimdoc`
  - `.conf` -> `"INI"` (`CategoryData`), NOT `hyprlang`
  - `.fs` -> `"F#"` (`CategoryProgramming`), NOT `forth`
  - `.tsx` -> `"TypeScript"` in Linguist (`CategoryProgramming`) / `"tsx"` in Graph
  - `.jsx` -> `"JavaScript"` in Linguist (`CategoryProgramming`) / `"jsx"` in Graph
  - `.h` -> C++ vs C header heuristic (`namespace `, `template<`, `class `, `std::`)
  - `.m` -> Objective-C vs MATLAB header heuristic (`#import`, `@interface`, `@implementation`, `@protocol`)
  - Non-treesitter essentials: `.bat`/`.cmd` -> `Batchfile`, `.mdx` -> `Markdown`, `.svg` -> `XML`, `.jsonc` -> `JSON`, `.sass` -> `Sass`, `.hbs`/`.handlebars` -> `Handlebars`, `.tex`/`.sty` -> `TeX`, `.adoc`/`.asciidoc` -> `AsciiDoc`, `.zon` -> `Zig`, `.bicepparam` -> `Bicep`, `.psm1` -> `PowerShell`, `containerfile` -> `Dockerfile`.
- Provide Linguist `#RRGGBB` hex colors for all languages (official Linguist colors + deterministic non-grey palette for rare grammars) and `TokeiSyntax` definitions for every language (e.g., Dart: `//`, nested `/* */`, `"""`, `'''`, `"`, `'`).

### 2. CLI Code Graph (`cli/internal/graph/`)
- `scan.go`: Replace hardcoded `extLang` with `langcatalog.DetectGraphLanguage(rel)` so all `CategoryProgramming` + component markup (`astro`, `svelte`, `vue`, `templ`, `angular`, `qml`, `heex`, `eex`, `blade`, `embedded_template`) tree-sitter languages are indexed. Preserve exact existing `lang` IDs for the 10 core languages (`go`, `rust`, `typescript`, `tsx`, `javascript`, `jsx`, `python`, `java`, `kotlin`, `c_sharp`). Expand `skipDirs` with `.dart_tool`, `.fvm`, `.zig-cache`, `zig-out`, `zig-cache`, `_build`, `.idea`, `Pods`, `DerivedData`.
- `extract.go` + `parse_outliner.go`: Keep existing specialized extractors for the 10 core languages untouched. For all other tree-sitter languages (`default:` in `walkExtract`), use cached `gotreesitter.NewOutliner` + `grammars.ResolveTagsQuery(*entry)` + `grammars.OutlineOwnerRules(*entry)` to extract symbols (`OutlineSymbol` tree -> `extractedSymbol` with `Parent`, `Kind`, `Line`, `EndLine`, `Signature`, `Doc`), plus call/import extraction and `fallbackExtract` safety net when tags queries are empty or return 0 declarations.

### 3. CLI Wiki (`cli/internal/wiki/`)
- `validate.go`: Expand `sourceExts` / `isPathLike` using `langcatalog.IsKnownExtension` so all tree-sitter language extensions validate.
- `render_pages.go` & `facts.go`: Add `pubspec.yaml` (`"Dart / Flutter"`), `Package.swift`, `mix.exs`, `build.zig`, `composer.json`, `Gemfile`, `pom.xml`, `build.gradle.kts`, `build.gradle`, `CMakeLists.txt`, `deno.json` to `toolchainFiles` and `discoverKeyFiles`.

### 4. GUI Workspace (`gui/internal/workspace/`)
- `linguist.go`: Delegate language, extension, filename, shebang, name-alias, and color lookup to `cli/langcatalog`. Keep `.gitattributes` overrides. Add lockfiles (`pubspec.lock`, `uv.lock`, `pdm.lock`, `pipfile.lock`, `mix.lock`, `podfile.lock`, `package.resolved`, `flake.lock`, `deno.lock`, `gradle.lockfile`, `packages.lock.json`) to `linguistGeneratedExact`, add `.g.dart`/`.freezed.dart`/`.gr.dart`/`.mocks.dart` to `isDefaultGeneratedPath`, match `"generated code"` + `"do not modify"` in `isGeneratedContentHeader`, and include `.dart` and `.m` in `needHeader`.
- `tokei.go`: Delegate `tokeiSyntaxByLang` fallback/lookup to `langcatalog.SyntaxForLanguage`.
- `overview.go`: Expand `overviewIgnoredDirs` (`.dart_tool`, `.fvm`, `.gradle`, `.zig-cache`, `zig-out`, `zig-cache`, `_build`, `.idea`), expand `overviewKeyFileSet` (`pubspec.yaml`, `mix.exs`, `build.zig`, `build.zig.zon`, `composer.json`, `gemfile`, `package.swift`, `cmakelists.txt`, `meson.build`, `build.sbt`, `project.clj`, `deps.edn`, `flake.nix`, `deno.json`, `deno.jsonc`, `gleam.toml`, `elm.json`), and simplify `languageForFile` via `langcatalog`.
- `tasks_langs.go` + `tasks.go`: Add `parseDartTasks` for `pubspec.yaml` (`flutter` / `dart` test, analyze, pub get, run, build) and rank `flutter` / `dart` in `runnerPriority`.

### 5. Frontend (`gui/frontend/src/`)
- `lib/file-icons.ts`: Add `pubspec.yaml`, `pubspec.lock`, `.fvmrc`, `.g.dart`/`.freezed.dart`/`.gr.dart`/`.mocks.dart`, `.dart`, and all verified Catppuccin icons matching tree-sitter languages (`@iconify-json/catppuccin`).
- `components/markdown/markdown-shiki.ts`: Add `LANG_ALIASES` for tree-sitter display names (`objective-c++` -> `cpp`, `protocol buffer` -> `proto`, `batchfile` -> `bat`, `visual basic .net` -> `vb`, `common lisp` -> `lisp`, `emacs lisp` -> `emacs-lisp`, `java properties` -> `properties`, `restructuredtext` -> `rst`, `git commit` -> `git-commit`, `git rebase` -> `git-rebase`, `webassembly` -> `wasm`, `wolfram language` -> `wolfram`, `cuda` -> `cpp`).
- `types/workspace.ts` & `features/overview/overview-model.ts`: Add `'flutter'` and `'dart'` runner metadata.

## Verification Gates

- `cd cli && go test ./... && go vet ./... && go build ./cmd/fabrik`
- `cd gui && go test ./... && go vet ./...`
- `cd gui/frontend && bun run guard && bun run check && bun test`
