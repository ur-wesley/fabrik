package canvasacp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeExecLauncher scripts the single child process an ExecAdapter turn starts.
type fakeExecLauncher struct {
	killed   chan struct{}
	launchFn func(spec execSpec)
	waitErr  error
	stdout   string
	stderr   string
	name     string
	spec     execSpec
	block    bool
	calls    int
}

func newFakeExecLauncher() *fakeExecLauncher {
	return &fakeExecLauncher{killed: make(chan struct{})}
}

func (l *fakeExecLauncher) launch(_ context.Context, name string, spec execSpec) (execProc, error) {
	l.calls++
	l.name = name
	l.spec = spec
	if l.launchFn != nil {
		l.launchFn(spec)
	}
	r, w := io.Pipe()
	go func() {
		if l.stdout != "" {
			//nolint:errcheck // the read side may already be gone after a cancel.
			io.WriteString(w, l.stdout)
		}
		if !l.block {
			//nolint:errcheck // best-effort pipe teardown.
			w.Close()
			return
		}
		<-l.killed
		//nolint:errcheck // best-effort pipe teardown.
		w.Close()
	}()
	return &fakeExecProc{out: r, stderr: l.stderr, waitErr: l.waitErr, killed: l.killed}, nil
}

// fakeExecProc is the scripted child process handed back by fakeExecLauncher.
type fakeExecProc struct {
	out     io.ReadCloser
	waitErr error
	killed  chan struct{}
	stderr  string
	once    sync.Once
}

func (p *fakeExecProc) Stdout() io.Reader { return p.out }

func (p *fakeExecProc) StderrTail() string { return p.stderr }

func (p *fakeExecProc) Kill() error {
	p.once.Do(func() { close(p.killed) })
	return nil
}

func (p *fakeExecProc) Wait() error { return p.waitErr }

// newExecTestAdapter builds an ExecAdapter over a scripted launcher.
func newExecTestAdapter(cfg ProviderInstanceConfig, l *fakeExecLauncher) *ExecAdapter {
	return NewExecAdapter("vibe", cfg, l.launch)
}

func execTestConfig(command ...string) ProviderInstanceConfig {
	return ProviderInstanceConfig{
		ID: "vibe", Driver: "exec", Enabled: true, Command: command,
		DefaultModel: "devstral", Models: []string{"devstral", "mistral-large"},
	}
}

func TestExecAdapterNameAndModels(t *testing.T) {
	a := newExecTestAdapter(execTestConfig("vibe", "{prompt}"), newFakeExecLauncher())
	assert.Equal(t, Provider("vibe"), a.Name(), "Name reports the instance id")

	models, err := a.ListModels(context.Background())
	require.NoError(t, err)
	require.Len(t, models, 2)
	assert.Equal(t, "devstral", models[0].ID)

	cfg := execTestConfig("vibe", "{prompt}")
	cfg.Models = nil
	a = newExecTestAdapter(cfg, newFakeExecLauncher())
	models, err = a.ListModels(context.Background())
	require.NoError(t, err)
	require.Len(t, models, 1)
	assert.Equal(t, "devstral", models[0].ID)

	cfg.DefaultModel = ""
	a = newExecTestAdapter(cfg, newFakeExecLauncher())
	models, err = a.ListModels(context.Background())
	require.NoError(t, err)
	assert.Empty(t, models)
}

func TestExecAdapterSendTextStreamsLinesAndCleansPromptFile(t *testing.T) {
	l := newFakeExecLauncher()
	l.stdout = "hello\nworld\n"
	var promptPath, promptBody string
	l.launchFn = func(spec execSpec) {
		promptPath = spec.Args[len(spec.Args)-1]
		raw, err := os.ReadFile(promptPath)
		require.NoError(t, err)
		promptBody = string(raw)
	}
	a := newExecTestAdapter(execTestConfig(
		"vibe", "--auto-approve", "--workdir", "{workdir}", "--prompt-file", "{prompt_file}",
	), l)

	dir := t.TempDir()
	h, err := a.StartSession(context.Background(), "board-1", "devstral", nil)
	require.NoError(t, err)
	assert.Equal(t, "devstral", h.Model)
	h.RepoPath = dir

	ch, err := a.Send(context.Background(), h, "Say PING")
	require.NoError(t, err)
	events := collectEvents(t, ch, 5*time.Second)

	assert.Equal(t, dir, l.spec.Dir, "the turn runs in the handle repo path")
	assert.Equal(t, []string{"--auto-approve", "--workdir", dir, "--prompt-file", promptPath}, l.spec.Args)
	assert.Equal(t, "Say PING", promptBody, "the prompt is written to the temp file")

	var reply strings.Builder
	for _, ev := range events {
		if ev.Kind == EventKindText {
			reply.WriteString(ev.Reply)
		}
		assert.NotEqual(t, EventKindError, ev.Kind, "a clean exit reports no error")
	}
	assert.Equal(t, "hello\nworld\n", reply.String())

	last := events[len(events)-1]
	assert.Equal(t, EventKindActivity, last.Kind, "the turn closes with an activity event")
	assert.Equal(t, "finish", last.Status)
	_, statErr := os.Stat(promptPath)
	assert.True(t, os.IsNotExist(statErr), "the temp prompt file is deleted after the turn")
}

func TestExecAdapterSendModelAndThinkingDroppedWhenEmpty(t *testing.T) {
	l := newFakeExecLauncher()
	l.stdout = "ok\n"
	a := newExecTestAdapter(execTestConfig(
		"vibe", "--model", "{model}", "--thinking", "{thinking}", "--prompt", "{prompt}",
	), l)
	h, err := a.StartSession(context.Background(), "board-1", "", nil)
	require.NoError(t, err)

	ch, err := a.Send(context.Background(), h, "hello")
	require.NoError(t, err)
	collectEvents(t, ch, 5*time.Second)
	assert.Equal(t, []string{"--model", "devstral", "--prompt", "hello"}, l.spec.Args,
		"an empty thinking level drops --thinking and its value")

	l2 := newFakeExecLauncher()
	l2.stdout = "ok\n"
	cfg := execTestConfig("vibe", "--model", "{model}", "--prompt", "{prompt}")
	cfg.DefaultModel = ""
	a2 := newExecTestAdapter(cfg, l2)
	h2, err := a2.StartSession(context.Background(), "board-1", "", nil)
	require.NoError(t, err)
	ch, err = a2.Send(context.Background(), h2, "hello")
	require.NoError(t, err)
	collectEvents(t, ch, 5*time.Second)
	assert.Equal(t, []string{"--prompt", "hello"}, l2.spec.Args,
		"an empty model drops --model and its value")
}

func TestExecAdapterSendJSONLLine(t *testing.T) {
	l := newFakeExecLauncher()
	l.stdout = strings.Join([]string{
		execSampleUserLine,
		execSampleAssistantLine,
		"not json at all",
		`{"type":"result","usage":{"input_tokens":11,"output_tokens":4}}`,
	}, "\n") + "\n"
	cfg := execTestConfig("vibe", "--prompt", "{prompt}")
	cfg.Output = "jsonl"
	cfg.PromptMode = "arg"
	a := newExecTestAdapter(cfg, l)

	h, err := a.StartSession(context.Background(), "board-1", "devstral", nil)
	require.NoError(t, err)
	ch, err := a.Send(context.Background(), h, "PING")
	require.NoError(t, err)
	events := collectEvents(t, ch, 5*time.Second)

	var texts []string
	for _, ev := range events {
		if ev.Kind == EventKindText {
			texts = append(texts, ev.Reply)
		}
	}
	require.Equal(t, []string{"PONG"}, texts, "only the assistant message becomes a reply")

	last := events[len(events)-1]
	assert.Equal(t, EventKindActivity, last.Kind)
	assert.Equal(t, 11, last.TokensIn, "usage lines feed the closing event")
	assert.Equal(t, 4, last.TokensOut)
}

func TestExecAdapterSendStdinMode(t *testing.T) {
	l := newFakeExecLauncher()
	l.stdout = "ok\n"
	cfg := execTestConfig("vibe", "--output", "streaming")
	cfg.PromptMode = "stdin"
	a := newExecTestAdapter(cfg, l)

	h, err := a.StartSession(context.Background(), "board-1", "devstral", nil)
	require.NoError(t, err)
	ch, err := a.Send(context.Background(), h, "from stdin")
	require.NoError(t, err)
	collectEvents(t, ch, 5*time.Second)
	assert.Equal(t, "from stdin", l.spec.Stdin)
}

func TestExecAdapterSendNonZeroExitReportsStderrTail(t *testing.T) {
	l := newFakeExecLauncher()
	l.waitErr = errors.New("exit status 3")
	l.stderr = strings.Join(execTestStderrLines(25), "\n")
	a := newExecTestAdapter(execTestConfig("vibe", "--prompt", "{prompt}"), l)

	h, err := a.StartSession(context.Background(), "board-1", "devstral", nil)
	require.NoError(t, err)
	ch, err := a.Send(context.Background(), h, "boom")
	require.NoError(t, err)
	events := collectEvents(t, ch, 5*time.Second)

	require.NotEmpty(t, events)
	last := events[len(events)-1]
	assert.Equal(t, EventKindError, last.Kind)
	assert.Contains(t, last.Detail, "err-line-25", "the stderr tail is reported")
	assert.NotContains(t, last.Detail, "err-line-01", "only the tail is kept")
}

func TestExecAdapterSendCancelKillsProcess(t *testing.T) {
	l := newFakeExecLauncher()
	l.block = true
	a := newExecTestAdapter(execTestConfig("vibe", "--prompt", "{prompt}"), l)

	h, err := a.StartSession(context.Background(), "board-1", "devstral", nil)
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	ch, err := a.Send(ctx, h, "long turn")
	require.NoError(t, err)
	require.Eventually(t, func() bool {
		a.mu.Lock()
		defer a.mu.Unlock()
		return a.active[h.ID] != nil
	}, 2*time.Second, 5*time.Millisecond)

	cancel()
	events := collectEvents(t, ch, 5*time.Second)
	assert.Empty(t, events, "a cancelled turn emits no events")
	select {
	case <-l.killed:
	default:
		t.Fatal("cancelling the turn must kill the process")
	}
}

func TestExecAdapterCancelAndInterrupt(t *testing.T) {
	a := newExecTestAdapter(execTestConfig("vibe", "{prompt}"), newFakeExecLauncher())
	h, err := a.StartSession(context.Background(), "board-1", "devstral", nil)
	require.NoError(t, err)

	require.NoError(t, a.Interrupt(h), "interrupting an idle session is a no-op")
	require.NoError(t, a.Cancel(h))
	require.Error(t, a.Cancel(h), "double cancel fails")

	_, err = a.Send(context.Background(), h, "again")
	require.Error(t, err, "a cancelled session refuses new turns")
	assert.Contains(t, err.Error(), "cancelled")

	unknown := SessionHandle{ID: "exec-unknown"}
	require.Error(t, a.Cancel(unknown))
	require.Error(t, a.Interrupt(unknown))
}

func TestExecAdapterSendRejectsEmptyMessageAndUnknownSession(t *testing.T) {
	a := newExecTestAdapter(execTestConfig("vibe", "{prompt}"), newFakeExecLauncher())
	_, err := a.Send(context.Background(), SessionHandle{ID: "exec-1"}, "   ")
	require.Error(t, err)
}

func TestSubstituteExecArgs(t *testing.T) {
	vals := execTurnValues{Prompt: "do it", Model: "m1", WorkDir: "/repo", Thinking: "high", PromptFile: "/tmp/p.md"}
	assert.Equal(t, []string{
		"agent", "--prompt", "do it", "--model", "m1", "--thinking", "high", "--dir", "/repo", "--file", "/tmp/p.md",
	}, substituteExecArgs([]string{
		"agent", "--prompt", "{prompt}", "--model", "{model}", "--thinking", "{thinking}",
		"--dir", "{workdir}", "--file", "{prompt_file}",
	}, vals))

	// Empty model/thinking/prompt_file: the element and a directly preceding flag go.
	assert.Equal(t, []string{"agent", "--prompt", "do it"}, substituteExecArgs(
		[]string{
			"agent", "--prompt", "{prompt}", "--model", "{model}", "--thinking", "{thinking}",
			"--file", "{prompt_file}",
		},
		execTurnValues{Prompt: "do it"},
	))

	// An inline flag form is dropped alone; a non-flag predecessor stays.
	assert.Equal(t, []string{"agent", "run"}, substituteExecArgs(
		[]string{"agent", "run", "--model={model}"},
		execTurnValues{},
	))

	// No shell: an element with spaces stays a single argv entry.
	assert.Equal(t, []string{"agent", "--prompt", "a b c"}, substituteExecArgs(
		[]string{"agent", "--prompt", "{prompt}"},
		execTurnValues{Prompt: "a b c"},
	))
}

func TestBuildExecTurnPlanValidation(t *testing.T) {
	_, err := buildExecTurnPlan(ProviderInstanceConfig{Driver: "exec"}, execTurnValues{Prompt: "x"})
	require.Error(t, err, "an empty command template is rejected")

	_, err = buildExecTurnPlan(ProviderInstanceConfig{
		Driver: "exec", Command: []string{"vibe", "--auto-approve"},
	}, execTurnValues{Prompt: "x"})
	require.Error(t, err, "a template that never delivers the prompt is rejected")

	_, err = buildExecTurnPlan(ProviderInstanceConfig{
		Driver: "exec", Command: []string{"vibe", "{prompt}"}, PromptMode: "gopher",
	}, execTurnValues{Prompt: "x"})
	require.Error(t, err)

	_, err = buildExecTurnPlan(ProviderInstanceConfig{
		Driver: "exec", Command: []string{"vibe", "{prompt}"}, Output: "yaml",
	}, execTurnValues{Prompt: "x"})
	require.Error(t, err)
}

// execTestStderrLines builds n numbered stderr lines.
func execTestStderrLines(n int) []string {
	out := make([]string, 0, n)
	for i := 1; i <= n; i++ {
		out = append(out, fmt.Sprintf("err-line-%02d", i))
	}
	return out
}
