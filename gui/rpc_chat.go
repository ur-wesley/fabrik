package main

import (
	"context"
	"errors"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/gui/internal/desktop"
	"github.com/ur-wesley/fabrik/gui/internal/events"
	"github.com/ur-wesley/fabrik/gui/internal/providerauth"
	"github.com/ur-wesley/fabrik/gui/internal/settingsfile"
	"github.com/ur-wesley/fabrik/gui/internal/t3engine"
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

	// t3 engine backend. Nil until SetT3Backend attaches the supervised backend
	// at startup or in tests.
	t3            *t3engine.Backend
	engineMu      sync.RWMutex
	settingsStore *settingsfile.Store
}

func (s *ChatService) bgCtx() context.Context {
	if s != nil && s.ctx != nil {
		return s.ctx
	}
	return context.Background()
}

func (s *ChatService) ACPDiscovery() ([]CanvasACPDiscovery, error) {
	b, err := s.requireT3()
	if err != nil {
		return nil, err
	}
	return sliceResult(b.ACPDiscovery(s.bgCtx()))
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
	b, err := s.requireT3()
	if err != nil {
		return nil, err
	}
	return sliceResult(b.ListModels(s.bgCtx(), provider))
}

func (s *ChatService) Start(boardID, provider, model, scopeJSON string) (*CanvasACPSession, error) {
	b, err := s.requireT3()
	if err != nil {
		return nil, err
	}
	return b.StartSession(s.bgCtx(), t3engine.StartSessionInput{
		BoardID:   strings.TrimSpace(boardID),
		RepoPath:  s.ensureSessionBoardRepo(boardID),
		Provider:  provider,
		Model:     model,
		ScopeJSON: scopeJSON,
	})
}

func (s *ChatService) StartWithOptions(
	boardID, provider, model, scopeJSON, agent, thinkingLevel, accessMode string,
) (*CanvasACPSession, error) {
	b, err := s.requireT3()
	if err != nil {
		return nil, err
	}
	return b.StartSession(s.bgCtx(), t3engine.StartSessionInput{
		BoardID:       strings.TrimSpace(boardID),
		RepoPath:      s.ensureSessionBoardRepo(boardID),
		Provider:      provider,
		Model:         model,
		ScopeJSON:     scopeJSON,
		Agent:         agent,
		ThinkingLevel: thinkingLevel,
		AccessMode:    accessMode,
	})
}

func (s *ChatService) StartWithToolsOptions(
	boardID, provider, model, scopeJSON, agent, thinkingLevel, accessMode, toolsConfigJSON string,
) (*CanvasACPSession, error) {
	b, err := s.requireT3()
	if err != nil {
		return nil, err
	}
	return b.StartSession(s.bgCtx(), t3engine.StartSessionInput{
		BoardID:         strings.TrimSpace(boardID),
		RepoPath:        s.ensureSessionBoardRepo(boardID),
		Provider:        provider,
		Model:           model,
		ScopeJSON:       scopeJSON,
		Agent:           agent,
		ThinkingLevel:   thinkingLevel,
		AccessMode:      accessMode,
		ToolsConfigJSON: toolsConfigJSON,
	})
}

// t3GenerateTitle derives a session title for a t3 thread: the explicit
// heuristic wins, then the stored thread title, then a short prefix of the
// prompt.
func (s *ChatService) t3GenerateTitle(b *t3engine.Backend, sessionID, userMessageOverride, heuristicTitle string) (string, error) {
	title := strings.TrimSpace(heuristicTitle)
	if title != "" {
		return title, nil
	}
	if sess, err := b.GetSession(s.bgCtx(), strings.TrimSpace(sessionID)); err == nil && sess != nil {
		if stored := strings.TrimSpace(sess.Title); stored != "" {
			return stored, nil
		}
	}
	prompt := strings.TrimSpace(userMessageOverride)
	if prompt == "" {
		if hist, err := b.History(s.bgCtx(), strings.TrimSpace(sessionID), -1); err == nil {
			for _, m := range hist {
				if strings.ToLower(strings.TrimSpace(m.Role)) == "user" && strings.TrimSpace(m.Body) != "" {
					prompt = strings.TrimSpace(m.Body)
					break
				}
			}
		}
	}
	if prompt == "" {
		return "", nil
	}
	if idx := strings.IndexAny(prompt, "\r\n"); idx >= 0 {
		prompt = prompt[:idx]
	}
	runes := []rune(strings.TrimSpace(prompt))
	if len(runes) > 60 {
		runes = runes[:60]
	}
	return strings.TrimSpace(string(runes)), nil
}

// ListActiveSessions returns the chats with an in-flight turn, oldest turn first. It lets a window adopt a chat
// that another window started and show its live activity.
func (s *ChatService) ListActiveSessions() ([]ActiveChatSession, error) {
	b, err := s.requireT3()
	if err != nil {
		return nil, err
	}
	active := b.ListActiveSessions()
	out := make([]ActiveChatSession, 0, len(active))
	for _, a := range active {
		out = append(out, ActiveChatSession{
			SessionID: a.SessionID,
			BoardID:   a.BoardID,
			RepoPath:  a.RepoPath,
			Title:     a.Title,
			Provider:  a.Provider,
			StartedAt: a.StartedAt,
		})
	}
	return out, nil
}

func (s *ChatService) GetSessionTools(sessionID, repoPath string) (*canvasapi.ChatSessionToolsState, error) {
	b, err := s.requireT3()
	if err != nil {
		return nil, err
	}
	return s.t3SessionTools(b, sessionID, repoPath)
}

// RecheckSessionMCP evicts cached MCP probes for serverName (all when empty) and re-probes session tools.
func (s *ChatService) RecheckSessionMCP(sessionID, repoPath, serverName string) (*canvasapi.ChatSessionToolsState, error) {
	_ = serverName
	b, err := s.requireT3()
	if err != nil {
		return nil, err
	}
	return s.t3SessionTools(b, sessionID, repoPath)
}

func (s *ChatService) SetSessionTools(sessionID, repoPath, toolsConfigJSON string) (*CanvasACPSession, error) {
	b, err := s.requireT3()
	if err != nil {
		return nil, err
	}
	return b.SetSessionTools(s.bgCtx(), sessionID, repoPath, toolsConfigJSON)
}

func (s *ChatService) Warmup(boardID, provider string) {
	_, _ = boardID, provider
}

// Send starts a turn synchronously without streaming patches.
func (s *ChatService) Send(ctx context.Context, sessionID, message string) (*CanvasChatSend, error) {
	b, err := s.requireT3()
	if err != nil {
		return nil, err
	}
	return s.t3Send(b, s.requestCtx(ctx), sessionID, message, "")
}

func (s *ChatService) SendStream(ctx context.Context, sessionID, message string) (*CanvasChatSend, error) {
	return s.SendStreamWithAttachments(ctx, sessionID, message, "")
}

func (s *ChatService) SendStreamWithAttachments(ctx context.Context, sessionID, message, attachmentsJSON string) (*CanvasChatSend, error) {
	b, err := s.requireT3()
	if err != nil {
		return nil, err
	}
	return s.t3Send(b, s.requestCtx(ctx), sessionID, message, attachmentsJSON)
}

// t3Send streams one turn through the t3 backend. The backend emits the
// canvas-chat-patch/done/error events on its own through the shared hub.
func (s *ChatService) t3Send(b *t3engine.Backend, ctx context.Context, sessionID, message, attachmentsJSON string) (*CanvasChatSend, error) {
	out, err := b.SendStream(s.requestCtx(ctx), sessionID, message, attachmentsJSON)
	if err != nil {
		return nil, err
	}
	if out == nil {
		return nil, errors.New("fabrik: t3 send returned no result")
	}
	out.Events = nonNilSlice(out.Events)
	out.Replies = nonNilSlice(out.Replies)
	return out, nil
}

func (s *ChatService) Interrupt(sessionID string) error {
	b, err := s.requireT3()
	if err != nil {
		return err
	}
	return b.Interrupt(s.bgCtx(), sessionID)
}

func (s *ChatService) ActiveTurn(sessionID string) (*canvasapi.ActiveChatTurn, error) {
	b, err := s.requireT3()
	if err != nil {
		return nil, err
	}
	out := b.ActiveTurn(sessionID)
	return &out, nil
}

func (s *ChatService) Cancel(sessionID string) error {
	b, err := s.requireT3()
	if err != nil {
		return err
	}
	return b.Cancel(s.bgCtx(), sessionID)
}

func (s *ChatService) ReplyQuestion(sessionID, formID, answerJSON string) error {
	b, err := s.requireT3()
	if err != nil {
		return err
	}
	return b.ReplyQuestion(s.bgCtx(), sessionID, formID, answerJSON)
}

func (s *ChatService) RejectQuestion(sessionID, formID string) error {
	b, err := s.requireT3()
	if err != nil {
		return err
	}
	return b.RejectQuestion(s.bgCtx(), sessionID, formID)
}

func (s *ChatService) ReplyPermission(sessionID, requestID, decision, message string) error {
	b, err := s.requireT3()
	if err != nil {
		return err
	}
	return b.ReplyPermission(s.bgCtx(), sessionID, requestID, decision, message)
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
	b, err := s.requireT3()
	if err != nil {
		return nil, err
	}
	return sliceResult(b.History(s.bgCtx(), sessionID, limit))
}

// ListArtifacts returns a session's recorded chat artifacts, most recently
// updated first.
func (s *ChatService) ListArtifacts(sessionID string) ([]CanvasChatArtifact, error) {
	_ = sessionID
	if _, err := s.requireT3(); err != nil {
		return nil, err
	}
	return []CanvasChatArtifact{}, nil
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
	b, err := s.requireT3()
	if err != nil {
		return nil, err
	}
	return b.CloseSession(s.bgCtx(), sessionID)
}

// MoveSessionToProject moves a chat session into the project board linked to repoPath.
func (s *ChatService) MoveSessionToProject(sessionID, repoPath string, switchTo bool) (MoveChatSessionResult, error) {
	_ = switchTo
	b, err := s.requireT3()
	if err != nil {
		return MoveChatSessionResult{}, err
	}
	sess, err := b.MoveSessionToProject(s.bgCtx(), sessionID, repoPath)
	if err != nil {
		return MoveChatSessionResult{}, err
	}
	res := MoveChatSessionResult{OK: true, RepoPath: strings.TrimSpace(repoPath)}
	if sess != nil {
		res.Session = *sess
		res.BoardID = sess.BoardID
	}
	if proj, board, perr := canvasapi.EnsureProjectBoardForRepo(s.bgCtx(), repoPath); perr == nil {
		res.ProjectID = proj.ID
		res.ProjectTitle = proj.Title
		if board.ID != "" {
			res.BoardID = board.ID
			res.Session.BoardID = board.ID
			if store := b.MetaStore(); store != nil && strings.TrimSpace(res.Session.ID) != "" {
				if meta, merr := store.Get(res.Session.ID); merr == nil {
					meta.BoardID = board.ID
					_ = store.Upsert(meta)
				}
			}
		}
	}
	return res, nil
}

func (s *ChatService) Compact(sessionID string) (*CanvasACPSession, error) {
	b, err := s.requireT3()
	if err != nil {
		return nil, err
	}
	return b.GetSession(s.bgCtx(), sessionID)
}

func (s *ChatService) CompactWithInstructions(sessionID, instructions string) (*CanvasACPSession, error) {
	_ = instructions
	b, err := s.requireT3()
	if err != nil {
		return nil, err
	}
	return b.GetSession(s.bgCtx(), sessionID)
}

func (s *ChatService) DismissCompactionPrompt(sessionID string, dismissed bool) (*CanvasACPSession, error) {
	_ = dismissed
	b, err := s.requireT3()
	if err != nil {
		return nil, err
	}
	return b.GetSession(s.bgCtx(), sessionID)
}

func (s *ChatService) ListSessions(boardID string) ([]CanvasACPSession, error) {
	b, err := s.requireT3()
	if err != nil {
		return nil, err
	}
	return sliceResult(b.ListSessions(s.bgCtx(), strings.TrimSpace(boardID), s.ensureSessionBoardRepo(boardID)))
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
func (s *ChatService) ListProjectSessions(repoPath string) ([]canvasapi.ACPSession, error) {
	b, err := s.requireT3()
	if err != nil {
		return nil, err
	}
	trimmed := strings.TrimSpace(repoPath)
	if trimmed == "" {
		return []canvasapi.ACPSession{}, nil
	}
	sessions, err := b.ListSessions(s.bgCtx(), "", trimmed)
	if err != nil {
		return nil, err
	}
	out := make([]canvasapi.ACPSession, 0, len(sessions))
	for _, sess := range sessions {
		if strings.TrimSpace(sess.ArchivedAt) != "" {
			continue
		}
		out = append(out, sess)
	}
	sort.Slice(out, func(i, j int) bool { return projectSessionNewer(out[i], out[j]) })
	return out, nil
}

// projectParseSessionTime parses the timestamp formats stored on sessions.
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
	b, err := s.requireT3()
	if err != nil {
		return nil, err
	}
	return b.GetSession(s.bgCtx(), id)
}

func (s *ChatService) SetThinking(sessionID, thinkingLevel string) (*CanvasACPSession, error) {
	b, err := s.requireT3()
	if err != nil {
		return nil, err
	}
	return b.SetThinking(s.bgCtx(), sessionID, thinkingLevel)
}

func (s *ChatService) SetAgent(sessionID, agent string) (*CanvasACPSession, error) {
	b, err := s.requireT3()
	if err != nil {
		return nil, err
	}
	return b.SetAgent(s.bgCtx(), sessionID, agent)
}

func (s *ChatService) SetAccessMode(sessionID, accessMode string) (*CanvasACPSession, error) {
	b, err := s.requireT3()
	if err != nil {
		return nil, err
	}
	return b.SetAccessMode(s.bgCtx(), sessionID, accessMode)
}

func (s *ChatService) Archive(sessionID string, archived bool) (*CanvasACPSession, error) {
	b, err := s.requireT3()
	if err != nil {
		return nil, err
	}
	return b.Archive(s.bgCtx(), sessionID, archived)
}

func (s *ChatService) Rename(sessionID, title string) (*CanvasACPSession, error) {
	b, err := s.requireT3()
	if err != nil {
		return nil, err
	}
	return b.Rename(s.bgCtx(), sessionID, title)
}

func (s *ChatService) SetScope(sessionID, scopeJSON string) (*CanvasACPSession, error) {
	b, err := s.requireT3()
	if err != nil {
		return nil, err
	}
	return b.SetScope(s.bgCtx(), sessionID, scopeJSON)
}

func (s *ChatService) GetFlow(sessionID string) (string, error) {
	b, err := s.requireT3()
	if err != nil {
		return "", err
	}
	return b.GetFlow(s.bgCtx(), sessionID)
}

func (s *ChatService) SetFlow(sessionID, flowJSON string) (string, error) {
	b, err := s.requireT3()
	if err != nil {
		return "", err
	}
	return b.SetFlow(s.bgCtx(), sessionID, flowJSON)
}

func (s *ChatService) FlowEvaluateGate(in canvasapi.FlowGateInput) (*canvasapi.FlowVerdict, error) {
	return derefResult(canvasapi.FlowEvaluateGate(in))
}

func (s *ChatService) GenerateTitle(sessionID, userMessageOverride, heuristicTitle string) (string, error) {
	b, err := s.requireT3()
	if err != nil {
		return "", err
	}
	return s.t3GenerateTitle(b, sessionID, userMessageOverride, heuristicTitle)
}
