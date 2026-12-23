// Command gen-remote-pathargs scans the GUI service RPC methods and emits two tables:
//   - remote_pathargs_gen.go: "Service.Method" to the wire-argument indexes that carry filesystem paths.
//   - remote_access_gen.go: "Service.Method" to the capability, scope and resources a remote call needs.
//
// Access rules are inferred from parameter and method names. remote_access_overrides.go
// (remoteAccessOverrides) replaces the inference for a method entirely. A method with no inferred
// resource and no override is an error, so every remote method is classified on purpose.
//
// Run from gui/: go run ./cmd/gen-remote-pathargs
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// remoteServices are the receiver type names whose methods are reachable over remote RPC.
var remoteServices = map[string]bool{
	"CanvasService":        true,
	"FilesService":         true,
	"ChatService":          true,
	"GitService":           true,
	"GraphService":         true,
	"HomeService":          true,
	"IssueService":         true,
	"MemoryService":        true,
	"ProjectConfigService": true,
	"SchedulerService":     true,
	"SyncService":          true,
	"TeamService":          true,
	"ServerInfoService":    true,
	"TerminalService":      true,
	"WorkflowService":      true,
	"WorkspaceService":     true,
}

// pathParamNames are lowercased parameter names treated as paths.
var pathParamNames = map[string]bool{
	"repo":         true,
	"repopath":     true,
	"fileref":      true,
	"reporoot":     true,
	"root":         true,
	"dir":          true,
	"path":         true,
	"cwd":          true,
	"workdir":      true,
	"initialdir":   true,
	"fallbackroot": true,
	"projectroot":  true,
	"reldir":       true,
	"filepath":     true,
	"relpath":      true,
	"issuerepo":    true,
}

// relativeParamNames are the lowercased path parameter names that must be relative paths.
var relativeParamNames = map[string]bool{
	"reldir":   true,
	"relpath":  true,
	"filepath": true,
	"fileref":  true,
}

// pathArg is one path parameter: its wire-argument index and how it is validated.
type pathArg struct {
	Index    int
	Relative bool
	FileRef  bool
}

// kind is how a path argument is validated. It is the payload of overrides.
type kind struct {
	Relative bool
	FileRef  bool
}

// overrides classifies arguments whose names do not reveal their kind, keyed by "Service.Method"
// and then by wire index. An override replaces any name-based entry for that index. The generator
// fails if an override names a method it did not find.
var overrides = map[string]map[int]kind{}

// excluded methods are left out of the path table. WorkspaceService.SuggestDirectories,
// WorkspaceService.BrowseDirectories, WorkspaceService.DiscoverOpenCodeProjects,
// WorkspaceService.CloneRepo, WorkspaceService.CreateProject, and
// WorkspaceService.DefaultProjectsDir are denied to remote clients (remoteDeniedMethods);
// remotes use the ServerInfoService equivalents, which confine themselves to the shared roots.
var excluded = map[string]bool{
	"WorkspaceService.SuggestDirectories":       true,
	"WorkspaceService.BrowseDirectories":        true,
	"WorkspaceService.DiscoverOpenCodeProjects": true,
	"WorkspaceService.CloneRepo":                true,
	"WorkspaceService.CreateProject":            true,
	"WorkspaceService.DefaultProjectsDir":       true,
}

const (
	accessOverridesFile = "remote_access_overrides.go"
	accessOverridesVar  = "remoteAccessOverrides"
	idExemptionsVar     = "remoteAccessIDExemptions"
	deniedFile          = "remote_denied.go"
	deniedVar           = "remoteDeniedMethods"
	serverInfoFile      = "server_info.go"
)

// viewPrefixes are method-name prefixes that make a method a read, capability view. A prefix matches
// only at a CamelCase boundary: the next character is an uppercase letter, a digit, or the end of the name.
var viewPrefixes = []string{
	"Get", "List", "Read", "Search", "Status", "Check", "Detect", "Preview", "Parse", "Validate", "To",
	"Count", "Find", "Has", "Is", "Active", "Buffer", "Overview", "WikiList", "WikiRead", "WikiSearch",
	"WikiStatus", "Diff", "Log", "Show", "Context360", "Cypher", "Impact", "Trace", "Smart", "RouteMap",
	"DetectChanges", "Compression", "Most", "Recent",
}

// serviceCap is the capability of a service's methods that are not reads. WorkspaceService and
// ServerInfoService have no default: every non-read there must be classified by an override.
var serviceCap = map[string]string{
	"CanvasService":    "CapEdit",
	"ChatService":      "CapChat",
	"FilesService":     "CapView",
	"GitService":       "CapGitWrite",
	"GraphService":     "CapRun",
	"HomeService":      "CapEdit",
	"IssueService":     "CapEdit",
	"MemoryService":    "CapEdit",
	"SchedulerService": "CapRun",
	"TeamService":      "CapEdit",
	"TerminalService":  "CapTerminal",
	"WorkflowService":  "CapRun",
}

// resourceNames maps lowercased parameter names to the resource kind they identify. Path names and
// the service-specific session and run ids are resolved by resourceKind.
var resourceNames = map[string]string{
	"projectid":      "ResProject",
	"project":        "ResProject",
	"boardid":        "ResBoard",
	"destboardid":    "ResBoard",
	"thoughtid":      "ResThought",
	"rootthoughtid":  "ResThought",
	"branchid":       "ResBranch",
	"parentbranchid": "ResBranch",
	"winnerbranchid": "ResBranch",
	"branchaid":      "ResBranch",
	"branchbid":      "ResBranch",
	"workflowid":     "ResWorkflow",
	"jobid":          "ResQueueJob",
}

// sessionKinds and runKinds are the resource kinds of sessionid and runid, per service.
var (
	sessionKinds = map[string]string{"ChatService": "ResChatSession", "TerminalService": "ResTerminalSession"}
	runKinds     = map[string]string{"WorkflowService": "ResWorkflowRun", "WorkspaceService": "ResWikiRun"}
)

// capValues, scopeValues and kindValues map each remoteserver constant identifier to its wire value,
// for the review table. The identifiers are the only values the generator accepts.
var (
	capValues = map[string]string{
		"CapView":         "view",
		"CapChat":         "chat",
		"CapRun":          "run",
		"CapEdit":         "edit",
		"CapGitWrite":     "git_write",
		"CapTerminal":     "terminal",
		"CapAddProjects":  "add_projects",
		"CapMachineSetup": "machine_setup",
		"CapPortForward":  "port_forward",
	}
	scopeValues = map[string]string{
		"ScopeResource": "resource",
		"ScopeFiltered": "filtered",
		"ScopeGlobal":   "global",
	}
	kindValues = map[string]string{
		"ResPath":            "path",
		"ResProject":         "project",
		"ResBoard":           "board",
		"ResThought":         "thought",
		"ResBranch":          "branch",
		"ResEdge":            "edge",
		"ResChatSession":     "chat_session",
		"ResTerminalSession": "terminal_session",
		"ResWorkflow":        "workflow",
		"ResWorkflowRun":     "workflow_run",
		"ResQueueJob":        "queue_job",
		"ResDropItem":        "drop_item",
		"ResOutcome":         "outcome",
		"ResImproveItem":     "improve_item",
		"ResWikiRun":         "wiki_run",
		"ResChangeSet":       "change_set",
	}
)

// resourceSpec is one resource argument of an access rule. Kind is a remoteserver constant identifier.
type resourceSpec struct {
	Index    int
	Kind     string
	Each     bool
	Field    string
	Optional bool
}

// accessSpec is one method's access rule. Cap and Scope are remoteserver constant identifiers.
type accessSpec struct {
	Cap       string
	Scope     string
	Resources []resourceSpec
}

// wireParam is one wire argument of a method: its position, parameter name and whether it is a string.
type wireParam struct {
	Index  int
	Name   string
	String bool
}

// remoteFunc is a method of a remote service.
type remoteFunc struct {
	key  string // "Service.Method"
	svc  string
	name string
	fn   *ast.FuncDecl
}

func main() {
	dir := flag.String("dir", ".", "directory containing the gui package sources")
	out := flag.String("out", "remote_pathargs_gen.go", "path-argument output file")
	accessOut := flag.String("access-out", "remote_access_gen.go", "access table output file")
	flag.Parse()

	pathSrc, accessSrc, err := generate(*dir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "gen-remote-pathargs:", err)
		os.Exit(1)
	}
	if err := os.WriteFile(*out, pathSrc, 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "gen-remote-pathargs:", err)
		os.Exit(1)
	}
	if err := os.WriteFile(*accessOut, accessSrc, 0o644); err != nil {
		fmt.Fprintln(os.Stderr, "gen-remote-pathargs:", err)
		os.Exit(1)
	}
}

// generate returns the path-argument table and the access table sources for the package in dir.
func generate(dir string) (pathSrc, accessSrc []byte, err error) {
	rpc, err := rpcFiles(dir)
	if err != nil {
		return nil, nil, err
	}
	funcs, err := parseRemoteFuncs(token.NewFileSet(), rpc)
	if err != nil {
		return nil, nil, err
	}
	denied, err := deniedMethods(filepath.Join(dir, deniedFile))
	if err != nil {
		return nil, nil, err
	}

	table := map[string][]pathArg{}
	applied := map[string]bool{}
	for _, f := range funcs {
		// A denied method is never dispatched and an unexported one is not on the wire, so neither needs a
		// path check: both stay out of the table.
		if excluded[f.key] || denied[f.key] || !ast.IsExported(f.name) {
			continue
		}
		if _, ok := overrides[f.key]; ok {
			applied[f.key] = true
		}
		idx := applyOverrides(f.key, pathIndexes(f.fn.Type.Params))
		if len(idx) > 0 {
			table[f.key] = idx
		}
	}
	for key := range overrides {
		if !applied[key] {
			return nil, nil, fmt.Errorf("override %s matches no remote service method", key)
		}
	}
	if pathSrc, err = renderPathArgs(table); err != nil {
		return nil, nil, err
	}

	access, err := accessFromDir(dir)
	if err != nil {
		return nil, nil, err
	}
	if accessSrc, err = renderAccess(access); err != nil {
		return nil, nil, err
	}
	return pathSrc, accessSrc, nil
}

// extraRPCSourceFiles are non-rpc_* files that declare remote service methods.
// chat_t3_bridge.go and chat_t3_mcp.go own the T3 engine management and MCP wiring RPCs on ChatService.
var extraRPCSourceFiles = []string{"chat_t3_bridge.go", "chat_t3_mcp.go"}

// rpcFiles returns the non-test rpc_*.go files in dir, sorted, plus any extra
// RPC source files present.
func rpcFiles(dir string) ([]string, error) {
	paths, err := filepath.Glob(filepath.Join(dir, "rpc_*.go"))
	if err != nil {
		return nil, err
	}
	out := paths[:0]
	for _, p := range paths {
		if !strings.HasSuffix(p, "_test.go") {
			out = append(out, p)
		}
	}
	for _, name := range extraRPCSourceFiles {
		p := filepath.Join(dir, name)
		if fileExists(p) {
			out = append(out, p)
		}
	}
	sort.Strings(out)
	return out, nil
}

// parseRemoteFuncs returns the methods of remote services declared in paths.
func parseRemoteFuncs(fset *token.FileSet, paths []string) ([]remoteFunc, error) {
	var out []remoteFunc
	for _, path := range paths {
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return nil, err
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv == nil || len(fn.Recv.List) == 0 {
				continue
			}
			recv := receiverName(fn.Recv.List[0].Type)
			if !remoteServices[recv] {
				continue
			}
			name := fn.Name.Name
			out = append(out, remoteFunc{key: recv + "." + name, svc: recv, name: name, fn: fn})
		}
	}
	return out, nil
}

// applyOverrides returns idx with the overrides for method key applied, sorted by index.
func applyOverrides(key string, idx []pathArg) []pathArg {
	for index, k := range overrides[key] {
		replaced := false
		for i := range idx {
			if idx[i].Index == index {
				idx[i] = pathArg{Index: index, Relative: k.Relative, FileRef: k.FileRef}
				replaced = true
			}
		}
		if !replaced {
			idx = append(idx, pathArg{Index: index, Relative: k.Relative, FileRef: k.FileRef})
		}
	}
	sort.Slice(idx, func(i, j int) bool { return idx[i].Index < idx[j].Index })
	return idx
}

// renderPathArgs emits remote_pathargs_gen.go for the path table.
func renderPathArgs(table map[string][]pathArg) ([]byte, error) {
	keys := sortedKeys(table)
	var buf bytes.Buffer
	buf.WriteString("// Code generated by gen-remote-pathargs; DO NOT EDIT.\n\n")
	buf.WriteString("package main\n\n")
	buf.WriteString("import \"github.com/ur-wesley/fabrik/gui/internal/remoteserver\"\n\n")
	buf.WriteString("//nolint:gochecknoglobals\n")
	buf.WriteString("var remotePathArgs = remoteserver.PathArgs{\n")
	for _, k := range keys {
		parts := make([]string, len(table[k]))
		for i, pa := range table[k] {
			parts[i] = pa.literal()
		}
		fmt.Fprintf(&buf, "\t%q: {%s},\n", k, strings.Join(parts, ", "))
	}
	buf.WriteString("}\n")

	return format.Source(buf.Bytes())
}

// renderAccess emits remote_access_gen.go: a review table in the header, then the access table.
func renderAccess(table map[string]accessSpec) ([]byte, error) {
	keys := sortedKeys(table)
	var buf bytes.Buffer
	buf.WriteString("// Code generated by gen-remote-pathargs; DO NOT EDIT.\n//\n")
	buf.WriteString("// Review table, one line per method: method | cap | scope | resources.\n")
	buf.WriteString("// A resource is kind#argIndex; [] marks an each-element argument and .field a keyed identifier.\n")
	for _, k := range keys {
		s := table[k]
		fmt.Fprintf(&buf, "//   %s | %s | %s | %s\n", k, capValues[s.Cap], scopeValues[s.Scope], describeResources(s.Resources))
	}
	buf.WriteString("\npackage main\n\n")
	buf.WriteString("import \"github.com/ur-wesley/fabrik/gui/internal/remoteserver\"\n\n")
	buf.WriteString("//nolint:gochecknoglobals\n")
	buf.WriteString("var remoteAccess = remoteserver.AccessTable{\n")
	for _, k := range keys {
		s := table[k]
		fmt.Fprintf(&buf, "\t%q: {Cap: remoteserver.%s, Scope: remoteserver.%s", k, s.Cap, s.Scope)
		if len(s.Resources) > 0 {
			parts := make([]string, len(s.Resources))
			for i, r := range s.Resources {
				parts[i] = r.literal()
			}
			fmt.Fprintf(&buf, ", Resources: []remoteserver.ResourceArg{%s}", strings.Join(parts, ", "))
		}
		buf.WriteString("},\n")
	}
	buf.WriteString("}\n")
	return format.Source(buf.Bytes())
}

// describeResources renders resources for the review table.
func describeResources(res []resourceSpec) string {
	if len(res) == 0 {
		return "-"
	}
	parts := make([]string, len(res))
	for i, r := range res {
		s := fmt.Sprintf("%s#%d", kindValues[r.Kind], r.Index)
		if r.Each {
			s += "[]"
		}
		if r.Field != "" {
			s += "." + r.Field
		}
		if r.Optional {
			s += "?"
		}
		parts[i] = s
	}
	return strings.Join(parts, ", ")
}

// literal renders the resource as a composite literal of remoteserver.ResourceArg.
func (r resourceSpec) literal() string {
	fields := []string{fmt.Sprintf("Index: %d", r.Index), "Kind: remoteserver." + r.Kind}
	if r.Each {
		fields = append(fields, "Each: true")
	}
	if r.Field != "" {
		fields = append(fields, "Field: "+strconv.Quote(r.Field))
	}
	if r.Optional {
		fields = append(fields, "Optional: true")
	}
	return "{" + strings.Join(fields, ", ") + "}"
}

// accessFromDir returns the access rule of every exported remote method in dir, excluding denied methods.
// It fails listing each unclassified method and each override that names no method.
func accessFromDir(dir string) (map[string]accessSpec, error) {
	paths, err := rpcFiles(dir)
	if err != nil {
		return nil, err
	}
	if info := filepath.Join(dir, serverInfoFile); fileExists(info) {
		paths = append(paths, info)
	}
	funcs, err := parseRemoteFuncs(token.NewFileSet(), paths)
	if err != nil {
		return nil, err
	}
	var exported []remoteFunc
	for _, f := range funcs {
		if ast.IsExported(f.name) {
			exported = append(exported, f)
		}
	}
	denied, err := deniedMethods(filepath.Join(dir, deniedFile))
	if err != nil {
		return nil, err
	}
	ov, err := parseOverrides(filepath.Join(dir, accessOverridesFile))
	if err != nil {
		return nil, err
	}
	exempt, err := parseIDExemptions(filepath.Join(dir, accessOverridesFile))
	if err != nil {
		return nil, err
	}
	return buildAccess(exported, denied, ov, exempt)
}

// buildAccess classifies funcs. Overrides win entirely over inference. Denied methods get no entry.
// Every id parameter of a classified method must be covered by a resource of its entry, or be
// exempted with a reason by remoteAccessIDExemptions. Exemptions that match nothing are errors.
func buildAccess(funcs []remoteFunc, denied map[string]bool, ov map[string]accessSpec, exempt map[string]map[string]string) (map[string]accessSpec, error) {
	known := map[string]bool{}
	out := map[string]accessSpec{}
	var unclassified []string
	for _, f := range funcs {
		known[f.key] = true
		if denied[f.key] {
			continue
		}
		if spec, ok := ov[f.key]; ok {
			out[f.key] = spec
			continue
		}
		spec, ok := inferAccess(f)
		if !ok {
			unclassified = append(unclassified, f.key)
			continue
		}
		out[f.key] = spec
	}

	var uncovered []string
	used := map[string]bool{}
	for _, f := range funcs {
		spec, ok := out[f.key]
		if !ok {
			continue
		}
		covered := map[int]bool{}
		for _, r := range spec.Resources {
			covered[r.Index] = true
		}
		for _, p := range wireParams(f.fn.Type.Params) {
			if !isIDName(p.Name) || covered[p.Index] {
				continue
			}
			if _, ok := exempt[f.key][p.Name]; ok {
				used[f.key+" "+p.Name] = true
				continue
			}
			uncovered = append(uncovered, fmt.Sprintf("%s (%s)", f.key, p.Name))
		}
	}
	var stale []string
	for key, names := range exempt {
		for name := range names {
			if !used[key+" "+name] {
				stale = append(stale, fmt.Sprintf("%s (%s)", key, name))
			}
		}
	}

	var unknown []string
	for key := range ov {
		if !known[key] {
			unknown = append(unknown, key)
		}
	}
	if len(unknown)+len(unclassified)+len(uncovered)+len(stale) == 0 {
		return out, nil
	}
	sort.Strings(unknown)
	sort.Strings(unclassified)
	sort.Strings(uncovered)
	sort.Strings(stale)
	var msg strings.Builder
	for _, key := range unknown {
		fmt.Fprintf(&msg, "\n  override for unknown method %s", key)
	}
	if len(unclassified) > 0 {
		msg.WriteString("\n  unclassified remote methods (add them to " + accessOverridesFile + "):")
		for _, key := range unclassified {
			fmt.Fprintf(&msg, "\n    %s", key)
		}
	}
	if len(uncovered) > 0 {
		msg.WriteString("\n  id parameters with no resource and no exemption (map them or exempt them in remoteAccessIDExemptions):")
		for _, s := range uncovered {
			fmt.Fprintf(&msg, "\n    %s", s)
		}
	}
	for _, s := range stale {
		fmt.Fprintf(&msg, "\n  stale id exemption %s", s)
	}
	return nil, errors.New(strings.TrimPrefix(msg.String(), "\n"))
}

// isIDName reports whether a parameter name identifies a record: id or ids in any case, or a name
// ending in ID, IDs, Id or Ids (fooID, fooId, fooIDs, fooIds).
func isIDName(name string) bool {
	lower := strings.ToLower(name)
	if lower == "id" || lower == "ids" {
		return true
	}
	for _, suffix := range []string{"ID", "IDs", "Id", "Ids"} {
		if strings.HasSuffix(name, suffix) {
			return true
		}
	}
	return false
}

// parseIDExemptions reads remoteAccessIDExemptions: method key to parameter name to the reason the
// id is not a project resource. A missing file or variable has no exemptions.
func parseIDExemptions(path string) (map[string]map[string]string, error) {
	lit, err := mapLiteral(path, idExemptionsVar)
	if err != nil || lit == nil {
		return map[string]map[string]string{}, err
	}
	out := map[string]map[string]string{}
	for _, elt := range lit.Elts {
		kv, ok := elt.(*ast.KeyValueExpr)
		if !ok {
			return nil, fmt.Errorf("%s: %s entries must be key: value", path, idExemptionsVar)
		}
		key, err := stringLit(kv.Key)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		inner, ok := kv.Value.(*ast.CompositeLit)
		if !ok {
			return nil, fmt.Errorf("%s: exemptions for %s must be a map literal", path, key)
		}
		if _, dup := out[key]; dup {
			return nil, fmt.Errorf("%s: duplicate exemption entry for %s", path, key)
		}
		out[key] = map[string]string{}
		for _, ie := range inner.Elts {
			ikv, ok := ie.(*ast.KeyValueExpr)
			if !ok {
				return nil, fmt.Errorf("%s: exemption for %s must be name: reason", path, key)
			}
			name, err := stringLit(ikv.Key)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", path, err)
			}
			reason, err := stringLit(ikv.Value)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", path, err)
			}
			if strings.TrimSpace(reason) == "" {
				return nil, fmt.Errorf("%s: exemption %s (%s) needs a reason", path, key, name)
			}
			out[key][name] = reason
		}
	}
	return out, nil
}

// inferAccess applies the naming rules to a method with no override. It reports false when the method
// has no inferred resource, or when it is not a read and its service has no default capability.
func inferAccess(f remoteFunc) (accessSpec, bool) {
	var res []resourceSpec
	for _, p := range wireParams(f.fn.Type.Params) {
		if k := resourceKind(f.svc, p); k != "" {
			res = append(res, resourceSpec{Index: p.Index, Kind: k})
		}
	}
	if len(res) == 0 {
		return accessSpec{}, false
	}
	capID := serviceCap[f.svc]
	// Terminal reads stay terminal: buffers and listings expose shell output.
	if f.svc != "TerminalService" && isViewName(f.name) {
		capID = "CapView"
	}
	if capID == "" {
		return accessSpec{}, false
	}
	return accessSpec{Cap: capID, Scope: "ScopeResource", Resources: res}, true
}

// resourceKind returns the resource kind an argument identifies, or "" when its name identifies none.
func resourceKind(svc string, p wireParam) string {
	lower := strings.ToLower(p.Name)
	switch {
	case p.String && pathParamNames[lower] && !relativeParamNames[lower]:
		return "ResPath"
	case lower == "sessionid":
		return sessionKinds[svc]
	case lower == "runid":
		return runKinds[svc]
	}
	return resourceNames[lower]
}

// isViewName reports whether name starts with a read prefix at a CamelCase boundary.
func isViewName(name string) bool {
	for _, p := range viewPrefixes {
		if !strings.HasPrefix(name, p) {
			continue
		}
		rest := name[len(p):]
		if rest == "" || isUpperASCII(rest[0]) || isDigitASCII(rest[0]) {
			return true
		}
	}
	return false
}

func isUpperASCII(c byte) bool { return 'A' <= c && c <= 'Z' }
func isDigitASCII(c byte) bool { return '0' <= c && c <= '9' }

// deniedMethods returns the keys of remoteDeniedMethods in path. The file and the variable are required:
// a missing denied set would silently expose every method the denied list exists to hide.
func deniedMethods(path string) (map[string]bool, error) {
	lit, err := mapLiteral(path, deniedVar)
	if err != nil {
		return nil, err
	}
	if lit == nil {
		return nil, fmt.Errorf("%s: %s is required (missing file or variable)", path, deniedVar)
	}
	out := map[string]bool{}
	for _, elt := range lit.Elts {
		kv, ok := elt.(*ast.KeyValueExpr)
		if !ok {
			return nil, fmt.Errorf("%s: %s entries must be key: value", path, deniedVar)
		}
		key, err := stringLit(kv.Key)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		out[key] = true
	}
	return out, nil
}

// parseOverrides reads remoteAccessOverrides from path. A missing file has no overrides.
func parseOverrides(path string) (map[string]accessSpec, error) {
	lit, err := mapLiteral(path, accessOverridesVar)
	if err != nil || lit == nil {
		return map[string]accessSpec{}, err
	}
	out := map[string]accessSpec{}
	for _, elt := range lit.Elts {
		kv, ok := elt.(*ast.KeyValueExpr)
		if !ok {
			return nil, fmt.Errorf("%s: entries must be key: value", path)
		}
		key, err := stringLit(kv.Key)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		if _, dup := out[key]; dup {
			return nil, fmt.Errorf("%s: duplicate override for %s", path, key)
		}
		val, ok := kv.Value.(*ast.CompositeLit)
		if !ok {
			return nil, fmt.Errorf("%s: override %s must be a composite literal", path, key)
		}
		spec, err := parseAccessLit(val)
		if err != nil {
			return nil, fmt.Errorf("%s: override %s: %w", path, key, err)
		}
		out[key] = spec
	}
	return out, nil
}

// parseAccessLit reads a remoteserver.MethodAccess literal.
func parseAccessLit(lit *ast.CompositeLit) (accessSpec, error) {
	var spec accessSpec
	for _, elt := range lit.Elts {
		kv, ok := elt.(*ast.KeyValueExpr)
		if !ok {
			return spec, errors.New("fields must be keyed")
		}
		field, ok := kv.Key.(*ast.Ident)
		if !ok {
			return spec, errors.New("fields must be names")
		}
		var err error
		switch field.Name {
		case "Cap":
			spec.Cap, err = constName(kv.Value, capValues)
		case "Scope":
			spec.Scope, err = constName(kv.Value, scopeValues)
		case "Resources":
			spec.Resources, err = parseResources(kv.Value)
		default:
			err = fmt.Errorf("unknown field %s", field.Name)
		}
		if err != nil {
			return spec, err
		}
	}
	if spec.Cap == "" || spec.Scope == "" {
		return spec, errors.New("Cap and Scope are required")
	}
	if spec.Scope == "ScopeResource" && len(spec.Resources) == 0 {
		return spec, errors.New("ScopeResource needs at least one resource")
	}
	if spec.Scope != "ScopeResource" && len(spec.Resources) > 0 {
		return spec, fmt.Errorf("%s takes no resources", spec.Scope)
	}
	return spec, nil
}

// parseResources reads a []remoteserver.ResourceArg literal.
func parseResources(expr ast.Expr) ([]resourceSpec, error) {
	lit, ok := expr.(*ast.CompositeLit)
	if !ok {
		return nil, errors.New("Resources must be a slice literal")
	}
	var out []resourceSpec
	for _, elt := range lit.Elts {
		rl, ok := elt.(*ast.CompositeLit)
		if !ok {
			return nil, errors.New("resource entries must be composite literals")
		}
		var r resourceSpec
		for _, f := range rl.Elts {
			kv, ok := f.(*ast.KeyValueExpr)
			if !ok {
				return nil, errors.New("resource fields must be keyed")
			}
			name, ok := kv.Key.(*ast.Ident)
			if !ok {
				return nil, errors.New("resource fields must be names")
			}
			var err error
			switch name.Name {
			case "Index":
				r.Index, err = intLit(kv.Value)
			case "Kind":
				r.Kind, err = constName(kv.Value, kindValues)
			case "Each":
				r.Each, err = boolLit(kv.Value)
			case "Field":
				r.Field, err = stringLit(kv.Value)
			case "Optional":
				r.Optional, err = boolLit(kv.Value)
			default:
				err = fmt.Errorf("unknown resource field %s", name.Name)
			}
			if err != nil {
				return nil, err
			}
		}
		if r.Kind == "" {
			return nil, errors.New("resource Kind is required")
		}
		out = append(out, r)
	}
	return out, nil
}

// mapLiteral returns the composite literal of the package-level var name in path, or nil when the
// file or the var does not exist.
func mapLiteral(path, name string) (*ast.CompositeLit, error) {
	if !fileExists(path) {
		return nil, nil
	}
	file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
	if err != nil {
		return nil, err
	}
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.VAR {
			continue
		}
		for _, spec := range gen.Specs {
			vs, ok := spec.(*ast.ValueSpec)
			if !ok || len(vs.Names) != 1 || vs.Names[0].Name != name || len(vs.Values) != 1 {
				continue
			}
			lit, ok := vs.Values[0].(*ast.CompositeLit)
			if !ok {
				return nil, fmt.Errorf("%s: %s must be a composite literal", path, name)
			}
			return lit, nil
		}
	}
	return nil, nil
}

// constName returns the identifier of a remoteserver constant, which must be a key of allowed.
func constName(expr ast.Expr, allowed map[string]string) (string, error) {
	var name string
	switch e := expr.(type) {
	case *ast.SelectorExpr:
		pkg, ok := e.X.(*ast.Ident)
		if !ok || pkg.Name != "remoteserver" {
			return "", errors.New("constants must be remoteserver.<Name>")
		}
		name = e.Sel.Name
	case *ast.Ident:
		name = e.Name
	default:
		return "", errors.New("expected a remoteserver constant")
	}
	if _, ok := allowed[name]; !ok {
		return "", fmt.Errorf("unknown constant %s", name)
	}
	return name, nil
}

func stringLit(expr ast.Expr) (string, error) {
	lit, ok := expr.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return "", errors.New("expected a string literal")
	}
	return strconv.Unquote(lit.Value)
}

func intLit(expr ast.Expr) (int, error) {
	lit, ok := expr.(*ast.BasicLit)
	if !ok || lit.Kind != token.INT {
		return 0, errors.New("expected an integer literal")
	}
	return strconv.Atoi(lit.Value)
}

func boolLit(expr ast.Expr) (bool, error) {
	id, ok := expr.(*ast.Ident)
	if !ok || (id.Name != "true" && id.Name != "false") {
		return false, errors.New("expected true or false")
	}
	return id.Name == "true", nil
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// pathIndexes returns the wire-argument indexes of string parameters named like paths.
// A leading context.Context parameter is not a wire argument and is not counted.
func pathIndexes(params *ast.FieldList) []pathArg {
	var out []pathArg
	for _, p := range wireParams(params) {
		lower := strings.ToLower(p.Name)
		if p.String && pathParamNames[lower] {
			out = append(out, pathArg{Index: p.Index, Relative: relativeParamNames[lower], FileRef: lower == "fileref"})
		}
	}
	return out
}

// wireParams returns the wire arguments of params. A leading context.Context is not a wire argument.
// An unnamed parameter takes an index but has no name.
func wireParams(params *ast.FieldList) []wireParam {
	if params == nil {
		return nil
	}
	var out []wireParam
	idx := 0
	for fi, field := range params.List {
		if fi == 0 && isContextType(field.Type) {
			continue
		}
		if len(field.Names) == 0 {
			idx++
			continue
		}
		isString := isIdent(field.Type, "string")
		for _, name := range field.Names {
			out = append(out, wireParam{Index: idx, Name: name.Name, String: isString})
			idx++
		}
	}
	return out
}

// pathArg literal renders the pathArg as a composite literal of remoteserver.PathArg.
func (pa pathArg) literal() string {
	fields := []string{fmt.Sprintf("Index: %d", pa.Index)}
	if pa.Relative {
		fields = append(fields, "Relative: true")
	}
	if pa.FileRef {
		fields = append(fields, "FileRef: true")
	}
	return "{" + strings.Join(fields, ", ") + "}"
}

// receiverName returns the type name of a method receiver, unwrapping a pointer.
func receiverName(expr ast.Expr) string {
	if star, ok := expr.(*ast.StarExpr); ok {
		expr = star.X
	}
	if id, ok := expr.(*ast.Ident); ok {
		return id.Name
	}
	return ""
}

func isContextType(expr ast.Expr) bool {
	sel, ok := expr.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	pkg, ok := sel.X.(*ast.Ident)
	return ok && pkg.Name == "context" && sel.Sel.Name == "Context"
}

func isIdent(expr ast.Expr, name string) bool {
	id, ok := expr.(*ast.Ident)
	return ok && id.Name == name
}
