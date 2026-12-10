package canvashandoff

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/canvasacp"
	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/graph"
)

type LineageThought struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"`
	Title string `json:"title"`
	Body  string `json:"body,omitempty"`
}

type ArchivedBranch struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	CommitRationale string `json:"commit_rationale"`
}

type DecisionGuardrail struct {
	ThoughtID         string  `json:"thought_id"`
	Title             string  `json:"title"`
	Reversibility     string  `json:"reversibility,omitempty"`
	SelectedBranchID  *string `json:"selected_branch_id,omitempty"`
	DisagreeAndCommit string  `json:"disagree_and_commit,omitempty"`
}

type FeatureContext struct {
	IssueID *string `json:"issue_id,omitempty"`
	ID      string  `json:"id"`
	Title   string  `json:"title"`
	Body    string  `json:"body"`
}

type TodoSpec struct {
	ID         string   `json:"id"`
	Title      string   `json:"title"`
	Body       string   `json:"body"`
	IssueID    *string  `json:"issue_id,omitempty"`
	Acceptance string   `json:"acceptance,omitempty"`
	FileRefs   []string `json:"file_refs"`
}

type VerifiedRef struct {
	Context360 *graph.C360Result  `json:"context360,omitempty"`
	Smart      *graph.SmartResult `json:"smart,omitempty"`
	Ref        string             `json:"ref"`
	SkipReason string             `json:"skip_reason,omitempty"`
	Verified   bool               `json:"verified"`
}

type ContextPacket struct {
	Decision         *DecisionGuardrail `json:"decision,omitempty"`
	ParentFeature    *FeatureContext    `json:"parent_feature,omitempty"`
	ThoughtID        string             `json:"thought_id"`
	BoardID          string             `json:"board_id"`
	ProjectID        string             `json:"project_id"`
	RepoPath         string             `json:"repo_path,omitempty"`
	IssueStatus      string             `json:"issue_status,omitempty"`
	Lineage          []LineageThought   `json:"lineage"`
	ArchivedBranches []ArchivedBranch   `json:"archived_branches"`
	VerifiedFileRefs []VerifiedRef      `json:"verified_file_refs"`
	Todo             TodoSpec           `json:"todo"`
}

type CompileOut struct {
	Markdown string        `json:"markdown"`
	Packet   ContextPacket `json:"packet"`
}

type ExecuteResult struct {
	Markdown         string        `json:"markdown"`
	SuggestedCommand string        `json:"suggested_command"`
	SessionID        string        `json:"session_id,omitempty"`
	Provider         string        `json:"provider,omitempty"`
	Model            string        `json:"model,omitempty"`
	Packet           ContextPacket `json:"packet"`
	Dispatched       bool          `json:"dispatched"`
}

const (
	defaultGraphBudget = 2000
	defaultGraphNodes  = 40
)

func CompileContextPacket(ctx context.Context, thoughtID string) (string, ContextPacket, error) {
	thoughtID = strings.TrimSpace(thoughtID)
	if thoughtID == "" {
		return "", ContextPacket{}, fmt.Errorf("fabrik: thought id is required")
	}
	todo, board, project, edges, thoughtByID, err := loadPacketGraph(ctx, thoughtID)
	if err != nil {
		return "", ContextPacket{}, err
	}
	lineage, err := walkLineage(ctx, thoughtID, edges, thoughtByID)
	if err != nil {
		return "", ContextPacket{}, err
	}
	decision, archived, err := collectDecisions(ctx, todo.BoardID)
	if err != nil {
		return "", ContextPacket{}, err
	}
	parent := findParentFeature(thoughtID, edges, thoughtByID)
	repo := ""
	if project.RepoPath != nil {
		repo = strings.TrimSpace(*project.RepoPath)
	}
	fileRefs, err := parseFileRefs(todo.FileRefsJSON)
	if err != nil {
		return "", ContextPacket{}, err
	}
	verified, err := verifyFileRefs(ctx, repo, todo, fileRefs)
	if err != nil {
		return "", ContextPacket{}, err
	}
	pkt := buildContextPacket(ctx, contextPacketInput{
		thoughtID: thoughtID, todo: todo, projectID: board.ProjectID, repo: repo,
		lineage: lineage, decision: decision, archived: archived, parent: parent,
		fileRefs: fileRefs, verified: verified,
	})
	return renderMarkdown(pkt), pkt, nil
}

func loadPacketGraph(
	ctx context.Context,
	thoughtID string,
) (
	canvasstore.Thought,
	canvasstore.Board,
	canvasstore.Project,
	[]canvasstore.Edge,
	map[string]canvasstore.Thought,
	error,
) {
	todo, err := canvasstore.GetThought(ctx, thoughtID)
	if err != nil {
		return canvasstore.Thought{}, canvasstore.Board{}, canvasstore.Project{}, nil, nil, err
	}
	board, err := canvasstore.GetBoard(ctx, todo.BoardID)
	if err != nil {
		return canvasstore.Thought{}, canvasstore.Board{}, canvasstore.Project{}, nil, nil, err
	}
	project, err := canvasstore.GetProject(ctx, board.ProjectID)
	if err != nil {
		return canvasstore.Thought{}, canvasstore.Board{}, canvasstore.Project{}, nil, nil, err
	}
	edges, err := canvasstore.ListEdges(ctx, todo.BoardID)
	if err != nil {
		return canvasstore.Thought{}, canvasstore.Board{}, canvasstore.Project{}, nil, nil, err
	}
	allThoughts, err := canvasstore.ListThoughts(ctx, todo.BoardID)
	if err != nil {
		return canvasstore.Thought{}, canvasstore.Board{}, canvasstore.Project{}, nil, nil, err
	}
	thoughtByID := make(map[string]canvasstore.Thought, len(allThoughts))
	for _, th := range allThoughts {
		thoughtByID[th.ID] = th
	}
	return todo, board, project, edges, thoughtByID, nil
}

type contextPacketInput struct {
	thoughtID string
	todo      canvasstore.Thought
	projectID string
	repo      string
	lineage   []LineageThought
	decision  *DecisionGuardrail
	archived  []ArchivedBranch
	parent    *canvasstore.Thought
	fileRefs  []string
	verified  []VerifiedRef
}

func buildContextPacket(ctx context.Context, in contextPacketInput) ContextPacket {
	todoSpec := TodoSpec{
		ID: in.todo.ID, Title: in.todo.Title, Body: in.todo.Body,
		FileRefs: in.fileRefs, IssueID: in.todo.IssueID,
	}
	issueStatus := ""
	if in.todo.IssueID != nil && in.todo.IssueRepo != nil && strings.TrimSpace(*in.todo.IssueID) != "" {
		repo := strings.TrimSpace(*in.todo.IssueRepo)
		id := strings.TrimSpace(*in.todo.IssueID)
		if acc, status, err := issueFields(ctx, repo, id); err == nil {
			todoSpec.Acceptance = acc
			issueStatus = status
		}
	}
	var parentOut *FeatureContext
	if in.parent != nil {
		parentOut = &FeatureContext{
			ID: in.parent.ID, Title: in.parent.Title,
			Body: in.parent.Body, IssueID: in.parent.IssueID,
		}
	}
	lineage := in.lineage
	if lineage == nil {
		lineage = []LineageThought{}
	}
	archived := in.archived
	if archived == nil {
		archived = []ArchivedBranch{}
	}
	verified := in.verified
	if verified == nil {
		verified = []VerifiedRef{}
	}
	return ContextPacket{
		ThoughtID: in.thoughtID, BoardID: in.todo.BoardID, ProjectID: in.projectID,
		RepoPath: in.repo, Lineage: lineage, Decision: in.decision,
		ArchivedBranches: archived, ParentFeature: parentOut, Todo: todoSpec,
		VerifiedFileRefs: verified, IssueStatus: issueStatus,
	}
}

func ExecuteHandoff(ctx context.Context, thoughtID, provider, model string, dryRun bool) (ExecuteResult, error) {
	md, pkt, err := CompileContextPacket(ctx, thoughtID)
	if err != nil {
		return ExecuteResult{}, err
	}
	provider = strings.TrimSpace(provider)
	if provider == "" {
		provider = canvasstore.ACPProviderOpenCode
	}
	model = strings.TrimSpace(model)
	if model == "" {
		model = "default"
	}
	res := ExecuteResult{
		Markdown: md,
		Packet:   pkt,
		SuggestedCommand: fmt.Sprintf("fabrik canvas handoff --thought %s --provider %s --model %q --execute",
			strings.TrimSpace(thoughtID), provider, model),
		Provider: provider,
		Model:    model,
	}
	if dryRun {
		return res, nil
	}
	prov, inst, err := resolveHandoffProvider(ctx, provider)
	if err != nil {
		return ExecuteResult{}, err
	}
	acp := handoffACPProvider(ctx, prov, model, inst)
	if closer, ok := acp.(interface{ Close() }); ok {
		defer closer.Close()
	}
	sess, err := canvasstore.CreateACPSession(ctx, pkt.BoardID, string(prov), model, "[]")
	if err != nil {
		return ExecuteResult{}, err
	}
	if _, aerr := canvasstore.AppendChatMessage(ctx, sess.ID, "user", md, "", ""); aerr != nil {
		return ExecuteResult{}, aerr
	}
	handle, err := acp.StartSession(ctx, pkt.BoardID, model, nil)
	if err != nil {
		return ExecuteResult{}, err
	}
	handle.RepoPath = pkt.RepoPath
	defer func() {
		//nolint:errcheck,gosec // best-effort cleanup after handoff execution
		acp.Cancel(handle)
	}()
	ch, err := acp.Send(ctx, handle, md)
	if err != nil {
		return ExecuteResult{}, err
	}
	var replies []string
	for ev := range ch {
		if strings.TrimSpace(ev.Reply) != "" {
			replies = append(replies, ev.Reply)
		}
	}
	if len(replies) > 0 {
		msg := strings.Join(replies, "\n")
		if _, aerr := canvasstore.AppendChatMessage(ctx, sess.ID, "assistant", msg, "", ""); aerr != nil {
			return ExecuteResult{}, aerr
		}
	}
	res.Dispatched = true
	res.SessionID = sess.ID
	return res, nil
}

// resolveHandoffProvider accepts a built-in ACP driver or a configured agent
// instance id. Instances resolve through the stored Canvas config, so a handoff
// can drive any registered agent instead of only the fixed five drivers.
func resolveHandoffProvider(
	ctx context.Context,
	provider string,
) (canvasacp.Provider, *canvasstore.ProviderInstanceConfig, error) {
	if p, err := canvasacp.NormalizeProvider(provider); err == nil {
		return p, nil, nil
	}
	clean := strings.TrimSpace(provider)
	cfg, err := canvasstore.GetCanvasConfig(ctx)
	if err != nil {
		return "", nil, err
	}
	for id, inst := range cfg.ACP.Instances {
		if !strings.EqualFold(strings.TrimSpace(id), clean) {
			continue
		}
		if !inst.Enabled {
			return "", nil, fmt.Errorf("fabrik: agent instance %q is disabled in Canvas config", id)
		}
		resolved := inst
		resolved.ID = strings.TrimSpace(id)
		return canvasacp.Provider(resolved.ID), &resolved, nil
	}
	return "", nil, fmt.Errorf(
		"fabrik: invalid ACP provider %q (want opencode|cursor|antigravity|claude|acp or an agent instance id)",
		provider,
	)
}

// instanceACPProvider builds the adapter of one named agent instance: the exec
// driver runs its headless command per turn, every other driver reuses its
// adapter with the instance binary, args and env.
func instanceACPProvider(inst canvasstore.ProviderInstanceConfig, timeoutSec int) canvasacp.ACPProvider {
	binary := strings.TrimSpace(inst.BinaryPath)
	extra := append([]string(nil), inst.ExtraArgs...)
	if len(inst.Command) > 0 {
		if head := strings.TrimSpace(inst.Command[0]); head != "" {
			binary = head
		}
		extra = append(append([]string(nil), inst.Command[1:]...), extra...)
	}
	driver, err := canvasacp.NormalizeInstanceDriver(inst.Driver)
	if err != nil {
		driver = canvasacp.ProviderACP
	}
	if driver == canvasacp.DriverExec {
		return canvasacp.NewExecAdapter(inst.ID, canvasacp.ProviderInstanceConfig{
			ID:           inst.ID,
			Driver:       inst.Driver,
			DisplayName:  inst.DisplayName,
			AccentColor:  inst.AccentColor,
			BinaryPath:   inst.BinaryPath,
			Command:      append([]string(nil), inst.Command...),
			ExtraArgs:    extra,
			Env:          inst.Env,
			Models:       append([]string(nil), inst.Models...),
			AccessArgs:   canvasacp.CopyAccessArgs(inst.AccessArgs),
			DefaultModel: inst.DefaultModel,
			Output:       inst.Output,
			PromptMode:   inst.PromptMode,
			TimeoutSec:   inst.TimeoutSec,
			Enabled:      inst.Enabled,
		})
	}
	opts := canvasacp.AdapterOptions{
		Binary:         binary,
		ExtraArgs:      extra,
		Env:            inst.Env,
		TimeoutSeconds: timeoutSec,
	}
	switch driver {
	case canvasacp.ProviderCursor:
		return canvasacp.NewCursorAdapterWithOptions(nil, opts)
	case canvasacp.ProviderAntigravity:
		return canvasacp.NewAntigravityAdapterWithOptions(nil, opts)
	case canvasacp.ProviderClaude:
		return canvasacp.NewClaudeAdapterWithOptions(nil, opts)
	case canvasacp.ProviderOpenCode:
		return canvasacp.NewOpenCodeAdapterWithOptions(nil, opts)
	case canvasacp.ProviderACP:
		return canvasacp.NewStdioACPAdapter(opts)
	default:
		return canvasacp.NewStdioACPAdapter(opts)
	}
}

func handoffACPProvider(
	ctx context.Context,
	prov canvasacp.Provider,
	model string,
	inst *canvasstore.ProviderInstanceConfig,
) canvasacp.ACPProvider {
	if os.Getenv("FABRIK_CANVAS_FAKE") == "1" {
		return canvasacp.NewFakeProvider(prov, canvasacp.ModelInfo{ID: model, Label: model})
	}
	var opts canvasacp.AdapterOptions
	cfg, cfgErr := canvasstore.GetCanvasConfig(ctx)
	if cfgErr == nil {
		if inst != nil {
			return instanceACPProvider(*inst, cfg.ACP.TimeoutSeconds)
		}
		pc := cfg.ACP.Providers[string(prov)]
		te := pc.ThinkingEnabled
		opts = canvasacp.AdapterOptions{
			Binary:          pc.BinaryPath,
			ExtraArgs:       append([]string(nil), pc.ExtraArgs...),
			Env:             pc.Env,
			ThinkingEnabled: &te,
			ThinkingLevel:   pc.ThinkingLevel,
			TimeoutSeconds:  cfg.ACP.TimeoutSeconds,
		}
	}
	if inst != nil {
		return instanceACPProvider(*inst, 0)
	}
	switch prov {
	case canvasacp.ProviderCursor:
		return canvasacp.NewCursorAdapterWithOptions(nil, opts)
	case canvasacp.ProviderAntigravity:
		return canvasacp.NewAntigravityAdapterWithOptions(nil, opts)
	case canvasacp.ProviderClaude:
		return canvasacp.NewClaudeAdapterWithOptions(nil, opts)
	case canvasacp.ProviderACP:
		return canvasacp.NewStdioACPAdapter(opts)
	case canvasacp.ProviderOpenCode:
		return canvasacp.NewOpenCodeAdapterWithOptions(nil, opts)
	default:
		return canvasacp.NewOpenCodeAdapterWithOptions(nil, opts)
	}
}
