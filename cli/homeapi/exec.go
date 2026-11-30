package homeapi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"sync/atomic"
	"time"

	"github.com/dop251/goja"
)

const (
	defaultExecTimeout = 10 * time.Second
	defaultMaxCalls    = 200
	maxResultJSONBytes = 65536
	maxLogLines        = 200
	maxLogBytes        = 65536
	logTruncatedMarker = "…(logs truncated)"
)

// ExecOptions bounds a script run. Zero values mean 10s and 200 calls.
type ExecOptions struct {
	Timeout  time.Duration
	MaxCalls int
}

// ExecResult is the outcome of running a script.
type ExecResult struct {
	Result    any        `json:"result,omitempty"`
	ChangeSet *ChangeSet `json:"change_set,omitempty"`
	Error     string     `json:"error,omitempty"`
	Logs      []string   `json:"logs"`
	OK        bool       `json:"ok"`
}

// execState is the per-run state shared by the bound JS functions.
// It is only touched from the goroutine running the VM.
type execState struct {
	ctx      context.Context
	vm       *goja.Runtime
	logs     []string
	changes  []Change
	max      int
	calls    int
	logBytes int
	logCut   bool
}

// addLog records one console line. Once the line or byte cap is reached, later
// lines are dropped and a single truncation marker is appended.
func (st *execState) addLog(line string) {
	if st.logCut {
		return
	}
	if len(st.logs) >= maxLogLines || st.logBytes+len(line) > maxLogBytes {
		st.logCut = true
		st.logs = append(st.logs, logTruncatedMarker)
		return
	}
	st.logBytes += len(line)
	st.logs = append(st.logs, line)
}

// Exec runs code as the body of an async function with fabrik.<ns>.<op>
// bindings and console.log. Read and additive ops run immediately; change and
// destructive ops are staged into a change set. A change set is saved whenever
// a non-read op was called, even if the script later fails.
func Exec(ctx context.Context, reg *Registry, code string, opts ExecOptions) ExecResult {
	if opts.Timeout <= 0 {
		opts.Timeout = defaultExecTimeout
	}
	if opts.MaxCalls <= 0 {
		opts.MaxCalls = defaultMaxCalls
	}

	vm := goja.New()
	st := &execState{ctx: ctx, vm: vm, max: opts.MaxCalls, logs: []string{}}
	if err := bindRegistry(vm, reg, st); err != nil {
		return ExecResult{Error: "internal error: " + err.Error(), Logs: st.logs}
	}

	var timedOut atomic.Bool
	timer := time.AfterFunc(opts.Timeout, func() {
		timedOut.Store(true)
		vm.Interrupt("timeout")
	})
	defer timer.Stop()

	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-ctx.Done():
			vm.Interrupt("cancelled")
		case <-done:
		}
	}()

	res := ExecResult{Logs: st.logs}
	v, err := vm.RunString("(async () => {\n" + code + "\n})()")
	switch {
	case err != nil && timedOut.Load():
		res.Error = fmt.Sprintf("script timed out after %s", opts.Timeout)
	case err != nil && ctx.Err() != nil:
		res.Error = "script cancelled"
	case err != nil:
		res.Error = err.Error()
	default:
		plain, msg := settlePromise(v)
		if msg != "" {
			res.Error = msg
		} else {
			res.OK = true
			res.Result = truncateResult(plain)
		}
	}
	res.Logs = st.logs

	if hasNonReadChange(st.changes) {
		cs := &ChangeSet{
			ID:        newChangeSetID(),
			CreatedAt: time.Now().UTC().Format(time.RFC3339Nano),
			Changes:   st.changes,
		}
		if serr := SaveChangeSet(cs); serr != nil {
			res.OK = false
			res.Error = joinError(res.Error, "save change set: "+serr.Error())
		}
		res.ChangeSet = cs
	}
	return res
}

// bindRegistry exposes every registered op as fabrik.<namespace>.<name> and
// installs the console.log capture on vm.
func bindRegistry(vm *goja.Runtime, reg *Registry, st *execState) error {
	fabrik := vm.NewObject()
	nsObjs := map[string]*goja.Object{}
	for _, name := range reg.sortedNames() {
		op := reg.ops[name]
		nsObj, ok := nsObjs[op.Namespace]
		if !ok {
			nsObj = vm.NewObject()
			nsObjs[op.Namespace] = nsObj
			if err := fabrik.Set(op.Namespace, nsObj); err != nil {
				return err
			}
		}
		if err := nsObj.Set(op.Name, st.bind(op)); err != nil {
			return err
		}
	}
	if err := vm.Set("fabrik", fabrik); err != nil {
		return err
	}

	console := vm.NewObject()
	if err := console.Set("log", func(call goja.FunctionCall) goja.Value {
		parts := make([]string, 0, len(call.Arguments))
		for _, a := range call.Arguments {
			parts = append(parts, a.String())
		}
		st.addLog(strings.Join(parts, " "))
		return goja.Undefined()
	}); err != nil {
		return err
	}
	return vm.Set("console", console)
}

// settlePromise converts the settled promise value into the script result,
// returning a non-empty message when the script failed.
func settlePromise(v goja.Value) (result any, errMsg string) {
	p, ok := v.Export().(*goja.Promise)
	if !ok {
		return nil, "internal error: script did not produce a promise"
	}
	switch p.State() {
	case goja.PromiseStateFulfilled:
		plain, err := plainJSON(p.Result().Export())
		if err != nil {
			return nil, err.Error()
		}
		return plain, ""
	case goja.PromiseStateRejected:
		return nil, p.Result().String()
	case goja.PromiseStatePending:
		return nil, "script did not complete (pending promise)"
	default:
		return nil, "script did not complete (pending promise)"
	}
}

// throwJS throws v as the script-visible exception from a bound op. Native
// goja callbacks cannot return errors to the script; panicking with a goja
// value is the documented throw mechanism and the VM recovers it into a throw.
func throwJS(v goja.Value) goja.Value {
	panic(v) //nolint:forbidigo // panic is goja's exception mechanism; the VM recovers it into a script throw.
}

// bind wraps op as a synchronous JS function taking at most one argument.
func (st *execState) bind(op Op) func(goja.FunctionCall) goja.Value {
	vm := st.vm
	return func(call goja.FunctionCall) goja.Value {
		st.calls++
		if st.calls > st.max {
			return throwJS(vm.NewTypeError(fmt.Sprintf("too many fabrik calls (limit %d)", st.max)))
		}
		var args json.RawMessage
		if len(call.Arguments) > 0 {
			b, err := json.Marshal(call.Arguments[0].Export())
			if err != nil {
				return throwJS(vm.NewGoError(err))
			}
			args = b
		}
		if op.Validate != nil {
			if err := callGuarded(op, func() error { return op.Validate(args) }); err != nil {
				return throwJS(vm.NewGoError(err))
			}
		}
		summary := op.FullName()
		if op.Summarize != nil {
			var s string
			if err := callGuarded(op, func() error { s = op.Summarize(args); return nil }); err != nil {
				return throwJS(vm.NewGoError(err))
			}
			summary = s
		}

		if op.Risk == RiskRead || op.Risk == RiskAdditive {
			return st.callImmediate(op, args, summary)
		}

		// change / destructive: stage only.
		st.changes = append(st.changes, Change{
			Op: op.FullName(), Args: args, Summary: summary, Risk: op.Risk,
			Status: ChangePending,
		})
		return vm.ToValue(map[string]any{"staged": true, "summary": summary})
	}
}

// callImmediate runs read and additive ops synchronously, recording the
// additive outcome in the change set. Failures throw into the script.
func (st *execState) callImmediate(op Op, args json.RawMessage, summary string) goja.Value {
	vm := st.vm
	var result any
	var undo *OpCall
	err := callGuarded(op, func() error {
		var e error
		result, undo, e = op.Run(st.ctx, args)
		return e
	})
	if err != nil {
		if op.Risk == RiskAdditive {
			st.changes = append(st.changes, Change{
				Op: op.FullName(), Args: args, Summary: summary, Risk: op.Risk,
				Status: ChangeFailed, Error: err.Error(),
			})
		}
		return throwJS(vm.NewGoError(err))
	}
	plain, err := plainJSON(result)
	if err != nil {
		return throwJS(vm.NewGoError(err))
	}
	if op.Risk == RiskAdditive {
		st.changes = append(st.changes, Change{
			Op: op.FullName(), Args: args, Summary: summary, Risk: op.Risk,
			Status: ChangeApplied, Result: plain, Undo: undo,
		})
	}
	return vm.ToValue(plain)
}

// callGuarded runs fn for op and converts a Go panic inside op code into an
// error, so one misbehaving op cannot crash the host or lose the change set.
func callGuarded(op Op, fn func() error) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("op %s panicked: %v", op.FullName(), r)
		}
	}()
	return fn()
}

func hasNonReadChange(changes []Change) bool {
	for _, c := range changes {
		if c.Risk != RiskRead {
			return true
		}
	}
	return false
}

// truncateResult caps the JSON size of a script result at maxResultJSONBytes.
// Oversized results are replaced by their truncated JSON text.
func truncateResult(v any) any {
	b, err := json.Marshal(v)
	if err != nil || len(b) <= maxResultJSONBytes {
		return v
	}
	return string(b[:maxResultJSONBytes]) + "...(truncated)"
}

func newChangeSetID() string {
	var b [3]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("cs_%d", time.Now().UnixNano())
	}
	return fmt.Sprintf("cs_%d_%s", time.Now().UnixNano(), hex.EncodeToString(b[:]))
}

func joinError(a, b string) string {
	if a == "" {
		return b
	}
	return a + "; " + b
}
