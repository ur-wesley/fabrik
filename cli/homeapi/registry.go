// Package homeapi implements the "Home" agent API: a registry of
// namespaced operations (fabrik.<namespace>.<op>), change sets that stage
// risky operations for later review, and a JS script engine that runs agent
// scripts against the registry.
package homeapi

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// Risk classifies an operation. read and additive ops run immediately;
// change and destructive ops are staged into a change set.
type Risk string

const (
	RiskRead        Risk = "read"
	RiskAdditive    Risk = "additive"
	RiskChange      Risk = "change"
	RiskDestructive Risk = "destructive"
)

// OpCall names an operation and its JSON arguments.
type OpCall struct {
	Op   string          `json:"op"`
	Args json.RawMessage `json:"args,omitempty"`
}

// Op is a single operation exposed to scripts as fabrik.<Namespace>.<Name>.
type Op struct {
	Run func(ctx context.Context, args json.RawMessage) (result any, undo *OpCall, err error)
	// Summarize and Validate are optional (default FullName); Validate errors throw into JS unrecorded.
	Summarize func(args json.RawMessage) string
	Validate  func(args json.RawMessage) error
	// Signature is TypeScript, e.g. "addItem(args: {target: string; label?: string}): Item".
	Namespace, Name, Signature, Doc string
	Risk                            Risk
}

// FullName returns "namespace.name".
func (o Op) FullName() string {
	return o.Namespace + "." + o.Name
}

// Registry holds the operations available to scripts.
type Registry struct {
	ops map[string]Op
}

// NewRegistry returns an empty registry.
func NewRegistry() *Registry {
	return &Registry{ops: map[string]Op{}}
}

// Default returns a registry populated with the built-in operations.
func Default() *Registry {
	r := NewRegistry()
	registerBuiltins(r)
	return r
}

// Register adds an op. It panics on an empty namespace/name or a duplicate FullName.
func (r *Registry) Register(op Op) {
	if op.Namespace == "" || op.Name == "" {
		//nolint:forbidigo // init-time wiring; invalid ops are programmer errors.
		panic("homeapi: op namespace and name must be non-empty")
	}
	name := op.FullName()
	if _, dup := r.ops[name]; dup {
		//nolint:forbidigo // init-time wiring; invalid ops are programmer errors.
		panic(fmt.Sprintf("homeapi: duplicate op %q", name))
	}
	r.ops[name] = op
}

// Lookup returns the op registered under fullName.
func (r *Registry) Lookup(fullName string) (Op, bool) {
	op, ok := r.ops[fullName]
	return op, ok
}

// Namespaces returns the sorted, distinct namespaces of registered ops.
func (r *Registry) Namespaces() []string {
	seen := map[string]bool{}
	for _, op := range r.ops {
		seen[op.Namespace] = true
	}
	out := make([]string, 0, len(seen))
	for ns := range seen {
		out = append(out, ns)
	}
	sort.Strings(out)
	return out
}

// Describe returns one line per op signature in the namespace, or in all
// namespaces when namespace is "". Returns "" when nothing matches.
func (r *Registry) Describe(namespace string) string {
	var lines []string
	for _, name := range r.sortedNames() {
		op := r.ops[name]
		if namespace != "" && op.Namespace != namespace {
			continue
		}
		line := "fabrik." + op.Namespace + "." + op.Signature
		if op.Doc != "" {
			line += " // " + op.Doc
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

// sortedNames returns the FullNames of all ops in sorted order.
func (r *Registry) sortedNames() []string {
	names := make([]string, 0, len(r.ops))
	for name := range r.ops {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
