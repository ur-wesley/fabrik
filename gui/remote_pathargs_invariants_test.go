package main

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/ur-wesley/fabrik/gui/internal/remoteserver"
)

// This test re-derives the generated path-argument table from the RPC sources
// and compares it to the committed one. It fails on any method whose path
// parameters are missing or drift in kind (absolute vs relative vs file
// reference). Byte-level staleness of remote_pathargs_gen.go is covered by
// TestRemotePathArgsGeneratedFileIsCurrent, which reruns the generator.

// generatorSourcePath is the single source of truth for the classification
// vocabulary: the test reads it instead of duplicating the name tables.
const generatorSourcePath = "cmd/gen-remote-pathargs/main.go"

// remoteOnlyServices are dispatched by buildRemoteServiceMap outside
// coreServices.remoteServiceMap. The generator still scans them, so a path
// argument there would be classified the same way.
//
//nolint:gochecknoglobals // read-only table, intentionally package-level.
var remoteOnlyServices = []string{"ServerInfoService"}

// errNoLiteral reports a generator table entry the test cannot read.
var errNoLiteral = errors.New("expected a literal")

// generatorTables holds the vocabulary the generator uses.
type generatorTables struct {
	services  map[string]bool
	pathNames map[string]bool
	relative  map[string]bool
	excluded  map[string]bool
	overrides map[string]map[int]remoteserver.PathArg
}

// readGeneratorTables parses the generator and extracts its classification
// tables from the AST, so the test cannot drift from the generator's own list.
func readGeneratorTables(t *testing.T) generatorTables {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, generatorSourcePath, nil, 0)
	if err != nil {
		t.Fatalf("parse %s: %v", generatorSourcePath, err)
	}

	lits := map[string]*ast.CompositeLit{}
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.VAR {
			continue
		}
		for _, spec := range gen.Specs {
			vs, ok := spec.(*ast.ValueSpec)
			if !ok || len(vs.Names) != 1 || len(vs.Values) != 1 {
				continue
			}
			if lit, ok := vs.Values[0].(*ast.CompositeLit); ok {
				lits[vs.Names[0].Name] = lit
			}
		}
	}

	strSet := func(name string) map[string]bool {
		t.Helper()
		lit, ok := lits[name]
		if !ok {
			t.Fatalf("%s: %s is no longer a package-level composite literal", generatorSourcePath, name)
		}
		out := make(map[string]bool, len(lit.Elts))
		for _, elt := range lit.Elts {
			kv, ok := elt.(*ast.KeyValueExpr)
			if !ok {
				t.Fatalf("%s: %s entries must be key: value", generatorSourcePath, name)
			}
			key, keyErr := stringLiteral(kv.Key)
			if keyErr != nil {
				t.Fatalf("%s: %s key: %v", generatorSourcePath, name, keyErr)
			}
			out[key] = true
		}
		return out
	}

	return generatorTables{
		services:  strSet("remoteServices"),
		pathNames: strSet("pathParamNames"),
		relative:  strSet("relativeParamNames"),
		excluded:  strSet("excluded"),
		overrides: readPathOverrides(t, lits["overrides"]),
	}
}

// readPathOverrides reads the generator's path-arg overrides: method key to wire
// index to the kind literal.
func readPathOverrides(t *testing.T, lit *ast.CompositeLit) map[string]map[int]remoteserver.PathArg {
	t.Helper()
	out := map[string]map[int]remoteserver.PathArg{}
	if lit == nil {
		return out
	}
	for _, elt := range lit.Elts {
		kv, ok := elt.(*ast.KeyValueExpr)
		if !ok {
			t.Fatalf("%s: overrides entries must be key: value", generatorSourcePath)
		}
		key, err := stringLiteral(kv.Key)
		if err != nil {
			t.Fatalf("%s: overrides key: %v", generatorSourcePath, err)
		}
		inner, ok := kv.Value.(*ast.CompositeLit)
		if !ok {
			t.Fatalf("%s: overrides[%s] must be a map literal", generatorSourcePath, key)
		}
		byIndex := map[int]remoteserver.PathArg{}
		for _, entry := range inner.Elts {
			ikv, ok := entry.(*ast.KeyValueExpr)
			if !ok {
				t.Fatalf("%s: overrides[%s] entries must be index: kind", generatorSourcePath, key)
			}
			index, intErr := intLiteral(ikv.Key)
			if intErr != nil {
				t.Fatalf("%s: overrides[%s]: %v", generatorSourcePath, key, intErr)
			}
			kindLit, ok := ikv.Value.(*ast.CompositeLit)
			if !ok {
				t.Fatalf("%s: overrides[%s][%d] must be a kind literal", generatorSourcePath, key, index)
			}
			arg := remoteserver.PathArg{Index: index}
			for _, field := range kindLit.Elts {
				fkv, ok := field.(*ast.KeyValueExpr)
				if !ok {
					t.Fatalf("%s: overrides[%s][%d] fields must be keyed", generatorSourcePath, key, index)
				}
				name, nameErr := identName(fkv.Key)
				if nameErr != nil {
					t.Fatalf("%s: overrides[%s][%d]: %v", generatorSourcePath, key, index, nameErr)
				}
				value, boolErr := boolLiteral(fkv.Value)
				if boolErr != nil {
					t.Fatalf("%s: overrides[%s][%d].%s: %v", generatorSourcePath, key, index, name, boolErr)
				}
				switch name {
				case "Relative":
					arg.Relative = value
				case "FileRef":
					arg.FileRef = value
				default:
					t.Fatalf("%s: overrides[%s][%d] has unknown field %s", generatorSourcePath, key, index, name)
				}
			}
			byIndex[index] = arg
		}
		out[key] = byIndex
	}
	return out
}

func stringLiteral(expr ast.Expr) (string, error) {
	lit, ok := expr.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return "", fmt.Errorf("%w: want a string literal", errNoLiteral)
	}
	return strconv.Unquote(lit.Value)
}

func intLiteral(expr ast.Expr) (int, error) {
	lit, ok := expr.(*ast.BasicLit)
	if !ok || lit.Kind != token.INT {
		return 0, fmt.Errorf("%w: want an int literal", errNoLiteral)
	}
	return strconv.Atoi(lit.Value)
}

func boolLiteral(expr ast.Expr) (bool, error) {
	id, ok := expr.(*ast.Ident)
	if !ok || (id.Name != "true" && id.Name != "false") {
		return false, fmt.Errorf("%w: want true or false", errNoLiteral)
	}
	return id.Name == "true", nil
}

func identName(expr ast.Expr) (string, error) {
	id, ok := expr.(*ast.Ident)
	if !ok {
		return "", fmt.Errorf("%w: want an identifier", errNoLiteral)
	}
	return id.Name, nil
}

// scannedArg is one wire argument of an RPC method.
type scannedArg struct {
	Name   string
	Index  int
	String bool
}

// rpcFunc is one method of a remote service found in the RPC sources.
type rpcFunc struct {
	key  string
	name string
	args []scannedArg
}

// scanRPCFiles parses every non-test rpc_*.go file and returns its remote
// service methods, keyed by "Service.Method".
func scanRPCFiles(t *testing.T, services map[string]bool) map[string]rpcFunc {
	t.Helper()
	paths, err := filepath.Glob("rpc_*.go")
	if err != nil {
		t.Fatalf("glob rpc_*.go: %v", err)
	}
	// Keep in step with the generator's extraRPCSourceFiles: the t3 bridge
	// files own the T3 engine management and MCP wiring RPCs on ChatService.
	for _, extra := range []string{"chat_t3_bridge.go", "chat_t3_mcp.go"} {
		if _, statErr := os.Stat(extra); statErr == nil {
			paths = append(paths, extra)
		}
	}
	sort.Strings(paths)

	fset := token.NewFileSet()
	out := map[string]rpcFunc{}
	for _, path := range paths {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		file, parseErr := parser.ParseFile(fset, path, nil, 0)
		if parseErr != nil {
			t.Fatalf("parse %s: %v", path, parseErr)
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv == nil || len(fn.Recv.List) == 0 {
				continue
			}
			service := receiverTypeName(fn.Recv.List[0].Type)
			if !services[service] {
				continue
			}
			key := service + "." + fn.Name.Name
			out[key] = rpcFunc{key: key, name: fn.Name.Name, args: wireArgsOf(fn.Type.Params)}
		}
	}
	return out
}

// scanPathArgs returns the path arguments the generator should emit.
func scanPathArgs(t *testing.T, tables generatorTables, denied map[string]bool) map[string][]remoteserver.PathArg {
	t.Helper()
	out := map[string][]remoteserver.PathArg{}
	for key, fn := range scanRPCFiles(t, tables.services) {
		if tables.excluded[key] || denied[key] || !ast.IsExported(fn.name) {
			continue
		}
		byIndex := map[int]remoteserver.PathArg{}
		for _, arg := range fn.args {
			lower := strings.ToLower(arg.Name)
			if !arg.String || !tables.pathNames[lower] {
				continue
			}
			byIndex[arg.Index] = remoteserver.PathArg{
				Index:    arg.Index,
				Relative: tables.relative[lower],
				FileRef:  lower == "fileref",
			}
		}
		for index, override := range tables.overrides[key] {
			override.Index = index
			byIndex[index] = override
		}
		if len(byIndex) == 0 {
			continue
		}
		indexes := make([]int, 0, len(byIndex))
		for index := range byIndex {
			indexes = append(indexes, index)
		}
		sort.Ints(indexes)
		args := make([]remoteserver.PathArg, 0, len(indexes))
		for _, index := range indexes {
			args = append(args, byIndex[index])
		}
		out[key] = args
	}
	return out
}

// wireArgsOf mirrors the generator: a leading context.Context is not a wire
// argument, and an unnamed parameter takes an index without a name.
func wireArgsOf(params *ast.FieldList) []scannedArg {
	if params == nil {
		return nil
	}
	var out []scannedArg
	index := 0
	for i, field := range params.List {
		if i == 0 && isContextSelector(field.Type) {
			continue
		}
		if len(field.Names) == 0 {
			index++
			continue
		}
		isString := identIs(field.Type, "string")
		for _, name := range field.Names {
			out = append(out, scannedArg{Name: name.Name, Index: index, String: isString})
			index++
		}
	}
	return out
}

func receiverTypeName(expr ast.Expr) string {
	if star, ok := expr.(*ast.StarExpr); ok {
		expr = star.X
	}
	if id, ok := expr.(*ast.Ident); ok {
		return id.Name
	}
	return ""
}

func isContextSelector(expr ast.Expr) bool {
	sel, ok := expr.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	pkg, ok := sel.X.(*ast.Ident)
	return ok && pkg.Name == "context" && sel.Sel.Name == "Context"
}

func identIs(expr ast.Expr, name string) bool {
	id, ok := expr.(*ast.Ident)
	return ok && id.Name == name
}

// TestRemotePathArgsMatchRPCScan is the drift guard: every exported RPC method
// whose parameters are named like a path is registered in the generated table
// with the same index and kind, is covered by an explicit override, or is
// deliberately excluded/denied. Any other difference fails with the exact key.
func TestRemotePathArgsMatchRPCScan(t *testing.T) {
	tables := readGeneratorTables(t)
	denied := remoteDeniedMethods
	if len(denied) == 0 {
		t.Fatal("remoteDeniedMethods is empty; denied methods would count as reachable")
	}
	expected := scanPathArgs(t, tables, denied)

	for key, want := range expected {
		got, ok := remotePathArgs[key]
		if !ok {
			t.Errorf("%s accepts path parameters %v but is missing from remotePathArgs", key, want)
			continue
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s = %v, want %v", key, got, want)
		}
	}
	for key, got := range remotePathArgs {
		if _, ok := expected[key]; ok {
			continue
		}
		t.Errorf("%s is registered with %v but the RPC scan expects no path arguments", key, got)
	}
}

// TestRemotePathArgsAreWellFormed checks each entry against the method's real
// signature: the index must exist, be a string parameter, and be unique and
// sorted. It catches a table entry that points at the wrong argument even when
// the name heuristic still matches.
func TestRemotePathArgsAreWellFormed(t *testing.T) {
	tables := readGeneratorTables(t)
	signatures := scanRPCFiles(t, tables.services)

	for key, args := range remotePathArgs {
		fn, ok := signatures[key]
		if !ok {
			t.Errorf("%s is registered in remotePathArgs but no RPC method declares it", key)
			continue
		}
		previous := -1
		for _, arg := range args {
			if arg.Index <= previous {
				t.Errorf("%s: path args %v are not sorted and unique", key, args)
			}
			previous = arg.Index
			matched := false
			for _, param := range fn.args {
				if param.Index != arg.Index {
					continue
				}
				matched = true
				if !param.String {
					t.Errorf("%s: path arg index %d is parameter %q, which is not a string",
						key, arg.Index, param.Name)
				}
			}
			if !matched {
				t.Errorf("%s: path arg index %d is beyond the %d wire arguments", key, arg.Index, len(fn.args))
			}
		}
	}
}

// TestRemotePathArgsCoverEveryService keeps the scan honest: every service the
// dispatcher exposes must be scanned by the generator, so no RPC method can
// escape classification by living on an unlisted receiver. Every excluded method
// must also be denied to remote clients, so it cannot leave the path table and
// stay reachable.
func TestRemotePathArgsCoverEveryService(t *testing.T) {
	tables := readGeneratorTables(t)

	for name := range (&coreServices{}).remoteServiceMap(true) {
		if !tables.services[name] {
			t.Errorf("dispatcher exposes %s but the generator does not scan it", name)
		}
	}
	for _, name := range remoteOnlyServices {
		if !tables.services[name] {
			t.Errorf("generator does not scan the remote-only service %s", name)
		}
	}

	for key := range tables.excluded {
		if !remoteDeniedMethods[key] {
			t.Errorf("%s is excluded from the path table but not denied to remote clients", key)
		}
	}

	if _, statErr := os.Stat(generatorSourcePath); statErr != nil {
		t.Fatalf("generator source: %v", statErr)
	}
}

// TestRemotePathArgsSpotChecks pins two concrete kinds: a relative file
// reference keeps its suffix flag, and an absolute path stays absolute.
func TestRemotePathArgsSpotChecks(t *testing.T) {
	readFile, ok := remotePathArgs["FilesService.ReadRepoFile"]
	if !ok {
		t.Fatal("FilesService.ReadRepoFile missing from remotePathArgs")
	}
	want := []remoteserver.PathArg{
		{Index: 0},
		{Index: 1, Relative: true, FileRef: true},
	}
	if !reflect.DeepEqual(readFile, want) {
		t.Errorf("FilesService.ReadRepoFile = %v, want %v", readFile, want)
	}

	stage, ok := remotePathArgs["GitService.StageFile"]
	if !ok {
		t.Fatal("GitService.StageFile missing from remotePathArgs")
	}
	wantStage := []remoteserver.PathArg{{Index: 0}, {Index: 1, Relative: true}}
	if !reflect.DeepEqual(stage, wantStage) {
		t.Errorf("GitService.StageFile = %v, want %v", stage, wantStage)
	}
}
