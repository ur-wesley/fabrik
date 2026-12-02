package remoteserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"reflect"
	"sort"
)

// ErrUnknownMethod is returned for methods that do not exist, are not
// exported, have an unsupported shape, or are denied. Denied methods report
// the same error so their existence is not revealed.
var ErrUnknownMethod = errors.New("remoteserver: unknown method")

// ErrBadArgs is returned when the argument count or an argument's JSON does
// not match the method signature.
var ErrBadArgs = errors.New("remoteserver: bad arguments")

var (
	contextType = reflect.TypeOf((*context.Context)(nil)).Elem()
	errorType   = reflect.TypeOf((*error)(nil)).Elem()
)

// boundMethod is one dispatchable method, validated at construction time.
type boundMethod struct {
	name    string
	fn      reflect.Value // method func; receiver is the first argument
	recv    reflect.Value
	params  []reflect.Type // excluding receiver and injected context
	hasCtx  bool
	nValues int  // number of non-error return values (0, 1, or more)
	hasErr  bool // last return is exactly error
}

// Dispatcher routes JSON-encoded calls onto Go service methods by reflection.
// The method table is built once in NewDispatcher and is read-only afterwards,
// so Call is safe for concurrent use.
type Dispatcher struct {
	methods map[string]*boundMethod
}

// NewDispatcher builds a dispatch table from services, keyed by the caller
// supplied service name (keys are "<service>.<Method>"). Exported methods only.
// Methods listed in denied, methods with unsupported return shapes, and
// methods that take context.Context anywhere but first are skipped and logged.
func NewDispatcher(services map[string]any, denied map[string]bool) *Dispatcher {
	d := &Dispatcher{methods: make(map[string]*boundMethod)}
	for svcName, svc := range services {
		if svc == nil {
			log.Printf("remoteserver: skipping service %s: nil", svcName)
			continue
		}
		recv := reflect.ValueOf(svc)
		typ := recv.Type()
		for i := 0; i < typ.NumMethod(); i++ {
			m := typ.Method(i)
			key := svcName + "." + m.Name
			if denied[key] {
				continue
			}
			bm, reason := newBoundMethod(key, m, recv)
			if bm == nil {
				log.Printf("remoteserver: skipping %s: %s", key, reason)
				continue
			}
			d.methods[key] = bm
		}
	}
	return d
}

// newBoundMethod validates a method's signature. It returns nil and a reason
// when the signature is not supported.
func newBoundMethod(key string, m reflect.Method, recv reflect.Value) (*boundMethod, string) {
	ft := m.Func.Type()
	// ft.In(0) is the receiver.
	bm := &boundMethod{name: key, fn: m.Func, recv: recv}

	first := 1
	if ft.NumIn() > 1 && ft.In(1) == contextType {
		bm.hasCtx = true
		first = 2
	}
	if ft.IsVariadic() {
		return nil, "variadic methods are not supported"
	}
	for i := first; i < ft.NumIn(); i++ {
		if ft.In(i) == contextType {
			return nil, "context.Context must be the first parameter"
		}
		bm.params = append(bm.params, ft.In(i))
	}

	// Only the exact error type marks an error return, and only in the final
	// position. A concrete type that merely implements error is an ordinary value.
	n := ft.NumOut()
	if n > 0 && ft.Out(n-1) == errorType {
		bm.hasErr = true
		n--
	}
	for i := 0; i < n; i++ {
		if ft.Out(i) == errorType {
			return nil, "error must be the last return value"
		}
	}
	bm.nValues = n
	return bm, ""
}

// Has reports whether method ("<service>.<Method>") is dispatchable.
func (d *Dispatcher) Has(method string) bool {
	_, ok := d.methods[method]
	return ok
}

// Methods returns the sorted list of dispatchable method names.
func (d *Dispatcher) Methods() []string {
	out := make([]string, 0, len(d.methods))
	for k := range d.methods {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// Call invokes method with JSON-encoded args in parameter order. The result is
// null for no values, the value for one, and a JSON array for several (Wails
// binding parity). A non-nil error returned by the method is returned unchanged. A panic in the
// method is recovered, logged, and reported as "internal error in <method>".
func (d *Dispatcher) Call(ctx context.Context, method string, args []json.RawMessage) (result json.RawMessage, err error) {
	bm, ok := d.methods[method]
	if !ok {
		return nil, ErrUnknownMethod
	}
	if ctx == nil {
		ctx = context.Background()
	}

	defer func() {
		if r := recover(); r != nil {
			log.Printf("remoteserver: panic in %s: %v", method, r)
			result = nil
			err = fmt.Errorf("internal error in %s", method)
		}
	}()

	if len(args) != len(bm.params) {
		return nil, fmt.Errorf("%w: %s takes %d args, got %d", ErrBadArgs, method, len(bm.params), len(args))
	}

	in := make([]reflect.Value, 0, len(args)+2)
	in = append(in, bm.recv)
	if bm.hasCtx {
		in = append(in, reflect.ValueOf(ctx))
	}
	for i, t := range bm.params {
		ptr := reflect.New(t)
		if err := json.Unmarshal(args[i], ptr.Interface()); err != nil {
			return nil, fmt.Errorf("%w: %s arg %d: %v", ErrBadArgs, method, i, err)
		}
		in = append(in, ptr.Elem())
	}

	out := bm.fn.Call(in)

	if bm.hasErr {
		// The last return is exactly of type error (an interface), so IsNil is safe.
		if errV := out[len(out)-1]; !errV.IsNil() {
			return nil, errV.Interface().(error)
		}
	}
	var payload any
	switch bm.nValues {
	case 0:
		return json.RawMessage("null"), nil
	case 1:
		payload = out[0].Interface()
	default:
		// Multiple values: a JSON array in return order, matching Wails bindings.
		vals := make([]any, bm.nValues)
		for i := range vals {
			vals[i] = out[i].Interface()
		}
		payload = vals
	}
	raw, mErr := json.Marshal(payload)
	if mErr != nil {
		return nil, fmt.Errorf("marshal result of %s: %w", method, mErr)
	}
	return raw, nil
}
