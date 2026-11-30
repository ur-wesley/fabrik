package homeapi

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

var errBadID = errors.New("bad id")

func TestExecReturnsValueAndLogs(t *testing.T) {
	reg, _ := newTestRegistry(t)
	res := Exec(context.Background(), reg, `console.log("hi", 1); return {a: fabrik.t.get()}`, ExecOptions{})
	if !res.OK {
		t.Fatalf("OK=false, Error=%q", res.Error)
	}
	if !reflect.DeepEqual(res.Logs, []string{"hi 1"}) {
		t.Errorf("Logs = %v, want [hi 1]", res.Logs)
	}
	m, ok := res.Result.(map[string]any)
	if !ok {
		t.Fatalf("Result type = %T, want map[string]any", res.Result)
	}
	if _, ok := m["a"]; !ok {
		t.Errorf("Result missing key a: %v", m)
	}
	if res.ChangeSet != nil {
		t.Errorf("read-only script produced a change set: %+v", res.ChangeSet)
	}
}

func TestExecStagesDestructive(t *testing.T) {
	reg, st := newTestRegistry(t)
	st.store = []string{"x"}
	res := Exec(context.Background(), reg, `return fabrik.t.del({id:"x"})`, ExecOptions{})
	if !res.OK {
		t.Fatalf("OK=false, Error=%q", res.Error)
	}
	if res.ChangeSet == nil {
		t.Fatal("ChangeSet is nil, want staged set")
	}
	if res.ChangeSet.Status != "pending" {
		t.Errorf("set status = %q, want pending", res.ChangeSet.Status)
	}
	if len(res.ChangeSet.Changes) != 1 || res.ChangeSet.Changes[0].Status != "pending" {
		t.Fatalf("changes = %+v, want one pending change", res.ChangeSet.Changes)
	}
	if len(st.log) != 0 {
		t.Errorf("destructive op ran: log = %v", st.log)
	}
	if !reflect.DeepEqual(st.store, []string{"x"}) {
		t.Errorf("store mutated: %v", st.store)
	}
	path := filepath.Join(os.Getenv("FABRIK_HOME_DIR"), "changesets", res.ChangeSet.ID+".json")
	if _, err := os.Stat(path); err != nil {
		t.Errorf("change set file missing at %s: %v", path, err)
	}
}

func TestExecAdditiveAppliesWithUndo(t *testing.T) {
	reg, st := newTestRegistry(t)
	res := Exec(context.Background(), reg, `fabrik.t.add({id:"a"})`, ExecOptions{})
	if !res.OK {
		t.Fatalf("OK=false, Error=%q", res.Error)
	}
	if !reflect.DeepEqual(st.store, []string{"a"}) {
		t.Errorf("store = %v, want [a]", st.store)
	}
	if res.ChangeSet == nil || len(res.ChangeSet.Changes) != 1 {
		t.Fatalf("ChangeSet = %+v, want one change", res.ChangeSet)
	}
	c := res.ChangeSet.Changes[0]
	if c.Status != "applied" {
		t.Errorf("change status = %q, want applied", c.Status)
	}
	if c.Undo == nil || c.Undo.Op != "t.remove" {
		t.Errorf("Undo = %+v, want op t.remove", c.Undo)
	}
	if res.ChangeSet.Status != "applied" {
		t.Errorf("set status = %q, want applied", res.ChangeSet.Status)
	}
}

func TestExecSavesChangeSetOnScriptError(t *testing.T) {
	reg, _ := newTestRegistry(t)
	res := Exec(context.Background(), reg, `fabrik.t.add({}); throw new Error("boom")`, ExecOptions{})
	if res.OK {
		t.Fatal("OK=true, want false")
	}
	if !strings.Contains(res.Error, "boom") {
		t.Errorf("Error = %q, want it to contain boom", res.Error)
	}
	if res.ChangeSet == nil {
		t.Fatal("ChangeSet nil, want saved set despite script error")
	}
	if len(res.ChangeSet.Changes) != 1 || res.ChangeSet.Changes[0].Status != "applied" {
		t.Errorf("changes = %+v, want one applied change", res.ChangeSet.Changes)
	}
}

func TestExecTimeout(t *testing.T) {
	reg, _ := newTestRegistry(t)
	start := time.Now()
	res := Exec(context.Background(), reg, `while(true){}`, ExecOptions{Timeout: 200 * time.Millisecond})
	if res.OK {
		t.Fatal("OK=true, want false")
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Errorf("Exec took %v, want < 2s", elapsed)
	}
}

func TestExecMaxCalls(t *testing.T) {
	reg, _ := newTestRegistry(t)
	res := Exec(context.Background(), reg,
		`for (let i = 0; i < 5; i++) { fabrik.t.add({id: "x" + i}); }`,
		ExecOptions{MaxCalls: 3})
	if res.OK {
		t.Fatal("OK=true, want false when exceeding MaxCalls")
	}
}

func TestExecNoOpsNoChangeSet(t *testing.T) {
	reg, _ := newTestRegistry(t)
	res := Exec(context.Background(), reg, `return 1+1`, ExecOptions{})
	if !res.OK {
		t.Fatalf("OK=false, Error=%q", res.Error)
	}
	if res.ChangeSet != nil {
		t.Errorf("ChangeSet = %+v, want nil", res.ChangeSet)
	}
	if res.Result != float64(2) {
		t.Errorf("Result = %v (%T), want float64(2)", res.Result, res.Result)
	}
}

func TestExecValidateRejects(t *testing.T) {
	reg, st := newTestRegistry(t)
	ran := false
	reg.Register(Op{
		Namespace: "t", Name: "checked", Signature: "checked(args: {id: string}): void",
		Risk: RiskAdditive,
		Validate: func(args json.RawMessage) error {
			if decodeID(args) == "bad" {
				return errBadID
			}
			return nil
		},
		Run: func(ctx context.Context, args json.RawMessage) (any, *OpCall, error) {
			ran = true
			return nil, nil, nil
		},
	})
	res := Exec(context.Background(), reg, `fabrik.t.checked({id:"bad"})`, ExecOptions{})
	if res.OK {
		t.Fatal("OK=true, want false when Validate rejects")
	}
	if res.ChangeSet != nil {
		t.Errorf("ChangeSet = %+v, want nil (nothing recorded)", res.ChangeSet)
	}
	if ran {
		t.Error("Run was called despite Validate error")
	}
	if len(st.log) != 0 {
		t.Errorf("unexpected side effects: %v", st.log)
	}
}

func TestExecOpPanicIsContained(t *testing.T) {
	reg, _ := newTestRegistry(t)
	reg.Register(Op{
		Namespace: "t", Name: "boom", Signature: "boom(args: {}): void",
		Risk: RiskAdditive,
		Run: func(ctx context.Context, args json.RawMessage) (any, *OpCall, error) {
			//nolint:forbidigo // deliberate panic: exercises the op panic recovery path.
			panic("kaboom")
		},
	})
	res := Exec(context.Background(), reg, `fabrik.t.add({}); fabrik.t.boom({})`, ExecOptions{})
	if res.OK {
		t.Fatal("OK=true, want false after op panic")
	}
	if !strings.Contains(res.Error, "panicked") {
		t.Errorf("Error = %q, want it to mention panicked", res.Error)
	}
	if res.ChangeSet == nil {
		t.Fatal("ChangeSet nil, want saved set containing the applied t.add")
	}
	var addChange *Change
	for i := range res.ChangeSet.Changes {
		if res.ChangeSet.Changes[i].Op == "t.add" {
			addChange = &res.ChangeSet.Changes[i]
		}
	}
	if addChange == nil {
		t.Fatalf("no t.add change in set: %+v", res.ChangeSet.Changes)
	}
	if addChange.Status != "applied" {
		t.Errorf("t.add status = %q, want applied", addChange.Status)
	}
	if addChange.Undo == nil || addChange.Undo.Op != "t.remove" {
		t.Errorf("t.add Undo = %+v, want t.remove", addChange.Undo)
	}
}

func TestExecLogsCapped(t *testing.T) {
	reg, _ := newTestRegistry(t)
	res := Exec(context.Background(), reg, `for (let i = 0; i < 1000; i++) { console.log("line " + i) }`, ExecOptions{})
	if len(res.Logs) > 201 {
		t.Fatalf("len(Logs) = %d, want <= 201", len(res.Logs))
	}
	if len(res.Logs) == 0 {
		t.Fatal("Logs empty, want captured lines")
	}
	if last := res.Logs[len(res.Logs)-1]; last != "…(logs truncated)" {
		t.Errorf("last log line = %q, want the truncation marker", last)
	}
	if res.Logs[0] != "line 0" {
		t.Errorf("first log line = %q, want line 0", res.Logs[0])
	}
}

func TestExecLogBytesCapped(t *testing.T) {
	reg, _ := newTestRegistry(t)
	big := strings.Repeat("x", 4096)
	res := Exec(context.Background(), reg, `for (let i = 0; i < 100; i++) { console.log("`+big+`") }`, ExecOptions{})
	total := 0
	for _, l := range res.Logs {
		total += len(l)
	}
	if total > 65536+len("…(logs truncated)") {
		t.Fatalf("total log bytes = %d, want <= 65536 plus marker", total)
	}
	if last := res.Logs[len(res.Logs)-1]; last != "…(logs truncated)" {
		t.Errorf("last log line = %q, want the truncation marker", last)
	}
}
