package homeapi

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// stageDel stages one t.del({id}) via Exec and returns the saved set.
func stageDel(t *testing.T, reg *Registry, id string) *ChangeSet {
	t.Helper()
	res := Exec(context.Background(), reg, fmt.Sprintf(`fabrik.t.del({id:%q})`, id), ExecOptions{})
	if !res.OK || res.ChangeSet == nil {
		t.Fatalf("stageDel: OK=%v Error=%q ChangeSet=%v", res.OK, res.Error, res.ChangeSet)
	}
	return res.ChangeSet
}

func TestApplyChangeSetRunsPending(t *testing.T) {
	reg, st := newTestRegistry(t)
	st.store = []string{"x"}
	cs := stageDel(t, reg, "x")
	if !reflect.DeepEqual(st.store, []string{"x"}) {
		t.Fatalf("store changed before apply: %v", st.store)
	}
	got, err := ApplyChangeSet(context.Background(), reg, cs.ID)
	if err != nil {
		t.Fatalf("ApplyChangeSet: %v", err)
	}
	if got.Status != "applied" {
		t.Errorf("set status = %q, want applied", got.Status)
	}
	if len(got.Changes) != 1 || got.Changes[0].Status != "applied" {
		t.Errorf("changes = %+v, want one applied", got.Changes)
	}
	if len(st.store) != 0 {
		t.Errorf("store = %v, want empty after del", st.store)
	}
	if !reflect.DeepEqual(st.log, []string{"del:x"}) {
		t.Errorf("log = %v, want [del:x]", st.log)
	}
}

func TestApplyTwiceFails(t *testing.T) {
	reg, st := newTestRegistry(t)
	st.store = []string{"x"}
	cs := stageDel(t, reg, "x")
	if _, err := ApplyChangeSet(context.Background(), reg, cs.ID); err != nil {
		t.Fatalf("first apply: %v", err)
	}
	if _, err := ApplyChangeSet(context.Background(), reg, cs.ID); err == nil {
		t.Fatal("second apply succeeded, want error")
	}
}

func TestDiscardChangeSet(t *testing.T) {
	reg, st := newTestRegistry(t)
	st.store = []string{"x"}
	cs := stageDel(t, reg, "x")
	got, err := DiscardChangeSet(cs.ID)
	if err != nil {
		t.Fatalf("DiscardChangeSet: %v", err)
	}
	if got.Status != "discarded" || got.Changes[0].Status != "discarded" {
		t.Errorf("status = %q / change %q, want discarded", got.Status, got.Changes[0].Status)
	}
	if !reflect.DeepEqual(st.store, []string{"x"}) {
		t.Errorf("store changed by discard: %v", st.store)
	}
	if _, err := ApplyChangeSet(context.Background(), reg, cs.ID); err == nil {
		t.Error("apply after discard succeeded, want error")
	}
	if _, err := DiscardChangeSet(cs.ID); err == nil {
		t.Error("discard twice succeeded, want error")
	}
}

func TestUndoChangeSet(t *testing.T) {
	reg, st := newTestRegistry(t)
	res := Exec(context.Background(), reg, `fabrik.t.add({id:"a"}); fabrik.t.add({id:"b"})`, ExecOptions{})
	if !res.OK || res.ChangeSet == nil {
		t.Fatalf("setup Exec: OK=%v Error=%q", res.OK, res.Error)
	}
	st.log = nil
	got, err := UndoChangeSet(context.Background(), reg, res.ChangeSet.ID)
	if err != nil {
		t.Fatalf("UndoChangeSet: %v", err)
	}
	if !reflect.DeepEqual(st.log, []string{"remove:b", "remove:a"}) {
		t.Errorf("undo order = %v, want [remove:b remove:a]", st.log)
	}
	if len(st.store) != 0 {
		t.Errorf("store = %v, want empty", st.store)
	}
	if got.Status != "undone" {
		t.Errorf("set status = %q, want undone", got.Status)
	}
	for _, c := range got.Changes {
		if c.Status != "undone" {
			t.Errorf("change %s status = %q, want undone", c.Op, c.Status)
		}
	}
	if _, err := UndoChangeSet(context.Background(), reg, res.ChangeSet.ID); err == nil {
		t.Error("second undo succeeded, want error (nothing undoable)")
	}
}

func TestListChangeSetsNewestFirstAndFilter(t *testing.T) {
	t.Setenv("FABRIK_HOME_DIR", t.TempDir())

	all, err := ListChangeSets("")
	if err != nil {
		t.Fatalf("ListChangeSets on empty home: %v", err)
	}
	if len(all) != 0 {
		t.Fatalf("empty home returned %d sets", len(all))
	}

	base := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	mk := func(id string, at time.Time, status ChangeStatus) *ChangeSet {
		return &ChangeSet{
			ID:        id,
			CreatedAt: at.Format(time.RFC3339Nano),
			Changes:   []Change{{Op: "t.del", Risk: RiskDestructive, Status: status}},
		}
	}
	for _, cs := range []*ChangeSet{
		mk("cs_a", base, "pending"),
		mk("cs_b", base.Add(time.Second), "applied"),
		mk("cs_c", base.Add(2*time.Second), "pending"),
	} {
		if serr := SaveChangeSet(cs); serr != nil {
			t.Fatalf("SaveChangeSet(%s): %v", cs.ID, serr)
		}
	}

	ids := func(sets []ChangeSet) []string {
		out := []string{}
		for _, s := range sets {
			out = append(out, s.ID)
		}
		return out
	}

	all, err = ListChangeSets("")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := ids(all), []string{"cs_c", "cs_b", "cs_a"}; !reflect.DeepEqual(got, want) {
		t.Errorf("all = %v, want %v", got, want)
	}
	pending, err := ListChangeSets("pending")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := ids(pending), []string{"cs_c", "cs_a"}; !reflect.DeepEqual(got, want) {
		t.Errorf("pending = %v, want %v", got, want)
	}
	applied, err := ListChangeSets("applied")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := ids(applied), []string{"cs_b"}; !reflect.DeepEqual(got, want) {
		t.Errorf("applied = %v, want %v", got, want)
	}
}

func TestStatusRule(t *testing.T) {
	cases := []struct {
		name     string
		want     string
		statuses []ChangeStatus
	}{
		{name: "pending wins", want: "pending", statuses: []ChangeStatus{"pending", "applied"}},
		{name: "pending beats failed", want: "pending", statuses: []ChangeStatus{"failed", "pending"}},
		{name: "failed gives partial", want: "partial", statuses: []ChangeStatus{"failed", "applied"}},
		{name: "all discarded", want: "discarded", statuses: []ChangeStatus{"discarded", "discarded"}},
		{name: "undone ignores discarded", want: "undone", statuses: []ChangeStatus{"undone", "discarded"}},
		{name: "all undone", want: "undone", statuses: []ChangeStatus{"undone", "undone"}},
		{name: "applied not undone", want: "applied", statuses: []ChangeStatus{"applied", "undone"}},
		{name: "discarded plus applied", want: "applied", statuses: []ChangeStatus{"discarded", "applied"}},
		{name: "all applied", want: "applied", statuses: []ChangeStatus{"applied", "applied"}},
	}
	t.Setenv("FABRIK_HOME_DIR", t.TempDir())
	for i, tc := range cases {
		changes := []Change{}
		for _, s := range tc.statuses {
			changes = append(changes, Change{Op: "t.x", Risk: RiskChange, Status: s})
		}
		cs := &ChangeSet{
			ID:        fmt.Sprintf("cs_rule_%d", i),
			CreatedAt: time.Now().UTC().Format(time.RFC3339Nano),
			Changes:   changes,
		}
		if serr := SaveChangeSet(cs); serr != nil {
			t.Fatalf("%s: SaveChangeSet: %v", tc.name, serr)
		}
		if cs.Status != tc.want {
			t.Errorf("%s: status = %q, want %q", tc.name, cs.Status, tc.want)
		}
	}
}

func TestApplyConcurrentRunsOnce(t *testing.T) {
	reg, _ := newTestRegistry(t)
	var counter atomic.Int32
	reg.Register(Op{
		Namespace: "t", Name: "count", Signature: "count(args: {}): void",
		Risk: RiskDestructive,
		Run: func(ctx context.Context, args json.RawMessage) (any, *OpCall, error) {
			counter.Add(1)
			return nil, nil, nil
		},
	})
	res := Exec(context.Background(), reg, `fabrik.t.count({})`, ExecOptions{})
	if !res.OK || res.ChangeSet == nil {
		t.Fatalf("stage: OK=%v Error=%q", res.OK, res.Error)
	}
	id := res.ChangeSet.ID

	var wg sync.WaitGroup
	start := make(chan struct{})
	errs := make([]error, 2)
	for i := range errs {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			_, errs[i] = ApplyChangeSet(context.Background(), reg, id)
		}(i)
	}
	close(start)
	wg.Wait()

	nilCount := 0
	for _, err := range errs {
		if err == nil {
			nilCount++
		}
	}
	if nilCount != 1 {
		t.Errorf("successful applies = %d, want exactly 1 (errs=%v)", nilCount, errs)
	}
	if got := counter.Load(); got != 1 {
		t.Errorf("op ran %d times, want 1", got)
	}
}

func TestUndoChangeSetRecordsAndClearsFailures(t *testing.T) {
	reg, st := newTestRegistry(t)
	failUndo := true
	reg.Register(Op{
		Namespace: "t", Name: "flaky", Signature: "flaky(args: {id: string}): string",
		Risk: RiskAdditive,
		Run: func(ctx context.Context, args json.RawMessage) (any, *OpCall, error) {
			id := decodeID(args)
			return id, &OpCall{Op: "t.failundo", Args: args}, nil
		},
	})
	reg.Register(Op{
		Namespace: "t", Name: "failundo", Signature: "failundo(args: {id: string}): void",
		Risk: RiskChange,
		Run: func(ctx context.Context, args json.RawMessage) (any, *OpCall, error) {
			if failUndo {
				return nil, nil, fmt.Errorf("boom")
			}
			return nil, nil, nil
		},
	})
	res := Exec(context.Background(), reg, `fabrik.t.add({id:"a"}); fabrik.t.flaky({id:"b"})`, ExecOptions{})
	if !res.OK || res.ChangeSet == nil {
		t.Fatalf("setup Exec: OK=%v Error=%q", res.OK, res.Error)
	}
	id := res.ChangeSet.ID

	got, err := UndoChangeSet(context.Background(), reg, id)
	if err == nil {
		t.Fatal("UndoChangeSet error = nil, want summary of the failed undo")
	}
	if !strings.Contains(err.Error(), "t.failundo") && !strings.Contains(err.Error(), "t.flaky") {
		t.Errorf("error %q does not name the failed change", err)
	}
	saved, gerr := GetChangeSet(id)
	if gerr != nil {
		t.Fatal(gerr)
	}
	var flakyChange *Change
	for i := range saved.Changes {
		if saved.Changes[i].Op == "t.flaky" {
			flakyChange = &saved.Changes[i]
		}
	}
	if flakyChange == nil || flakyChange.Error == "" {
		t.Fatalf("flaky change Error not recorded after failed undo: %+v", saved.Changes)
	}
	if flakyChange.Status != ChangeApplied {
		t.Errorf("failed undo status = %q, want applied (still undoable)", flakyChange.Status)
	}
	if len(st.store) != 0 {
		t.Errorf("successful undo of t.add did not run: store=%v", st.store)
	}
	if got.Changes[0].Status != ChangeUndone {
		t.Errorf("t.add status = %q, want undone", got.Changes[0].Status)
	}

	failUndo = false
	retry, err := UndoChangeSet(context.Background(), reg, id)
	if err != nil {
		t.Fatalf("retry UndoChangeSet: %v", err)
	}
	if retry.Status != "undone" {
		t.Errorf("set status after retry = %q, want undone", retry.Status)
	}
	for _, c := range retry.Changes {
		if c.Error != "" {
			t.Errorf("change %s still has Error %q after successful undo", c.Op, c.Error)
		}
	}
}

func TestListChangeSetsSkipsCorruptFile(t *testing.T) {
	t.Setenv("FABRIK_HOME_DIR", t.TempDir())
	good := &ChangeSet{
		ID:        "cs_1_good",
		CreatedAt: time.Now().UTC().Format(time.RFC3339Nano),
		Changes:   []Change{{Op: "t.del", Risk: RiskDestructive, Status: ChangePending}},
	}
	if err := SaveChangeSet(good); err != nil {
		t.Fatal(err)
	}
	dir, derr := changeSetDir()
	if derr != nil {
		t.Fatal(derr)
	}
	if err := os.WriteFile(filepath.Join(dir, "cs_2_bad.json"), []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	sets, err := ListChangeSets("")
	if err != nil {
		t.Fatalf("ListChangeSets failed on a corrupt file: %v", err)
	}
	if len(sets) != 1 || sets[0].ID != "cs_1_good" {
		t.Fatalf("sets = %+v, want only cs_1_good", sets)
	}
}
