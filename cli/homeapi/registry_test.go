package homeapi

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// testOps holds the state mutated by the test ops registered by newTestRegistry.
type testOps struct {
	store []string
	log   []string
}

func decodeID(args json.RawMessage) string {
	var a struct {
		ID string `json:"id"`
	}
	if len(args) > 0 {
		if err := json.Unmarshal(args, &a); err != nil {
			return ""
		}
	}
	return a.ID
}

// newTestRegistry returns a fresh registry with the test ops t.get (read),
// t.add (additive, undo t.remove), t.remove (change, undo target), and
// t.del (destructive). It isolates FABRIK_HOME_DIR in a temp dir.
func newTestRegistry(t *testing.T) (*Registry, *testOps) {
	t.Helper()
	t.Setenv("FABRIK_HOME_DIR", t.TempDir())
	st := &testOps{}
	r := NewRegistry()
	r.Register(Op{
		Namespace: "t", Name: "get", Signature: "get(): string[]", Doc: "list items",
		Risk: RiskRead,
		Run: func(ctx context.Context, args json.RawMessage) (any, *OpCall, error) {
			return append([]string{}, st.store...), nil, nil
		},
	})
	r.Register(Op{
		Namespace: "t", Name: "add", Signature: "add(args: {id: string}): string",
		Risk: RiskAdditive,
		Run: func(ctx context.Context, args json.RawMessage) (any, *OpCall, error) {
			id := decodeID(args)
			st.store = append(st.store, id)
			st.log = append(st.log, "add:"+id)
			undo, merr := json.Marshal(map[string]string{"id": id})
			if merr != nil {
				return nil, nil, merr
			}
			return id, &OpCall{Op: "t.remove", Args: undo}, nil
		},
	})
	r.Register(Op{
		Namespace: "t", Name: "remove", Signature: "remove(args: {id: string}): void",
		Risk: RiskChange,
		Run: func(ctx context.Context, args json.RawMessage) (any, *OpCall, error) {
			id := decodeID(args)
			st.store = removeString(st.store, id)
			st.log = append(st.log, "remove:"+id)
			return nil, nil, nil
		},
	})
	r.Register(Op{
		Namespace: "t", Name: "del", Signature: "del(args: {id: string}): void",
		Risk: RiskDestructive,
		Run: func(ctx context.Context, args json.RawMessage) (any, *OpCall, error) {
			id := decodeID(args)
			st.store = removeString(st.store, id)
			st.log = append(st.log, "del:"+id)
			return nil, nil, nil
		},
	})
	return r, st
}

func removeString(xs []string, v string) []string {
	out := []string{}
	for _, x := range xs {
		if x != v {
			out = append(out, x)
		}
	}
	return out
}

func noopRun(ctx context.Context, args json.RawMessage) (any, *OpCall, error) {
	return nil, nil, nil
}

func TestRegistryDuplicatePanics(t *testing.T) {
	r := NewRegistry()
	r.Register(Op{Namespace: "t", Name: "x", Risk: RiskRead, Run: noopRun})
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic on duplicate registration")
		}
	}()
	r.Register(Op{Namespace: "t", Name: "x", Risk: RiskRead, Run: noopRun})
}

func TestDescribeListsSignatures(t *testing.T) {
	r, _ := newTestRegistry(t)
	desc := r.Describe("t")
	for _, sig := range []string{
		"get(): string[]",
		"add(args: {id: string}): string",
		"remove(args: {id: string}): void",
		"del(args: {id: string}): void",
	} {
		if !strings.Contains(desc, sig) {
			t.Errorf("Describe(\"t\") missing signature %q; got:\n%s", sig, desc)
		}
	}
	if got := r.Describe("nope"); got != "" {
		t.Errorf("Describe(unknown) = %q, want empty", got)
	}
}

func TestLookupAndNamespaces(t *testing.T) {
	r, _ := newTestRegistry(t)
	if _, ok := r.Lookup("t.add"); !ok {
		t.Error("Lookup(t.add) not found")
	}
	if _, ok := r.Lookup("t.missing"); ok {
		t.Error("Lookup(t.missing) unexpectedly found")
	}
	ns := r.Namespaces()
	if len(ns) != 1 || ns[0] != "t" {
		t.Errorf("Namespaces() = %v, want [t]", ns)
	}
	if got := (Op{Namespace: "quickreach", Name: "addItem"}).FullName(); got != "quickreach.addItem" {
		t.Errorf("FullName() = %q", got)
	}
}
