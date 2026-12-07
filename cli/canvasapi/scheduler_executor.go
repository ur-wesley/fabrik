package canvasapi

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ur-wesley/fabrik/cli/homeapi"
	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/exec"
	"github.com/ur-wesley/fabrik/cli/internal/scheduler"
)

func phaseForPatchEvent(ev canvasacp.PatchEvent) string {
	switch ev.Kind {
	case canvasacp.EventKindThinking:
		return "thinking"
	case canvasacp.EventKindToolStart, canvasacp.EventKindToolEnd:
		return "tool"
	case canvasacp.EventKindText:
		return "responding"
	case canvasacp.EventKindError:
		return "error"
	default:
		return "working"
	}
}

func formatPatchLogLine(ev canvasacp.PatchEvent) string {
	switch ev.Kind {
	case canvasacp.EventKindThinking:
		body := strings.TrimSpace(ev.Detail)
		if body == "" {
			body = strings.TrimSpace(ev.Reply)
		}
		if body == "" {
			return ""
		}
		return "thinking: " + body
	case canvasacp.EventKindToolStart, canvasacp.EventKindToolEnd:
		label := strings.TrimSpace(ev.Title)
		if label == "" {
			label = strings.TrimSpace(ev.Tool)
		}
		if label == "" {
			label = "tool"
		}
		if detail := strings.TrimSpace(ev.Detail); detail != "" {
			return fmt.Sprintf("[%s] %s: %s", ev.Kind, label, detail)
		}
		return fmt.Sprintf("[%s] %s", ev.Kind, label)
	case canvasacp.EventKindError:
		detail := strings.TrimSpace(ev.Detail)
		if detail == "" {
			detail = strings.TrimSpace(ev.Title)
		}
		return "error: " + detail
	case canvasacp.EventKindActivity:
		if strings.EqualFold(ev.Status, "cancelled") {
			detail := strings.TrimSpace(ev.Detail)
			if detail == "" {
				detail = strings.TrimSpace(ev.Title)
			}
			if detail != "" {
				return "cancelled: " + detail
			}
		}
		return strings.TrimSpace(ev.Title)
	case canvasacp.EventKindText:
		return ev.Reply
	default:
		if strings.TrimSpace(ev.Reply) != "" {
			return ev.Reply
		}
		return strings.TrimSpace(ev.Title)
	}
}

func synthesizeNewFileDiff(relPath, content string) string {
	slashPath := filepath.ToSlash(strings.TrimPrefix(relPath, "./"))
	var b strings.Builder
	b.WriteString("diff --git a/" + slashPath + " b/" + slashPath + "\nnew file mode 100644\n")
	if strings.IndexByte(content, 0) >= 0 {
		b.WriteString("Binary files /dev/null and b/" + slashPath + " differ\n")
		return b.String()
	}
	b.WriteString("--- /dev/null\n+++ b/" + slashPath + "\n")
	if content == "" {
		return b.String()
	}
	trimmed := strings.TrimSuffix(content, "\n")
	lines := strings.Split(trimmed, "\n")
	if len(lines) == 1 {
		b.WriteString("@@ -0,0 +1 @@\n")
	} else {
		fmt.Fprintf(&b, "@@ -0,0 +1,%d @@\n", len(lines))
	}
	for _, line := range lines {
		b.WriteByte('+')
		b.WriteString(strings.TrimSuffix(line, "\r"))
		b.WriteByte('\n')
	}
	if !strings.HasSuffix(content, "\n") {
		b.WriteString("\\ No newline at end of file\n")
	}
	return b.String()
}

func captureRepoDiff(ctx context.Context, repoPath string) string {
	repo := strings.TrimSpace(repoPath)
	if repo == "" {
		return ""
	}
	if _, err := os.Stat(filepath.Join(repo, ".git")); err != nil {
		return ""
	}
	dctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	runner := exec.OSRunner{}
	tracked, err := runner.RunIn(dctx, repo, "git", "diff", "--no-color", "HEAD")
	if err != nil {
		if fallback, ferr := runner.RunIn(dctx, repo, "git", "diff", "--no-color"); ferr == nil {
			tracked = fallback
		}
	}
	untrackedOut, uerr := runner.RunIn(dctx, repo, "git", "ls-files", "--others", "--exclude-standard")
	if uerr != nil || strings.TrimSpace(untrackedOut) == "" {
		return tracked
	}
	var b strings.Builder
	b.WriteString(tracked)
	const maxUntrackedFiles, maxUntrackedBytes = 40, 256 * 1024
	count := 0
	for _, rawRel := range strings.Split(untrackedOut, "\n") {
		rel := strings.TrimSpace(rawRel)
		if rel == "" || count >= maxUntrackedFiles {
			continue
		}
		abs := filepath.Join(repo, filepath.FromSlash(rel))
		info, serr := os.Stat(abs)
		if serr != nil || info.IsDir() || info.Size() > maxUntrackedBytes {
			continue
		}
		//nolint:gosec // G304: rel comes from `git ls-files` in the job repo, size-capped above.
		data, rerr := os.ReadFile(abs)
		if rerr != nil {
			continue
		}
		if b.Len() > 0 && !strings.HasSuffix(b.String(), "\n") {
			b.WriteByte('\n')
		}
		b.WriteString(synthesizeNewFileDiff(rel, string(data)))
		count++
	}
	return b.String()
}

type jobTokenCounter struct {
	basePromptTokens   int
	stepIn, stepOut    int
	summaryIn          int
	summaryOut         int
	extraInChars       int
	outChars           int
	lastCommittedTotal int
}

func (tc *jobTokenCounter) observe(ev canvasacp.PatchEvent) (int, int) {
	if ev.Kind == canvasacp.EventKindActivity && ev.Status == "finish" {
		tc.stepIn += ev.TokensIn
		tc.stepOut += ev.TokensOut
	} else {
		tc.summaryIn = max(tc.summaryIn, ev.TokensIn)
		tc.summaryOut = max(tc.summaryOut, ev.TokensOut)
	}
	if ev.Kind == canvasacp.EventKindToolEnd {
		tc.extraInChars += len(ev.Detail)
	} else {
		tc.outChars += len(ev.Reply) + len(ev.Detail)
	}
	return tc.totals()
}

func (tc *jobTokenCounter) totals() (int, int) {
	repIn, repOut := max(tc.stepIn, tc.summaryIn), max(tc.stepOut, tc.summaryOut)
	if repIn > 0 || repOut > 0 {
		if repIn == 0 {
			repIn = tc.basePromptTokens + tc.extraInChars/4
		}
		return repIn, repOut
	}
	return tc.basePromptTokens + tc.extraInChars/4, max(0, (tc.outChars+3)/4)
}

type queueHandleInput struct {
	prov     canvasacp.ACPProvider
	prev     QueueJobPreview
	provider string
	model    string
	job      canvasstore.QueueJob
}

type queueStreamInput struct {
	prov               canvasacp.ACPProvider
	ch                 <-chan canvasacp.PatchEvent
	prev               QueueJobPreview
	provider           string
	model              string
	prompt             string
	handle             canvasacp.SessionHandle
	job                canvasstore.QueueJob
	isParallelReadOnly bool
}

func prepareQueueExecutionHandle(ctx context.Context, in queueHandleInput) (canvasacp.SessionHandle, bool, error) {
	var scope []string
	if in.prev.ThoughtID != "" {
		scope = []string{in.prev.ThoughtID}
	}
	handle, err := in.prov.StartSession(ctx, in.job.BoardID, in.model, scope)
	if err != nil {
		return canvasacp.SessionHandle{}, false, err
	}
	execRepoPath := in.prev.RepoPath
	if wt := strings.TrimSpace(in.job.WorktreePath); wt != "" {
		execRepoPath = wt
	} else if origin := strings.TrimSpace(in.job.OriginSessionID); origin != "" {
		// Dispatched queue jobs run inside the origin thread's worktree when
		// one is bound (E5): the chat thread and its builds share one tree.
		if osess, oerr := canvasstore.GetACPSession(ctx, origin); oerr == nil {
			if wt := strings.TrimSpace(osess.WorktreePath); wt != "" {
				if info, serr := os.Stat(wt); serr == nil && info.IsDir() {
					execRepoPath = wt
				}
			}
		}
	}
	if execRepoPath == "" {
		// Home/Scratch boards have no linked repo: run in the Home scratch folder
		// (matching acp_context.go) instead of the canvas-runtime sandbox dir.
		if dir, derr := homeapi.ScratchDir(); derr == nil {
			execRepoPath = dir
		}
	}
	handle.RepoPath = execRepoPath
	isParallelReadOnly := false
	switch strings.ToLower(strings.TrimSpace(in.job.Kind)) {
	case canvasstore.QueueKindVerify:
		handle.Agent = "queue-verify"
	case canvasstore.QueueKindDiscuss, canvasstore.QueueKindThread:
		handle.Agent = "discuss"
		isParallelReadOnly = true
	default:
		handle.Agent = in.prev.Agent
		if strings.TrimSpace(handle.Agent) == "" {
			handle.Agent = canvasstore.BuildAgentOrchestrator
		}
		handle.AllowedSubagents = append([]string(nil), in.prev.AllowedSubagents...)
		handle.HasAllowedSubagents = true
		handle.FastModel = in.prev.FastSubagentModel
		handle.SubagentModels = canvasstore.CloneSubagentModels(in.prev.SubagentModels)
		handle.MaxRetries = in.prev.MaxRetries
	}
	handle.AccessMode = canvasstore.AccessModeFull
	applyQueueHandleAccess(ctx, &handle, in.provider, isParallelReadOnly)
	// Wave 4: dispatched jobs run under the origin thread's host identity so
	// their `fabrik mcp` subprocesses reach the live host over hostipc with
	// the same scoped token the chat turn itself would carry.
	if origin := strings.TrimSpace(in.job.OriginSessionID); origin != "" {
		handle.HostSessionID = origin
		handle.HostBoardID = strings.TrimSpace(in.job.BoardID)
		handle.HostTurnID = strings.TrimSpace(in.job.OriginTurnID)
		handle.HostToken = mintHostToken(origin, in.job.BoardID)
	}
	if in.prev.ThoughtID != "" {
		handle.ScopeContext = buildScopedContext(ctx, in.job.BoardID, scope)
	}
	return handle, isParallelReadOnly, nil
}

// applyQueueHandleAccess resolves access mode and thinking level from canvas config.
func applyQueueHandleAccess(
	ctx context.Context,
	handle *canvasacp.SessionHandle,
	provider string,
	isParallelReadOnly bool,
) {
	cfg, cfgErr := canvasstore.GetCanvasConfig(ctx)
	if cfgErr != nil {
		return
	}
	if !isParallelReadOnly && strings.TrimSpace(cfg.ACP.DefaultAccessMode) != "" {
		handle.AccessMode = strings.TrimSpace(cfg.ACP.DefaultAccessMode)
	}
	pc, ok := cfg.ACP.Providers[provider]
	if !ok {
		return
	}
	if pc.ThinkingEnabled {
		handle.ThinkingLevel = strings.TrimSpace(pc.ThinkingLevel)
		return
	}
	handle.ThinkingLevel = canvasstore.ThinkingOff
}

func executeQueueJob(ctx context.Context, job canvasstore.QueueJob) (string, string, error) {
	provider, model := resolveQueueProviderAndModel(ctx, job.Provider, job.Model)
	prev, prompt := buildQueueJobContext(ctx, job, provider, model)
	prov, err := providerFor(ctx, provider, model)
	if err != nil {
		return "", "", err
	}
	handle, isParallelReadOnly, err := prepareQueueExecutionHandle(ctx, queueHandleInput{
		prov: prov, job: job, prev: prev, provider: provider, model: model,
	})
	if err != nil {
		return "", "", err
	}
	scheduler.RegisterActiveHandle(job.ID, provider, handle.ProviderSessionID)
	defer scheduler.UnregisterActiveHandle(job.ID)
	// Persist provider session id for resume/steer.
	_, _ = canvasstore.UpdateQueueJob(ctx, job.ID, canvasstore.QueueJobUpdate{ProviderSessionID: handle.ProviderSessionID, HasProviderSessionID: true})
	defer func() {
		//nolint:errcheck,gosec // best-effort session map cleanup after headless queue job finishes
		prov.Cancel(handle)
		if wt := strings.TrimSpace(job.WorktreePath); wt != "" {
			defaultACPRegistry.releaseWorkDir(wt)
		}
	}()
	ch, err := prov.Send(ctx, handle, prompt)
	if err != nil {
		return "", "", err
	}
	return streamAndCheckpointQueueJob(ctx, queueStreamInput{
		prov: prov, handle: handle, job: job, prev: prev,
		provider: provider, model: model, prompt: prompt,
		isParallelReadOnly: isParallelReadOnly, ch: ch,
	})
}

// noteStreamError folds the first error event into the stream error.
func noteStreamError(streamErr error, ev canvasacp.PatchEvent) error {
	if ev.Kind != canvasacp.EventKindError || streamErr != nil {
		return streamErr
	}
	detail := strings.TrimSpace(ev.Detail)
	if detail == "" {
		detail = strings.TrimSpace(ev.Title)
	}
	if detail == "" {
		detail = "build agent failed"
	}
	return fmt.Errorf("%s", detail)
}

// emitStreamQueueEvent emits one running stream event, returning the next index.
func emitStreamQueueEvent(
	ctx context.Context,
	in queueStreamInput,
	ev canvasacp.PatchEvent,
	streamIdx, tokIn, tokOut int,
) int {
	scheduler.EmitQueueEvent(ctx, scheduler.QueueEvent{
		JobID: in.job.ID, BoardID: in.job.BoardID, RepoPath: in.prev.RepoPath, Kind: in.job.Kind,
		Status: canvasstore.QueueStatusRunning, Event: SchedulerEventStream, Provider: in.provider, Model: in.model,
		Phase: phaseForPatchEvent(ev), StreamEvent: &ev, StreamIndex: streamIdx,
		TokensIn: tokIn, TokensOut: tokOut, Job: in.job,
	})
	return streamIdx + 1
}

func streamAndCheckpointQueueJob(ctx context.Context, in queueStreamInput) (string, string, error) {
	var logBuf strings.Builder
	var lastDiff string
	var lastDiffAt time.Time
	var streamErr error
	streamIdx := 0
	tc := &jobTokenCounter{basePromptTokens: max(1, (len(in.prompt)+3)/4)}
	lastCheckpointAt := time.Now()
	const queueCheckpointInterval = 2 * time.Second

	persistCheckpoint := func(force bool) {
		if !force && time.Since(lastCheckpointAt) < queueCheckpointInterval {
			return
		}
		tokIn, tokOut := tc.totals()
		lastCheckpointAt = time.Now()
		ckCtx := ctx
		if ctx.Err() != nil {
			var cancel context.CancelFunc
			ckCtx, cancel = context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
			defer cancel()
		}
		//nolint:errcheck,gosec // best-effort: progress persistence; the final checkpoint below carries completion.
		canvasstore.CheckpointQueueJob(ckCtx, in.job.ID, canvasstore.CheckpointInput{
			LogText: strings.TrimSpace(logBuf.String()), DiffText: lastDiff, TokensIn: tokIn, TokensOut: tokOut,
		})
	}

	//nolint:errcheck // optional interface: nil interactive simply skips headless control replies.
	interactive, _ := in.prov.(canvasacp.InteractiveProvider)
	for ev := range in.ch {
		if ctx.Err() != nil {
			break
		}
		if handled, qerr := handleHeadlessQueueControlEvent(ctx, interactive, in.handle, ev, in.job); handled {
			if qerr != nil && streamErr == nil {
				streamErr = qerr
			}
			continue
		}
		tokIn, tokOut := tc.observe(ev)
		scheduler.ReportQueueTokens(ctx, tokIn, tokOut)
		if (tokIn+tokOut)-tc.lastCommittedTotal >= 250 {
			tc.lastCommittedTotal = tokIn + tokOut
			persistCheckpoint(true)
		} else if ev.Kind == canvasacp.EventKindText || ev.Kind == canvasacp.EventKindToolEnd {
			persistCheckpoint(false)
		}

		streamIdx = emitStreamQueueEvent(ctx, in, ev, streamIdx, tokIn, tokOut)

		appendPatchLog(&logBuf, ev)
		streamErr = noteStreamError(streamErr, ev)
		if !in.isParallelReadOnly && ev.Kind == canvasacp.EventKindToolEnd && time.Since(lastDiffAt) >= 500*time.Millisecond {
			lastDiffAt = time.Now()
			if diff := captureRepoDiff(ctx, in.handle.RepoPath); diff != lastDiff {
				lastDiff = diff
				scheduler.EmitQueueEvent(ctx, scheduler.QueueEvent{
					JobID: in.job.ID, BoardID: in.job.BoardID, RepoPath: in.handle.RepoPath, Kind: in.job.Kind, Lane: in.job.Lane,
					Status: canvasstore.QueueStatusRunning, Event: SchedulerEventDiff, Message: diff,
					Provider: in.provider, Model: in.model, Job: in.job,
				})
				persistCheckpoint(true)
			}
		}
	}

	persistCheckpoint(true)
	if ctx.Err() != nil {
		return strings.TrimSpace(logBuf.String()), lastDiff, ctx.Err()
	}
	if !in.isParallelReadOnly {
		if diff := captureRepoDiff(ctx, in.handle.RepoPath); diff != "" {
			lastDiff = diff
		}
	}
	tokIn, tokOut := tc.totals()
	// Persist cache/cost attribution alongside final totals.
	_, _ = canvasstore.UpdateQueueJob(ctx, in.job.ID, canvasstore.QueueJobUpdate{
		HasTokens: true, TokensIn: tokIn, TokensOut: tokOut,
	})
	return strings.TrimSpace(logBuf.String()), lastDiff, streamErr
}

func handleHeadlessQueueControlEvent(
	ctx context.Context,
	interactive canvasacp.InteractiveProvider,
	handle canvasacp.SessionHandle,
	ev canvasacp.PatchEvent,
	job canvasstore.QueueJob,
) (bool, error) {
	if ev.Kind == canvasacp.EventKindPermission && interactive != nil && ev.Permission != nil {
		if permID := strings.TrimSpace(ev.Permission.ID); permID != "" {
			// Forwarded prompt reactor (E13): jobs with an origin session ask
			// the parent chat thread instead of auto-approving headless.
			if origin := strings.TrimSpace(job.OriginSessionID); origin != "" && defaultPromptBridge != nil {
				reply, ferr := defaultPromptBridge.ForwardPermission(ctx, ForwardedPromptRequest{
					BoardID: job.BoardID, OriginSessionID: origin,
					SourceKind: "job", SourceID: job.ID,
					RequestID: permID, Permission: ev.Permission,
				})
				if ferr != nil {
					return true, ferr
				}
				decision := strings.TrimSpace(reply.Decision)
				if decision == "" {
					decision = "once"
				}
				//nolint:errcheck,gosec // best-effort forwarded reply; failures surface via job error.
				interactive.ReplyPermission(ctx, handle, permID, decision, reply.Message)
				return true, nil
			}
			decision := "once"
			if handle.AccessMode == canvasstore.AccessModeFull {
				decision = "always"
			}
			//nolint:errcheck,gosec // best-effort headless auto-reply; failures stall the turn (timeout handles it).
			interactive.ReplyPermission(ctx, handle, permID, decision, "")
		}
		return true, nil
	}
	if ev.Kind == canvasacp.EventKindQuestion && interactive != nil && ev.Question != nil {
		if qid := strings.TrimSpace(ev.Question.ID); qid != "" {
			// Forwarded prompt reactor (E13): deliver the parent thread's
			// answer instead of failing the job.
			if origin := strings.TrimSpace(job.OriginSessionID); origin != "" && defaultPromptBridge != nil {
				answer, ferr := defaultPromptBridge.ForwardQuestion(ctx, ForwardedPromptRequest{
					BoardID: job.BoardID, OriginSessionID: origin,
					SourceKind: "job", SourceID: job.ID,
					RequestID: qid, Question: ev.Question,
				})
				if ferr != nil {
					return true, ferr
				}
				//nolint:errcheck,gosec // best-effort forwarded reply; failures surface via job error.
				interactive.ReplyQuestion(ctx, handle, qid, answer)
				return true, nil
			}
			//nolint:errcheck,gosec // best-effort: rejection best tries; the returned error below aborts the job regardless.
			interactive.RejectQuestion(ctx, handle, qid)
		}
		return true, fmt.Errorf("interactive question not supported in headless queue")
	}
	if ev.Kind == canvasacp.EventKindActivity && strings.EqualFold(ev.Status, "cancelled") {
		detail := strings.TrimSpace(ev.Detail)
		if detail == "" {
			detail = "agent run cancelled or timed out"
		}
		return true, fmt.Errorf("%s", detail)
	}
	return false, nil
}

func appendPatchLog(logBuf *strings.Builder, ev canvasacp.PatchEvent) {
	line := formatPatchLogLine(ev)
	if line == "" {
		return
	}
	if ev.Kind == canvasacp.EventKindText {
		logBuf.WriteString(line)
		return
	}
	if logBuf.Len() > 0 && !strings.HasSuffix(logBuf.String(), "\n") {
		logBuf.WriteByte('\n')
	}
	logBuf.WriteString(line)
	logBuf.WriteByte('\n')
}
