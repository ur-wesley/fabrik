package scheduler

import (
	"context"
	"strings"
	"testing"
)

func TestSandboxBridgeSameStepIDInTwoRunsStaysSeparate(t *testing.T) {
	emitted := make(chan SandboxExecRequest, 2)
	b := NewSandboxBridge(func(_ string, data any) {
		req, ok := data.(SandboxExecRequest)
		if !ok {
			t.Errorf("unexpected sandbox payload type %T", data)
			return
		}
		emitted <- req
	})

	type outcome struct {
		err error
		res SandboxExecResult
	}
	start := func(runID string) chan outcome {
		ch := make(chan outcome, 1)
		go func() {
			res, err := b.Run(context.Background(), SandboxExecRequest{
				RunID: runID, StepID: "build-sandbox", RepoPath: "/repo/" + runID,
			})
			ch <- outcome{res: res, err: err}
		}()
		return ch
	}
	doneA := start("run-a")
	<-emitted
	doneB := start("run-b")
	<-emitted

	if err := b.Complete(SandboxExecResult{RunID: "run-b", StepID: "build-sandbox", Stdout: "from-b"}); err != nil {
		t.Fatalf("Complete run-b: %v", err)
	}
	gotB := <-doneB
	if gotB.err != nil || gotB.res.Stdout != "from-b" || gotB.res.RunID != "run-b" {
		t.Fatalf("run-b received %+v, %v; want its own result", gotB.res, gotB.err)
	}

	select {
	case got := <-doneA:
		t.Fatalf("run-a finished early with %+v, %v", got.res, got.err)
	default:
	}

	if err := b.Complete(SandboxExecResult{RunID: "run-a", StepID: "build-sandbox", Stdout: "from-a"}); err != nil {
		t.Fatalf("Complete run-a: %v", err)
	}
	gotA := <-doneA
	if gotA.err != nil || gotA.res.Stdout != "from-a" || gotA.res.RunID != "run-a" {
		t.Fatalf("run-a received %+v, %v; want its own result", gotA.res, gotA.err)
	}

	if err := b.Complete(SandboxExecResult{RunID: "run-a", StepID: "build-sandbox"}); err == nil {
		t.Fatal("completing a finished step must fail")
	}
}

func TestSandboxBridgeCompleteNeedsRunAndStep(t *testing.T) {
	b := NewSandboxBridge(func(string, any) {})
	if err := b.Complete(SandboxExecResult{RunID: "run-x", StepID: "s1"}); err == nil {
		t.Fatal("completing an unknown step must fail")
	}
	var nilBridge *SandboxBridge
	if err := nilBridge.Complete(SandboxExecResult{RunID: "run-x", StepID: "s1"}); err == nil {
		t.Fatal("nil bridge must fail")
	}
}

func TestSandboxBridgeCancelRemovesOnlyOwnWaiter(t *testing.T) {
	emitted := make(chan struct{}, 2)
	b := NewSandboxBridge(func(string, any) { emitted <- struct{}{} })

	ctxA, cancelA := context.WithCancel(context.Background())
	defer cancelA()
	doneA := make(chan error, 1)
	go func() {
		_, err := b.Run(ctxA, SandboxExecRequest{RunID: "run-a", StepID: "s1"})
		doneA <- err
	}()
	<-emitted

	doneB := make(chan SandboxExecResult, 1)
	go func() {
		res, rerr := b.Run(context.Background(), SandboxExecRequest{RunID: "run-b", StepID: "s1"})
		if rerr != nil {
			t.Errorf("run-b: %v", rerr)
		}
		doneB <- res
	}()
	<-emitted

	cancelA()
	if err := <-doneA; err == nil || !strings.Contains(err.Error(), "canceled") {
		t.Fatalf("run-a cancel error = %v", err)
	}
	if err := b.Complete(SandboxExecResult{RunID: "run-b", StepID: "s1", Stdout: "ok"}); err != nil {
		t.Fatalf("run-b must still be pending after run-a cancel: %v", err)
	}
	if res := <-doneB; res.Stdout != "ok" {
		t.Fatalf("run-b stdout = %q", res.Stdout)
	}
}
