package scheduler

import (
	"context"
	"path/filepath"
	"strings"
	"sync"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
)

// Queue event kinds emitted via the callback.
const (
	QueueEventQueued       = "queued"
	QueueEventRunning      = "running"
	QueueEventLog          = "log"
	QueueEventDiff         = "diff"
	QueueEventStream       = "stream"
	QueueEventProgress     = "progress"
	QueueEventDone         = "done"
	QueueEventFailed       = "failed"
	QueueEventCancelled    = "cancelled"
	QueueEventIssueClaimed = "issue_claimed"
	QueueEventIssueClosed  = "issue_closed"
	QueueEventBoardState   = "board_state"
)

// BoardQueueState reports live coordinator pause/active counts for one board.
type BoardQueueState struct {
	BoardID      string `json:"board_id"`
	Paused       bool   `json:"paused"`
	Running      bool   `json:"running"`
	RunningCount int    `json:"running_count"`
	QueuedCount  int    `json:"queued_count"`
}

// QueueEvent is one status/log/diff/stream update for a Tracker queue job.
type QueueEvent struct {
	SubagentModels   map[string]string     `json:"subagent_models,omitempty"`
	StreamEvent      *canvasacp.PatchEvent `json:"stream_event,omitempty"`
	Event            string                `json:"event"`
	Provider         string                `json:"provider,omitempty"`
	Lane             string                `json:"lane,omitempty"`
	Status           string                `json:"status"`
	JobID            string                `json:"job_id"`
	Message          string                `json:"message,omitempty"`
	RunID            string                `json:"run_id,omitempty"`
	Model            string                `json:"model,omitempty"`
	Agent            string                `json:"agent,omitempty"`
	BoardID          string                `json:"board_id"`
	Kind             string                `json:"kind"`
	RepoPath         string                `json:"repo_path"`
	Phase            string                `json:"phase,omitempty"`
	BlockedByJobID   string                `json:"blocked_by_job_id,omitempty"`
	DependsOnJobIDs  []string              `json:"depends_on_job_ids,omitempty"`
	AllowedSubagents []string              `json:"allowed_subagents,omitempty"`
	Job              canvasstore.QueueJob  `json:"job"`
	Wave             int                   `json:"wave,omitempty"`
	QueueTotal       int                   `json:"queue_total,omitempty"`
	QueueIndex       int                   `json:"queue_index,omitempty"`
	StreamIndex      int                   `json:"stream_index,omitempty"`
	TokensIn         int                   `json:"tokens_in,omitempty"`
	TokensOut        int                   `json:"tokens_out,omitempty"`
	Paused           bool                  `json:"paused,omitempty"`
}

type queueEmitterKey struct{}
type queueTokensKey struct{}

type tokenTracker struct {
	mu  sync.Mutex
	in  int
	out int
}

func (t *tokenTracker) set(in, out int) {
	t.mu.Lock()
	if in > t.in {
		t.in = in
	}
	if out > t.out {
		t.out = out
	}
	t.mu.Unlock()
}

func (t *tokenTracker) snapshot() (int, int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.in, t.out
}

// ReportQueueTokens records cumulative input/output token counts for the
// active queue job attached to ctx.
func ReportQueueTokens(ctx context.Context, tokensIn, tokensOut int) {
	if ctx == nil {
		return
	}
	if tracker, ok := ctx.Value(queueTokensKey{}).(*tokenTracker); ok && tracker != nil {
		tracker.set(tokensIn, tokensOut)
	}
}

// EmitQueueEvent forwards a live stream/progress/diff event to the active
// queue callback attached to ctx (no-op if none).
func EmitQueueEvent(ctx context.Context, ev QueueEvent) {
	if ctx == nil {
		return
	}
	if fn, ok := ctx.Value(queueEmitterKey{}).(func(QueueEvent)); ok && fn != nil {
		fn(ev)
	}
}

// ResolveTitleInput describes metadata used to synthesize a queue job title.
type ResolveTitleInput struct {
	BoardID   string
	RepoPath  string
	ThoughtID string
	IssueID   string
	Kind      string
}

// ResolveQueueJobTitle synthesizes a crisp human-readable title for a queue job
// using its linked issue title, thought title, or repository context.
func ResolveQueueJobTitle(ctx context.Context, in ResolveTitleInput) string {
	iid := strings.TrimSpace(in.IssueID)
	repo := strings.TrimSpace(in.RepoPath)
	if repo == "" && strings.TrimSpace(in.BoardID) != "" {
		if board, err := canvasstore.GetBoard(ctx, in.BoardID); err == nil {
			if proj, err := canvasstore.GetProject(ctx, board.ProjectID); err == nil && proj.RepoPath != nil {
				repo = strings.TrimSpace(*proj.RepoPath)
			}
		}
	}
	if iid != "" && repo != "" {
		if st, err := issuestore.Open(ctx, repo); err == nil {
			iss, gerr := st.Get(ctx, iid)
			closeQuiet(st)
			if gerr == nil && strings.TrimSpace(iss.Title) != "" {
				return strings.TrimSpace(iss.Title)
			}
		}
	}
	if tid := strings.TrimSpace(in.ThoughtID); tid != "" {
		if th, err := canvasstore.GetThought(ctx, tid); err == nil && strings.TrimSpace(th.Title) != "" {
			return strings.TrimSpace(th.Title)
		}
	}
	repoLabel := filepath.Base(repo)
	if repoLabel == "" || repoLabel == "." || repoLabel == string(filepath.Separator) {
		if strings.TrimSpace(in.BoardID) != "" {
			if board, err := canvasstore.GetBoard(ctx, in.BoardID); err == nil && strings.TrimSpace(board.Title) != "" {
				repoLabel = strings.TrimSpace(board.Title)
			}
		}
	}
	return defaultTitleForKind(in.Kind, repoLabel)
}

func defaultTitleForKind(kind, repoLabel string) string {
	suffix := ""
	if repoLabel != "" {
		suffix = " · " + repoLabel
	}
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case canvasstore.QueueKindVerify:
		if suffix != "" {
			return "Verify gates" + suffix
		}
		return "Verify test & build gates"
	case canvasstore.QueueKindDiscuss:
		if suffix != "" {
			return "Discuss" + suffix
		}
		return "Parallel discuss"
	case canvasstore.QueueKindThread:
		if suffix != "" {
			return "Thread" + suffix
		}
		return "Parallel thread"
	case canvasstore.QueueKindImprove:
		return "Improve scan" + suffix
	case canvasstore.QueueKindDropTriage:
		return "Drop triage" + suffix
	default:
		return "Build ready work" + suffix
	}
}

// EnrichQueueJobTitles fills blank Title fields on returned QueueJob records so
// older database entries without a stored title still display clean titles.
func EnrichQueueJobTitles(ctx context.Context, jobs []canvasstore.QueueJob) []canvasstore.QueueJob {
	for i := range jobs {
		if strings.TrimSpace(jobs[i].Title) != "" {
			continue
		}
		jobs[i].Title = ResolveQueueJobTitle(ctx, ResolveTitleInput{
			BoardID:   jobs[i].BoardID,
			RepoPath:  jobs[i].RepoPath,
			ThoughtID: derefStr(jobs[i].ThoughtID),
			IssueID:   derefStr(jobs[i].IssueID),
			Kind:      jobs[i].Kind,
		})
	}
	return jobs
}
