package remoteserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"reflect"
	"strings"
	"sync"
	"testing"
)

type fakeItem struct {
	X int `json:"x"`
}

type fakeSvc struct{}

func (f *fakeSvc) Echo(s string) string      { return s }
func (f *fakeSvc) Add(a, b int) (int, error) { return a + b, nil }
func (f *fakeSvc) Fail() error               { return errors.New("boom failure") }
func (f *fakeSvc) WithCtx(ctx context.Context, n int) int {
	if ctx.Err() != nil {
		return -1
	}
	return n
}
func (f *fakeSvc) Ptr(p *fakeItem) int {
	if p == nil {
		return -1
	}
	return p.X
}
func (f *fakeSvc) Boom()          { panic("secret-panic-value") }
func (f *fakeSvc) Nop()           {}
func (f *fakeSvc) Nothing() []int { return nil }
func (f *fakeSvc) Secret() string { return "s" }

//lint:ignore U1000 unexported method intentionally kept to test reflection filtering
func (f *fakeSvc) hidden() string { return "h" }
func (f *fakeSvc) CtxLast(n int, ctx context.Context) int {
	return n
}
func (f *fakeSvc) TwoVals() (int, int)   { return 1, 2 }
func (f *fakeSvc) IntStr() (int, string) { return 1, "a" }
func (f *fakeSvc) Triple() (*fakeItem, bool, error) {
	return &fakeItem{X: 1}, true, nil
}
func (f *fakeSvc) TripleFail() (*fakeItem, bool, error) {
	return nil, false, errors.New("triple failed")
}

//lint:ignore ST1008 intentionally non-idiomatic return order to test dispatcher handling
func (f *fakeSvc) ErrFirst() (error, int) { return nil, 1 }
func (f *fakeSvc) Variadic(xs ...int) int { return len(xs) }

// errLike is a concrete type that implements error. Methods returning it are
// value-returning methods, not error-only methods.
type errLike struct {
	V int `json:"v"`
}

func (e *errLike) Error() string { return fmt.Sprintf("errLike %d", e.V) }

func (f *fakeSvc) Find() *errLike          { return &errLike{V: 9} }
func (f *fakeSvc) NilFind() *errLike       { return nil }
func (f *fakeSvc) Pair() (*errLike, error) { return &errLike{V: 4}, nil }
func (f *fakeSvc) PairFail() (*errLike, error) {
	return nil, errors.New("pair failed")
}

func rawArgs(s ...string) []json.RawMessage {
	out := make([]json.RawMessage, len(s))
	for i, v := range s {
		out[i] = json.RawMessage(v)
	}
	return out
}

func newFakeDispatcher() *Dispatcher {
	return NewDispatcher(
		map[string]any{"Fake": &fakeSvc{}},
		map[string]bool{"Fake.Secret": true},
	)
}

func TestDispatchCallsMethods(t *testing.T) {
	d := newFakeDispatcher()
	tests := []struct {
		name    string
		method  string
		args    []json.RawMessage
		want    string
		wantErr string
	}{
		{"string echo", "Fake.Echo", rawArgs(`"hi"`), `"hi"`, ""},
		{"two ints with error return", "Fake.Add", rawArgs(`2`, `3`), `5`, ""},
		{"struct pointer", "Fake.Ptr", rawArgs(`{"x":7}`), `7`, ""},
		{"null pointer is nil", "Fake.Ptr", rawArgs(`null`), `-1`, ""},
		{"no return value", "Fake.Nop", nil, `null`, ""},
		{"nil slice encodes null", "Fake.Nothing", nil, `null`, ""},
		{"error only returns error", "Fake.Fail", nil, "", "boom failure"},
		// Wails decodes null as the zero value for non-nilable params too.
		{"null int arg is zero value", "Fake.Add", rawArgs(`null`, `3`), `3`, ""},
		{"concrete error-implementing value", "Fake.Find", nil, `{"v":9}`, ""},
		{"typed nil error-implementing value", "Fake.NilFind", nil, `null`, ""},
		{"(T, error) with error-implementing T", "Fake.Pair", nil, `{"v":4}`, ""},
		{"(T, error) returning error", "Fake.PairFail", nil, "", "pair failed"},
		{"(T1, T2, error) becomes array", "Fake.Triple", nil, `[{"x":1},true]`, ""},
		{"(T1, T2, error) error path", "Fake.TripleFail", nil, "", "triple failed"},
		{"(int, string) becomes array", "Fake.IntStr", nil, `[1,"a"]`, ""},
		{"(int, int) becomes array", "Fake.TwoVals", nil, `[1,2]`, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := d.Call(context.Background(), tc.method, tc.args)
			if tc.wantErr != "" {
				if err == nil || err.Error() != tc.wantErr {
					t.Fatalf("err = %v, want %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if string(got) != tc.want {
				t.Fatalf("result = %s, want %s", got, tc.want)
			}
		})
	}
}

func TestDispatchUnknownMethod(t *testing.T) {
	d := newFakeDispatcher()
	for _, m := range []string{"Fake.Nope", "Other.Echo", "Fake.hidden"} {
		if _, err := d.Call(context.Background(), m, nil); !errors.Is(err, ErrUnknownMethod) {
			t.Fatalf("%s: err = %v, want ErrUnknownMethod", m, err)
		}
		if d.Has(m) {
			t.Fatalf("Has(%s) = true, want false", m)
		}
	}
}

func TestDispatchDeniedMethodHidden(t *testing.T) {
	d := newFakeDispatcher()
	if d.Has("Fake.Secret") {
		t.Fatal("Has(denied) = true, want false")
	}
	if _, err := d.Call(context.Background(), "Fake.Secret", nil); !errors.Is(err, ErrUnknownMethod) {
		t.Fatalf("denied call err = %v, want ErrUnknownMethod", err)
	}
	for _, m := range d.Methods() {
		if m == "Fake.Secret" {
			t.Fatal("Methods() includes denied method")
		}
	}
}

func TestDispatchBadArgs(t *testing.T) {
	d := newFakeDispatcher()
	tests := []struct {
		name     string
		method   string
		args     []json.RawMessage
		wantSnip string
	}{
		{"too few args", "Fake.Add", rawArgs(`1`), "Fake.Add"},
		{"too many args", "Fake.Add", rawArgs(`1`, `2`, `3`), "Fake.Add"},
		{"wrong type", "Fake.Echo", rawArgs(`5`), "arg 0"},
		{"wrong type second arg", "Fake.Add", rawArgs(`1`, `"x"`), "arg 1"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := d.Call(context.Background(), tc.method, tc.args)
			if !errors.Is(err, ErrBadArgs) {
				t.Fatalf("err = %v, want ErrBadArgs", err)
			}
			if !strings.Contains(err.Error(), tc.wantSnip) {
				t.Fatalf("err = %q, want it to contain %q", err, tc.wantSnip)
			}
		})
	}
}

func TestDispatchMethodsList(t *testing.T) {
	d := newFakeDispatcher()
	want := []string{
		"Fake.Add",
		"Fake.Boom",
		"Fake.Echo",
		"Fake.Fail",
		"Fake.Find",
		"Fake.IntStr",
		"Fake.NilFind",
		"Fake.Nop",
		"Fake.Nothing",
		"Fake.Pair",
		"Fake.PairFail",
		"Fake.Ptr",
		"Fake.Triple",
		"Fake.TripleFail",
		"Fake.TwoVals",
		"Fake.WithCtx",
	}
	got := d.Methods()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Methods() = %v, want %v", got, want)
	}
}

func TestDispatchRejectsBadShapes(t *testing.T) {
	d := newFakeDispatcher()
	for _, m := range []string{"Fake.CtxLast", "Fake.ErrFirst", "Fake.Variadic"} {
		if d.Has(m) {
			t.Fatalf("Has(%s) = true, want false (bad shape)", m)
		}
		if _, err := d.Call(context.Background(), m, nil); !errors.Is(err, ErrUnknownMethod) {
			t.Fatalf("%s: err = %v, want ErrUnknownMethod", m, err)
		}
	}
}

func TestDispatchContextInjected(t *testing.T) {
	d := newFakeDispatcher()

	got, err := d.Call(context.Background(), "Fake.WithCtx", rawArgs(`5`))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if string(got) != "5" {
		t.Fatalf("live ctx result = %s, want 5", got)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	got, err = d.Call(ctx, "Fake.WithCtx", rawArgs(`5`))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if string(got) != "-1" {
		t.Fatalf("canceled ctx result = %s, want -1 (ctx not visible)", got)
	}
}

func TestDispatchPanicRecovered(t *testing.T) {
	var buf bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&buf)
	defer log.SetOutput(prev)

	d := newFakeDispatcher()
	res, err := d.Call(context.Background(), "Fake.Boom", nil)
	if err == nil {
		t.Fatal("expected error from panicking method")
	}
	if res != nil {
		t.Fatalf("result = %s, want nil", res)
	}
	if err.Error() != "internal error in Fake.Boom" {
		t.Fatalf("err = %q, want %q", err.Error(), "internal error in Fake.Boom")
	}
	if strings.Contains(err.Error(), "secret-panic-value") {
		t.Fatal("panic value leaked into returned error")
	}
	if !strings.Contains(buf.String(), "remoteserver: panic in Fake.Boom") {
		t.Fatalf("log output = %q, want panic log line", buf.String())
	}
}

func TestDispatchConcurrentCalls(t *testing.T) {
	d := newFakeDispatcher()
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			echo := fmt.Sprintf(`"msg-%d"`, i)
			got, err := d.Call(context.Background(), "Fake.Echo", rawArgs(echo))
			if err != nil || string(got) != echo {
				t.Errorf("Echo %d: got %s, err %v", i, got, err)
			}
			got, err = d.Call(context.Background(), "Fake.Add", rawArgs(fmt.Sprint(i), "100"))
			if err != nil || string(got) != fmt.Sprint(i+100) {
				t.Errorf("Add %d: got %s, err %v", i, got, err)
			}
		}(i)
	}
	wg.Wait()
}

func TestDispatchNilContextDoesNotPanic(t *testing.T) {
	d := newFakeDispatcher()
	// WithCtx calls ctx.Err(), so a nil ctx reaching the method would panic
	// and surface as an internal error. Result 5 proves a non-nil ctx arrived.
	//lint:ignore SA1012 intentionally testing nil context handling
	got, err := d.Call(nil, "Fake.WithCtx", rawArgs(`5`)) //nolint:staticcheck // testing nil ctx
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if string(got) != "5" {
		t.Fatalf("result = %s, want 5", got)
	}
}

func TestDispatchTolerantOfNilServices(t *testing.T) {
	var typedNil *fakeSvc
	var d *Dispatcher
	func() {
		defer func() {
			if r := recover(); r != nil {
				t.Fatalf("NewDispatcher panicked: %v", r)
			}
		}()
		d = NewDispatcher(
			map[string]any{"Untyped": nil, "Typed": typedNil},
			nil,
		)
	}()
	if d.Has("Untyped.Echo") {
		t.Fatal("untyped nil service should contribute no methods")
	}
	if !d.Has("Typed.Echo") {
		t.Fatal("typed nil pointer service should still expose its methods")
	}
}
