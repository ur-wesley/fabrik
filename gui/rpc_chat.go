package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/gui/internal/desktop"
	"github.com/ur-wesley/fabrik/gui/internal/events"
	"github.com/ur-wesley/fabrik/gui/internal/providerauth"
)

// CanvasChatSessionCreatedEvent announces a new chat session, so every window's chat list can show it, including
// windows that did not start it.
type CanvasChatSessionCreatedEvent struct {
	SessionID string `json:"session_id"`
	BoardID   string `json:"board_id,omitempty"`
	RepoPath  string `json:"repo_path,omitempty"`
	Title     string `json:"title,omitempty"`
	Provider  string `json:"provider"`
}

// ActiveChatSession is a chat with an in-flight turn. A window adopts these to show live chats it did not start.
type ActiveChatSession struct {
	SessionID string    `json:"session_id"`
	BoardID   string    `json:"board_id"`
	RepoPath  string    `json:"repo_path"`
	Title     string    `json:"title"`
	Provider  string    `json:"provider"`
	StartedAt time.Time `json:"started_at"`
}

// CanvasChatPatchEvent is one streamed step of an in-flight chat send.
type CanvasChatPatchEvent struct {
	SessionID string           `json:"session_id"`
	TurnID    string           `json:"turn_id"`
	BoardID   string           `json:"board_id,omitempty"`
	RepoPath  string           `json:"repo_path,omitempty"`
	Title     string           `json:"title,omitempty"`
	Event     CanvasPatchEvent `json:"event"`
	Index     int              `json:"index"`
}

// CanvasChatDoneEvent marks a completed streamed send.
type CanvasChatDoneEvent struct {
	SessionID string   `json:"session_id"`
	TurnID    string   `json:"turn_id"`
	BoardID   string   `json:"board_id,omitempty"`
	RepoPath  string   `json:"repo_path,omitempty"`
	Title     string   `json:"title,omitempty"`
	Replies   []string `json:"replies"`
}

// CanvasChatErrorEvent marks a failed streamed send.
type CanvasChatErrorEvent struct {
	SessionID string `json:"session_id"`
	TurnID    string `json:"turn_id"`
	BoardID   string `json:"board_id,omitempty"`
	RepoPath  string `json:"repo_path,omitempty"`
	Title     string `json:"title,omitempty"`
	Error     string `json:"error"`
	// Rejected is set for an error before any patch of the send: the send never started a turn that a window could be
	// following. Such an error must not end the running turn in any window.
	Rejected bool `json:"rejected"`
}

// CanvasChatBoardChangedEvent marks a board refresh hint during streamed chat.
type CanvasChatBoardChangedEvent struct {
	SessionID string           `json:"session_id"`
	Event     CanvasPatchEvent `json:"event"`
}

// CanvasChatArtifactsChangedEvent announces new or revised chat artifacts,
// so artifact lists can refresh live without waiting for the turn to end.
type CanvasChatArtifactsChangedEvent struct {
	SessionID string `json:"session_id"`
}

// CanvasChatHistoryChangedEvent announces a history rewrite (rewind, file
// restore, provider switch), so sidebars and remote viewers refresh the
// transcript instead of showing the cut turns.
type CanvasChatHistoryChangedEvent struct {
	SessionID string `json:"session_id"`
	BoardID   string `json:"board_id,omitempty"`
	Reason    string `json:"reason"`
}

// ChatService exposes ACP provider discovery, model listing, and Canvas chat turns over Wails RPC.
type ChatService struct {
	ctx  context.Context
	emit events.Emitter
	auth *providerauth.Manager

	// queueMu guards queueLocks, the per-session drain mutexes that keep one session's queue drains from overlapping.
	queueMu    sync.Mutex
	queueLocks map[string]*sync.Mutex
	// drainWG counts the background drains in flight, so a host shutdown or a test can wait for them to finish before
	// tearing down the canvas store they read.
	drainWG sync.WaitGroup
}

func (s *ChatService) bgCtx() context.Context {
	if s != nil && s.ctx != nil {
		return s.ctx
	}
	return context.Background()
}

func (s *ChatService) ACPDiscovery() ([]CanvasACPDiscovery, error) {
	return nonNilSlice(canvasapi.DiscoverACP()), nil
}

func (s *ChatService) ACPUsage(force, includeQuota bool) (*CanvasProviderUsageReport, error) {
	out, err := canvasapi.GetACPProviderUsage(force, includeQuota)
	if err != nil {
		return nil, err
	}
	if out.Providers == nil {
		out.Providers = []CanvasProviderUsage{}
	}
	return &out, nil
}

// QuotaHistory returns persisted quota snapshots for providerID ("" = all) within the last sinceHours.
func (s *ChatService) QuotaHistory(providerID string, sinceHours int) ([]canvasapi.CanvasQuotaSnapshot, error) {
	return sliceResult(canvasapi.GetQuotaHistory(s.bgCtx(), providerID, sinceHours))
}

// UsageInsights returns token usage time-series for the last rangeHours (24, 168, 720 or 2160).
func (s *ChatService) UsageInsights(rangeHours int) (canvasapi.UsageInsights, error) {
	return canvasapi.GetUsageInsights(s.bgCtx(), rangeHours)
}

// UsageAndErrorAnalytics returns attribution analytics (Usage | Errors tabs).
func (s *ChatService) UsageAndErrorAnalytics(repo string, days int, attribution, squadID string) (canvasapi.UsageAndErrorAnalytics, error) {
	d := days
	if d <= 0 {
		d = 30
	}
	return canvasapi.QueryUsageAndErrorAnalytics(s.bgCtx(), canvasapi.UsageAnalyticsFilter{
		Days: d, RepoPath: repo, Attribution: attribution, SquadID: squadID,
	})
}

func (s *ChatService) CheckProviderVersions(force bool) ([]CanvasProviderVersion, error) {
	return sliceResult(canvasapi.CheckProviderVersions(force))
}

func (s *ChatService) InstallOrUpdateProvider(provider string) (*CanvasProviderActionResult, error) {
	return derefResult(canvasapi.InstallOrUpdateProvider(provider))
}

func (s *ChatService) UpdateAllProviders() ([]CanvasProviderActionResult, error) {
	return sliceResult(canvasapi.UpdateAllProviders())
}

func (s *ChatService) CheckProviderAuth(force bool) ([]CanvasProviderAuthStatus, error) {
	return sliceResult(canvasapi.CheckProviderAuth(s.bgCtx(), force))
}

func (s *ChatService) LogoutProvider(provider, target string) (*CanvasProviderAuthActionResult, error) {
	return derefResult(canvasapi.LogoutProvider(s.bgCtx(), provider, target))
}

func (s *ChatService) StartProviderAuthSession(provider, mode string, cols, rows int) (*ProviderAuthSessionInfo, error) {
	if s.auth == nil {
		return nil, errors.New("fabrik: provider auth sessions are not available")
	}
	return s.auth.Start(s.bgCtx(), provider, mode, cols, rows)
}

func (s *ChatService) WriteProviderAuthSession(sessionID, data string) error {
	if s.auth == nil {
		return errors.New("fabrik: provider auth sessions are not available")
	}
	return s.auth.Write(sessionID, data)
}

func (s *ChatService) ResizeProviderAuthSession(sessionID string, cols, rows int) error {
	if s.auth == nil {
		return errors.New("fabrik: provider auth sessions are not available")
	}
	return s.auth.Resize(sessionID, cols, rows)
}

func (s *ChatService) CloseProviderAuthSession(sessionID string) error {
	if s.auth == nil {
		return errors.New("fabrik: provider auth sessions are not available")
	}
	return s.auth.Close(sessionID)
}

func (s *ChatService) ListModels(provider string) ([]CanvasModel, error) {
	return sliceResult(canvasapi.ListModels(s.bgCtx(), provider))
}

func (s *ChatService) Start(boardID, provider, model, scopeJSON string) (*CanvasACPSession, error) {
	return s.announceSession(derefResult(canvasapi.StartChat(boardID, provider, model, scopeJSON)))
}

func (s *ChatService) StartWithOptions(
	boardID, provider, model, scopeJSON, agent, thinkingLevel, accessMode string,
) (*CanvasACPSession, error) {
	return s.announceSession(derefResult(canvasapi.StartChatWithOptions(boardID, provider, model, scopeJSON, canvasapi.StartChatOptions{
		Agent:         agent,
		ThinkingLevel: thinkingLevel,
		AccessMode:    accessMode,
	})))
}

func (s *ChatService) StartWithToolsOptions(
	boardID, provider, model, scopeJSON, agent, thinkingLevel, accessMode, toolsConfigJSON string,
) (*CanvasACPSession, error) {
	return s.announceSession(derefResult(canvasapi.StartChatWithOptions(boardID, provider, model, scopeJSON, canvasapi.StartChatOptions{
		Agent:           agent,
		ThinkingLevel:   thinkingLevel,
		AccessMode:      accessMode,
		ToolsConfigJSON: toolsConfigJSON,
	})))
}

// announceSession emits canvas-chat-session-created for a session a Start variant just created. A failed start
// emits nothing.
func (s *ChatService) announceSession(sess *CanvasACPSession, err error) (*CanvasACPSession, error) {
	if err != nil || sess == nil || s.emit == nil {
		return sess, err
	}
	boardID, repoPath, title := resolveChatSessionContext(sess.ID)
	s.emit.Emit(CanvasEventChatSessionCreated, CanvasChatSessionCreatedEvent{
		SessionID: sess.ID,
		BoardID:   boardID,
		RepoPath:  repoPath,
		Title:     title,
		Provider:  sess.Provider,
	})
	return sess, nil
}

// ListActiveSessions returns the chats with an in-flight turn, oldest turn first. It lets a window adopt a chat
// that another window started and show its live activity.
func (s *ChatService) ListActiveSessions() ([]ActiveChatSession, error) {
	starts := canvasapi.ActiveChatTurnStarts()
	out := make([]ActiveChatSession, 0, len(starts))
	for sid, started := range starts {
		sess, err := canvasapi.GetACPSession(sid)
		if err != nil {
			// Debug trace: the session may have been closed mid-turn. It is left out of the list.
			log.Printf("debug: chat: active session %s dropped from ListActiveSessions: %v", sid, err)
			continue
		}
		boardID, repoPath, title := resolveChatSessionContext(sid)
		out = append(out, ActiveChatSession{
			SessionID: sid,
			BoardID:   boardID,
			RepoPath:  repoPath,
			Title:     title,
			Provider:  sess.Provider,
			StartedAt: started,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].StartedAt.Equal(out[j].StartedAt) {
			return out[i].StartedAt.Before(out[j].StartedAt)
		}
		return out[i].SessionID < out[j].SessionID
	})
	return out, nil
}

func (s *ChatService) GetSessionTools(sessionID, repoPath string) (*canvasapi.ChatSessionToolsState, error) {
	return derefResult(canvasapi.ChatSessionToolCatalog(sessionID, repoPath))
}

// RecheckSessionMCP evicts cached MCP probes for serverName (all when empty) and re-probes session tools.
func (s *ChatService) RecheckSessionMCP(sessionID, repoPath, serverName string) (*canvasapi.ChatSessionToolsState, error) {
	return derefResult(canvasapi.RecheckChatSessionMCP(sessionID, repoPath, serverName))
}

func (s *ChatService) SetSessionTools(sessionID, repoPath, toolsConfigJSON string) (*CanvasACPSession, error) {
	return derefResult(canvasapi.SetChatTools(sessionID, repoPath, toolsConfigJSON))
}

func (s *ChatService) Warmup(boardID, provider string) {
	canvasapi.WarmupChat(boardID, provider)
}

// streamChatWithGitAccess is the per-turn entry point, with a test seam so the
// Git-write ceiling handed to canvasapi can be asserted without a provider.
//
//nolint:gochecknoglobals // test seam for the Git-write ceiling.
var streamChatWithGitAccess = canvasapi.StreamChatWithGitAccess

// Send starts a turn synchronously without streaming patches. Git writes the
// agent requests are capped by the caller's remote CapGitWrite; a local desktop
// caller keeps full local Git write ability.
func (s *ChatService) Send(ctx context.Context, sessionID, message string) (*CanvasChatSend, error) {
	out, err := streamChatWithGitAccess(sessionID, message, "", nil, allowAgentGitWrite(ctx))
	if err != nil {
		return nil, err
	}
	out.Events = nonNilSlice(out.Events)
	out.Replies = nonNilSlice(out.Replies)
	return &out, nil
}

func (s *ChatService) SendStream(ctx context.Context, sessionID, message string) (*CanvasChatSend, error) {
	return s.SendStreamWithAttachments(ctx, sessionID, message, "")
}

func isDelegationTool(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "subagent", "task", "execute", "delegate":
		return true
	default:
		return false
	}
}

func resolveChatSessionContext(sessionID string) (boardID, repoPath, title string) {
	sess, err := canvasapi.GetACPSession(sessionID)
	if err != nil {
		return "", "", ""
	}
	boardID = sess.BoardID
	title = strings.TrimSpace(sess.Title)
	if boardID == "" {
		return boardID, "", title
	}
	board, err := canvasapi.GetBoard(boardID)
	if err != nil || board.ProjectID == "" {
		return boardID, "", title
	}
	proj, err := canvasapi.GetProject(board.ProjectID)
	if err == nil && proj.RepoPath != nil {
		repoPath = strings.TrimSpace(*proj.RepoPath)
	}
	return boardID, repoPath, title
}

func (s *ChatService) SendStreamWithAttachments(ctx context.Context, sessionID, message, attachmentsJSON string) (*CanvasChatSend, error) {
	return s.sendStream(sessionID, message, attachmentsJSON, sendFromUser, allowAgentGitWrite(ctx))
}

// chatSendKind separates a send a window started from one the queue drain started.
type chatSendKind int

const (
	// sendFromUser is a send a window asked for: it reports every failure and drains the queue when it ends.
	sendFromUser chatSendKind = iota
	// sendFromDrain is one step of the drain loop: the loop drains after it, and a queued message that lost the turn
	// to a direct send (ErrTurnInFlight) is re-queued by the loop instead of being reported as a chat error.
	sendFromDrain
)

// sendStream streams one turn. After it emits done or error, drain starts the session's queue unless the turn came
// from the drain itself, which loops over the queue on its own. gitWrite caps the host-side Git writes the agent may
// request in this turn; it never changes ordinary chat access.
func (s *ChatService) sendStream(
	sessionID, message, attachmentsJSON string, kind chatSendKind, gitWrite bool,
) (*CanvasChatSend, error) {
	sid := strings.TrimSpace(sessionID)
	boardID, repoPath, title := resolveChatSessionContext(sid)
	var sawDelegation, sawBoardRefresh, sawArtifact bool
	// turnID is the turn the stream belongs to. Every patch carries it, and done or error carry the last one seen.
	var turnID string
	out, err := streamChatWithGitAccess(sid, message, attachmentsJSON, func(ev CanvasPatchEvent, index int, tid string) {
		turnID = tid
		s.emit.Emit(CanvasEventChatPatch, CanvasChatPatchEvent{
			SessionID: sid,
			BoardID:   boardID,
			RepoPath:  repoPath,
			Title:     title,
			Index:     index,
			TurnID:    turnID,
			Event:     ev,
		})
		if isDelegationTool(ev.Tool) {
			sawDelegation = true
		}
		if ev.Artifact != nil {
			sawArtifact = true
		}
		if isHomeExecTool(ev.Tool) && ev.Kind == homeToolEndKind {
			s.emit.Emit(HomeEventChanged, HomeChangedEvent{Namespaces: []string{"*"}})
		}
		if ev.BoardDirty || ev.Op != "" {
			sawBoardRefresh = true
			s.emit.Emit(CanvasEventChatBoardChanged, CanvasChatBoardChangedEvent{
				SessionID: sid,
				Event:     ev,
			})
		}
	}, gitWrite)
	if err != nil {
		if kind == sendFromDrain && errors.Is(err, canvasapi.ErrTurnInFlight) {
			// The queued message never ran: the drain puts it back at the head and announces the queue, so only the
			// send's caller sees the error.
			return nil, err
		}
		s.emit.Emit(CanvasEventChatError, chatErrorPayload(sid, boardID, repoPath, title, sendErrorTurnID(err, turnID), err.Error()))
		if kind == sendFromUser && !errors.Is(err, canvasapi.ErrTurnInFlight) {
			// The failed send paused the session's queue, so the event after the error carries paused=true and the
			// chips stop showing a queue that will not drain.
			s.emitQueue(sid, "")
		}
		if kind == sendFromUser {
			s.drainQueueAsync(sid)
		}
		return nil, err
	}
	out.Events = nonNilSlice(out.Events)
	out.Replies = nonNilSlice(out.Replies)
	if sawDelegation && !sawBoardRefresh {
		s.emit.Emit(CanvasEventChatBoardChanged, CanvasChatBoardChangedEvent{
			SessionID: sid,
			Event:     CanvasPatchEvent{BoardDirty: true},
		})
	}
	if sawArtifact || out.ArtifactsChanged {
		s.emit.Emit(CanvasEventChatArtifactsChanged, CanvasChatArtifactsChangedEvent{
			SessionID: sid,
		})
	}
	s.emit.Emit(CanvasEventChatDone, CanvasChatDoneEvent{
		SessionID: sid,
		BoardID:   boardID,
		RepoPath:  repoPath,
		Title:     title,
		TurnID:    turnID,
		Replies:   nonNilSlice(out.Replies),
	})
	if kind == sendFromUser {
		s.drainQueueAsync(sid)
	}
	return &out, nil
}

func (s *ChatService) Interrupt(sessionID string) error {
	sid := strings.TrimSpace(sessionID)
	err := canvasapi.InterruptChat(sid)
	if isAlreadyCancelledError(err) {
		// Interrupt is idempotent: Cancel already aborted the session, so there is no live turn left to stop.
		err = nil
	}
	// The interrupt paused the session's queue, so the window has to see it. Emitting after a failed interrupt too
	// keeps the chips in step with a pause that was already written before the turn's own error surfaced.
	s.emitQueue(sid, "")
	return err
}

// isAlreadyCancelledError reports the providers' "already cancelled" refusal, which an interrupt after Cancel gets
// because Cancel left the live handle in place. The providers do not export a sentinel for it.
func isAlreadyCancelledError(err error) bool {
	return err != nil && strings.HasSuffix(strings.TrimSpace(err.Error()), "already cancelled")
}

func (s *ChatService) ActiveTurn(sessionID string) (*canvasapi.ActiveChatTurn, error) {
	out := canvasapi.GetActiveChatTurn(sessionID)
	return &out, nil
}

func (s *ChatService) Cancel(sessionID string) error {
	sid := strings.TrimSpace(sessionID)
	err := canvasapi.CancelChat(sid)
	// As with Interrupt, the cancel paused the queue: the window learns it from the queue event, error or not.
	s.emitQueue(sid, "")
	return err
}

func (s *ChatService) ReplyQuestion(sessionID, formID, answerJSON string) error {
	var answer map[string]any
	if strings.TrimSpace(answerJSON) != "" {
		if err := json.Unmarshal([]byte(answerJSON), &answer); err != nil {
			return fmt.Errorf("fabrik: invalid answer json: %w", err)
		}
	}
	if answer == nil {
		answer = map[string]any{}
	}
	return canvasapi.ReplyChatQuestion(sessionID, formID, answer)
}

func (s *ChatService) RejectQuestion(sessionID, formID string) error {
	return canvasapi.RejectChatQuestion(sessionID, formID)
}

func (s *ChatService) ReplyPermission(sessionID, requestID, decision, message string) error {
	return canvasapi.ReplyChatPermission(sessionID, requestID, decision, message)
}

func (s *ChatService) RecommendQuestion(sessionID, questionJSON string) (*canvasapi.QuestionRecommendation, error) {
	rec, err := canvasapi.RecommendChatQuestionJSON(sessionID, questionJSON)
	if err != nil {
		return nil, err
	}
	if rec.Fields == nil {
		rec.Fields = map[string]canvasapi.FieldRecommendation{}
	}
	return &rec, nil
}

func (s *ChatService) History(sessionID string, limit int) ([]CanvasChatMessage, error) {
	return sliceResult(canvasapi.ChatHistory(sessionID, limit))
}

// ListArtifacts returns a session's recorded chat artifacts, most recently
// updated first.
func (s *ChatService) ListArtifacts(sessionID string) ([]CanvasChatArtifact, error) {
	return sliceResult(canvasapi.ListChatArtifacts(sessionID))
}

// ReadArtifact reads one session artifact via the session-scoped allowlist:
// only the exact canonical path recorded in canvas_chat_artifacts for this
// session can be opened, so artifact ids can never be used for path
// traversal.
func (s *ChatService) ReadArtifact(sessionID, artifactID string) (*RepoFileContent, error) {
	art, err := canvasapi.GetChatArtifact(sessionID, artifactID)
	if err != nil {
		return nil, err
	}
	return desktop.ReadAllowedArtifactFile(art.AbsPath, art.Path)
}

// ReadArtifactBinary reads one binary session artifact (images, PDFs) via
// the same session-scoped allowlist as ReadArtifact.
func (s *ChatService) ReadArtifactBinary(sessionID, artifactID string) (*RepoBinaryContent, error) {
	art, err := canvasapi.GetChatArtifact(sessionID, artifactID)
	if err != nil {
		return nil, err
	}
	return desktop.ReadAllowedArtifactBinaryFile(art.AbsPath, art.Path)
}

// ReadHTMLRender reads one inline HTML page published by chat_render_html.
// The lookup is scoped to the session, so a render id from another thread
// returns not found instead of its page.
func (s *ChatService) ReadHTMLRender(sessionID, renderID string) (*CanvasChatHTMLRender, error) {
	return derefResult(canvasapi.ReadChatHTMLRender(sessionID, renderID))
}

func (s *ChatService) Close(sessionID string) (*CanvasACPSession, error) {
	return derefResult(canvasapi.CloseChat(sessionID))
}

// MoveSessionToProject moves a chat session into the project board linked to repoPath.
func (s *ChatService) MoveSessionToProject(sessionID, repoPath string, switchTo bool) (MoveChatSessionResult, error) {
	return canvasapi.MoveChatSessionToRepo(
		s.bgCtx(), sessionID, repoPath, canvasapi.MoveChatSessionOptions{SwitchTo: switchTo},
	)
}

func (s *ChatService) Compact(sessionID string) (*CanvasACPSession, error) {
	return derefResult(canvasapi.CompactChat(sessionID))
}

func (s *ChatService) CompactWithInstructions(sessionID, instructions string) (*CanvasACPSession, error) {
	return derefResult(canvasapi.CompactChatWithOptions(sessionID, canvasapi.CompactChatOptions{
		Instructions:        instructions,
		AllowReplayFallback: true,
	}))
}

func (s *ChatService) DismissCompactionPrompt(sessionID string, dismissed bool) (*CanvasACPSession, error) {
	return derefResult(canvasapi.DismissChatCompactionPrompt(sessionID, dismissed))
}

func (s *ChatService) ListSessions(boardID string) ([]CanvasACPSession, error) {
	return sliceResult(canvasapi.ListACPSessions(boardID))
}

// EnsureProjectBoard resolves the project linked to repoPath, creating the
// project and its default "Main" board when missing. It is idempotent and is
// the board-free entry point mobile clients use before starting a chat.
func (s *ChatService) EnsureProjectBoard(repoPath string) (*canvasapi.Board, error) {
	_, board, err := canvasapi.EnsureProjectBoardForRepo(s.bgCtx(), repoPath)
	if err != nil {
		return nil, err
	}
	return &board, nil
}

// ListProjectSessions returns every non-archived chat session across all
// boards of the project linked to repoPath, newest activity first. The
// returned slice is non-nil even when the project has no boards or sessions.
// ACPSession carries no UpdatedAt column; the ordering key is the newest of
// LastTurnAt, LastMessageAt and CreatedAt, matching the chat sidebar.
func (s *ChatService) ListProjectSessions(repoPath string) ([]canvasapi.ACPSession, error) {
	out := []canvasapi.ACPSession{}
	want := projectRepoKey(repoPath)
	if want == "" {
		return out, nil
	}
	projects, err := canvasapi.ListProjects()
	if err != nil {
		return nil, err
	}
	for _, p := range projects {
		if p.RepoPath == nil || projectRepoKey(*p.RepoPath) != want {
			continue
		}
		boards, err := canvasapi.ListBoards(p.ID)
		if err != nil {
			return nil, err
		}
		for _, b := range boards {
			sessions, err := canvasapi.ListACPSessions(b.ID)
			if err != nil {
				return nil, err
			}
			for _, sess := range sessions {
				if strings.TrimSpace(sess.ArchivedAt) != "" {
					continue
				}
				out = append(out, sess)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return projectSessionNewer(out[i], out[j]) })
	return out, nil
}

// projectRepoKey normalizes a repository path for project matching, resolving
// symlinks and comparing Windows paths case-insensitively like canvasapi does.
func projectRepoKey(p string) string {
	clean := strings.TrimSpace(p)
	if clean == "" {
		return ""
	}
	if abs, err := filepath.Abs(clean); err == nil {
		clean = abs
	}
	clean = filepath.Clean(clean)
	if resolved, err := filepath.EvalSymlinks(clean); err == nil && strings.TrimSpace(resolved) != "" {
		clean = filepath.Clean(resolved)
	}
	key := filepath.ToSlash(clean)
	if runtime.GOOS == "windows" {
		key = strings.ToLower(key)
	}
	return key
}

// projectParseSessionTime parses the timestamp formats canvasstore writes.
func projectParseSessionTime(raw string) (time.Time, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}, false
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02T15:04:05.000000000Z"} {
		if t, err := time.Parse(layout, raw); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// projectSessionUpdatedAt returns the newest activity timestamp of s: the
// latest parsable value among LastTurnAt, LastMessageAt and CreatedAt.
func projectSessionUpdatedAt(s canvasapi.ACPSession) string {
	best := ""
	var bestTime time.Time
	have := false
	for _, candidate := range []string{s.LastTurnAt, s.LastMessageAt, s.CreatedAt} {
		candidate = strings.TrimSpace(candidate)
		if candidate == "" {
			continue
		}
		t, ok := projectParseSessionTime(candidate)
		if !ok {
			if best == "" {
				best = candidate
			}
			continue
		}
		if !have || t.After(bestTime) {
			best = candidate
			bestTime = t
			have = true
		}
	}
	return best
}

// projectSessionNewer orders sessions newest updated first, with creation time
// and then session id as deterministic tie-breakers.
func projectSessionNewer(a, b canvasapi.ACPSession) bool {
	at, okA := projectParseSessionTime(projectSessionUpdatedAt(a))
	bt, okB := projectParseSessionTime(projectSessionUpdatedAt(b))
	if okA && okB && !at.Equal(bt) {
		return at.After(bt)
	}
	ac, okAC := projectParseSessionTime(a.CreatedAt)
	bc, okBC := projectParseSessionTime(b.CreatedAt)
	if okAC && okBC && !ac.Equal(bc) {
		return ac.After(bc)
	}
	if a.CreatedAt != b.CreatedAt {
		return a.CreatedAt > b.CreatedAt
	}
	return a.ID > b.ID
}

func (s *ChatService) GetSession(id string) (*CanvasACPSession, error) {
	return derefResult(canvasapi.GetACPSession(id))
}

func (s *ChatService) SetThinking(sessionID, thinkingLevel string) (*CanvasACPSession, error) {
	return derefResult(canvasapi.SetChatThinking(sessionID, thinkingLevel))
}

func (s *ChatService) SetAgent(sessionID, agent string) (*CanvasACPSession, error) {
	return derefResult(canvasapi.SetChatAgent(sessionID, agent))
}

func (s *ChatService) SetAccessMode(sessionID, accessMode string) (*CanvasACPSession, error) {
	return derefResult(canvasapi.SetChatAccessMode(sessionID, accessMode))
}

func (s *ChatService) Archive(sessionID string, archived bool) (*CanvasACPSession, error) {
	return derefResult(canvasapi.ArchiveChat(sessionID, archived))
}

func (s *ChatService) Rename(sessionID, title string) (*CanvasACPSession, error) {
	return derefResult(canvasapi.RenameChat(sessionID, title))
}

func (s *ChatService) SetScope(sessionID, scopeJSON string) (*CanvasACPSession, error) {
	return derefResult(canvasapi.SetChatScope(sessionID, scopeJSON))
}

func (s *ChatService) GetFlow(sessionID string) (string, error) {
	return canvasapi.GetChatFlow(sessionID)
}

func (s *ChatService) SetFlow(sessionID, flowJSON string) (string, error) {
	return canvasapi.SetChatFlow(sessionID, flowJSON)
}

func (s *ChatService) FlowEvaluateGate(in canvasapi.FlowGateInput) (*canvasapi.FlowVerdict, error) {
	return derefResult(canvasapi.FlowEvaluateGate(in))
}

func (s *ChatService) GenerateTitle(sessionID, userMessageOverride, heuristicTitle string) (string, error) {
	sid := strings.TrimSpace(sessionID)
	prompt := strings.TrimSpace(userMessageOverride)
	heuristic := strings.TrimSpace(heuristicTitle)
	if prompt == "" {
		if hist, err := canvasapi.ChatHistory(sid, -1); err == nil {
			for _, m := range hist {
				if strings.ToLower(strings.TrimSpace(m.Role)) == "user" && strings.TrimSpace(m.Body) != "" {
					prompt = strings.TrimSpace(m.Body)
					break
				}
			}
		}
	}
	if heuristic == "" {
		if sess, err := canvasapi.GetACPSession(sid); err == nil {
			heuristic = strings.TrimSpace(sess.Title)
		}
	}
	return canvasapi.GenerateTitle(s.bgCtx(), sid, prompt, heuristic)
}

// sendErrorTurnID is the turn a failed streamed send belongs to. An error after the send began its turn names that
// turn, even when no patch was emitted. Otherwise it is streamedTurnID, the turn of the last patch, which is empty
// when the send never began one (a send that finds the session busy, for example).
func sendErrorTurnID(err error, streamedTurnID string) string {
	var turnErr *canvasapi.TurnError
	if errors.As(err, &turnErr) {
		return turnErr.TurnID
	}
	return streamedTurnID
}

// chatErrorPayload builds canvas-chat-error. turnID names the turn an error happened in. With no turn id, the send
// failed before its turn began (a send that begin() rejected, for example), so the error is marked rejected and
// ends no running turn. An error with a turn id ends that turn in every window.
func chatErrorPayload(sid, boardID, repoPath, title, turnID, msg string) CanvasChatErrorEvent {
	return CanvasChatErrorEvent{
		SessionID: sid,
		TurnID:    turnID,
		BoardID:   boardID,
		RepoPath:  repoPath,
		Title:     title,
		Error:     msg,
		Rejected:  turnID == "",
	}
}
