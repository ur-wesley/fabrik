package scheduler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/connectors"
	"github.com/ur-wesley/fabrik/cli/internal/flowcatalog"
	"github.com/ur-wesley/fabrik/cli/internal/graph"
	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
	"github.com/ur-wesley/fabrik/cli/internal/memory"
	"github.com/ur-wesley/fabrik/cli/internal/store"
	"github.com/ur-wesley/fabrik/cli/internal/wiki"
)

// WorkflowEngine executes portable workflow DAGs.
type WorkflowEngine struct {
	Pool           *ParallelPool
	Emit           func(WorkflowEvent)
	Sandbox        *SandboxBridge
	SubagentRunner SubagentRunner
	Notify         func(context.Context, WorkflowNotifyEvent)
	Fallback       bool
}

func laneForKind(kind string) string {
	kind = strings.TrimSpace(kind)
	if strings.HasPrefix(kind, "subagent.") {
		id := strings.TrimPrefix(kind, "subagent.")
		switch id {
		case "builder", "build", "tester", "canvas-writer", "planner":
			return "sequential"
		}
		return "parallel"
	}
	switch kind {
	case "fabrik.git_worktree", "control.quality_gate", "connector.app_cli", "connector.cross_repo", "sandbox.unkernel":
		return "sequential"
	default:
		return "parallel"
	}
}

type edgeOut struct {
	id       string
	from     string
	to       string
	port     string
	toPort   string
	isRetry  bool
}

type workflowExecState struct {
	mu             sync.Mutex
	def            WorkflowDefinition
	opts           WorkflowRunOptions
	nodes          map[string]flowcatalog.PresetNode
	outs           map[string][]edgeOut
	forwardIn      map[string][]edgeOut
	edgeState      map[string]int // 0=pending, 1=taken, -1=skipped
	nodeDone       map[string]bool
	vars           map[string]json.RawMessage
	attempts       map[string]int
	activeRepo     string
	activeWorktree *jobWorktree
	terminalErr    error
}

// Run executes a workflow definition against opts with conditional branching,
// parallel fan-out, and bounded retry loops.
func (e *WorkflowEngine) Run(ctx context.Context, def WorkflowDefinition, opts WorkflowRunOptions) error {
	if e == nil {
		e = &WorkflowEngine{Pool: NewParallelPool(4)}
	}
	if e.Pool == nil {
		e.Pool = NewParallelPool(4)
	}
	if _, err := topoSort(def); err != nil {
		return err
	}

	st := newWorkflowExecState(def, opts)
	defer func() {
		if st.activeWorktree != nil {
			_, _ = st.activeWorktree.finalize(context.Background())
			st.activeWorktree = nil
		}
	}()

	// Handle resume from human CTA cleanly.
	if strings.TrimSpace(opts.ResumeNode) != "" {
		return e.runFromResume(ctx, st)
	}

	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		ready, allSettled := st.nextReadyBatch()
		if allSettled {
			break
		}
		if len(ready) == 0 {
			break
		}
		if err := e.executeBatch(ctx, st, ready); err != nil {
			return err
		}
	}
	return st.terminalErr
}

func newWorkflowExecState(def WorkflowDefinition, opts WorkflowRunOptions) *workflowExecState {
	nodes := make(map[string]flowcatalog.PresetNode, len(def.Nodes))
	for _, n := range def.Nodes {
		nodes[n.ID] = n
	}
	nonLoopAdj := make(map[string][]string)
	for _, ed := range def.Edges {
		if ed.FromPort == "fail" || ed.FromPort == "review" {
			continue
		}
		nonLoopAdj[ed.From] = append(nonLoopAdj[ed.From], ed.To)
	}

	outs := make(map[string][]edgeOut)
	forwardIn := make(map[string][]edgeOut)
	edgeState := make(map[string]int)
	retryEdgeIDs := make(map[string]bool)
	allInCount := make(map[string]int)
	nonRetryInCount := make(map[string]int)

	for idx, ed := range def.Edges {
		if _, ok := nodes[ed.From]; !ok {
			continue
		}
		if _, ok := nodes[ed.To]; !ok {
			continue
		}
		eid := ed.ID
		if eid == "" {
			eid = fmt.Sprintf("e_%d_%s_%s", idx, ed.From, ed.To)
		}
		allInCount[ed.To]++
		isRetry := (ed.FromPort == "fail" || ed.FromPort == "review") && canReach(nonLoopAdj, ed.To, ed.From)
		if isRetry {
			retryEdgeIDs[eid] = true
		} else {
			nonRetryInCount[ed.To]++
		}
		eo := edgeOut{
			id:      eid,
			from:    ed.From,
			to:      ed.To,
			port:    ed.FromPort,
			toPort:  ed.ToPort,
			isRetry: isRetry,
		}
		outs[ed.From] = append(outs[ed.From], eo)
	}

	// Nodes that only have retry incoming edges (e.g. diagnose nodes) belong to the retry subgraph;
	// their outgoing edges (e.g. diagnose -> builder) must not block initial forward readiness.
	retryOnlyNodes := make(map[string]bool)
	for id := range nodes {
		if allInCount[id] > 0 && nonRetryInCount[id] == 0 {
			retryOnlyNodes[id] = true
		}
	}
	for fromID, list := range outs {
		for i := range list {
			if retryOnlyNodes[fromID] {
				list[i].isRetry = true
			}
			eo := list[i]
			if !eo.isRetry {
				forwardIn[eo.to] = append(forwardIn[eo.to], eo)
			}
			edgeState[eo.id] = 0
		}
	}

	vars := map[string]json.RawMessage{}
	if opts.IssueID != "" {
		b, _ := json.Marshal(map[string]string{"id": opts.IssueID})
		vars["trigger.issue"] = b
	}
	repo := strings.TrimSpace(opts.RepoPath)
	if repo != "" {
		b, _ := json.Marshal(map[string]string{"repo_path": repo})
		vars["trigger.repo"] = b
	}

	return &workflowExecState{
		def:        def,
		opts:       opts,
		nodes:      nodes,
		outs:       outs,
		forwardIn:  forwardIn,
		edgeState:  edgeState,
		nodeDone:   make(map[string]bool, len(def.Nodes)),
		vars:       vars,
		attempts:   make(map[string]int),
		activeRepo: repo,
	}
}

func canReach(adj map[string][]string, start, target string) bool {
	if start == target {
		return true
	}
	seen := map[string]bool{start: true}
	q := []string{start}
	for len(q) > 0 {
		cur := q[0]
		q = q[1:]
		for _, nxt := range adj[cur] {
			if nxt == target {
				return true
			}
			if !seen[nxt] {
				seen[nxt] = true
				q = append(q, nxt)
			}
		}
	}
	return false
}

func (st *workflowExecState) hasAnyIncoming(nodeID string) bool {
	for _, list := range st.outs {
		for _, e := range list {
			if e.to == nodeID {
				return true
			}
		}
	}
	return false
}

func (st *workflowExecState) nextReadyBatch() (ready []flowcatalog.PresetNode, allSettled bool) {
	st.mu.Lock()
	defer st.mu.Unlock()
	pending := 0
	for _, n := range st.def.Nodes {
		if st.nodeDone[n.ID] {
			continue
		}
		pending++
		inc := st.forwardIn[n.ID]
		if len(inc) == 0 {
			// Skip retry-only orphan nodes (only reachable via retry back-edges).
			if st.hasAnyIncoming(n.ID) && !strings.HasPrefix(n.Kind, "trigger.") {
				continue
			}
			ready = append(ready, n)
			continue
		}
		allResolved := true
		anyTaken := false
		for _, ed := range inc {
			state := st.edgeState[ed.id]
			if state == 0 {
				allResolved = false
				break
			}
			if state == 1 {
				anyTaken = true
			}
		}
		if allResolved {
			if anyTaken {
				ready = append(ready, n)
			} else {
				// All incoming paths were skipped -> mark this node skipped and cascade.
				st.nodeDone[n.ID] = true
				for _, out := range st.outs[n.ID] {
					if !out.isRetry {
						st.edgeState[out.id] = -1
					}
				}
			}
		}
	}
	return ready, pending == 0 || len(ready) == 0
}

func (e *WorkflowEngine) runFromResume(ctx context.Context, st *workflowExecState) error {
	order, err := topoSort(st.def)
	if err != nil {
		return err
	}
	// Mark nodes prior to ResumeNode done and take edges into ResumeNode.
	resumed := false
	for _, id := range order {
		if id == st.opts.ResumeNode {
			resumed = true
			break
		}
		st.nodeDone[id] = true
		for _, out := range st.outs[id] {
			if !out.isRetry {
				st.edgeState[out.id] = 1
			}
		}
	}
	if !resumed {
		return fmt.Errorf("fabrik: resume node %q not found", st.opts.ResumeNode)
	}
	for {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		ready, done := st.nextReadyBatch()
		if done || len(ready) == 0 {
			break
		}
		if err := e.executeBatch(ctx, st, ready); err != nil {
			return err
		}
	}
	return st.terminalErr
}

func (e *WorkflowEngine) executeBatch(ctx context.Context, st *workflowExecState, ready []flowcatalog.PresetNode) error {
	if len(ready) > 1 && allParallelLane(ready) {
		var wg sync.WaitGroup
		errs := make([]error, len(ready))
		for i, n := range ready {
			node := n
			idx := i
			wg.Add(1)
			submitErr := e.Pool.Submit(ctx, "flow", func(pctx context.Context) error {
				defer wg.Done()
				errs[idx] = e.executeSingleNode(pctx, st, node)
				return errs[idx]
			})
			if submitErr != nil {
				wg.Done()
				errs[idx] = submitErr
			}
		}
		wg.Wait()
		for _, err := range errs {
			if err != nil {
				return err
			}
		}
		return nil
	}
	for _, node := range ready {
		if err := e.executeSingleNode(ctx, st, node); err != nil {
			return err
		}
	}
	return nil
}

func allParallelLane(nodes []flowcatalog.PresetNode) bool {
	for _, n := range nodes {
		if laneForKind(n.Kind) != "parallel" {
			return false
		}
	}
	return true
}

func (e *WorkflowEngine) executeSingleNode(ctx context.Context, st *workflowExecState, node flowcatalog.PresetNode) error {
	attempt := st.nextAttempt(node.ID)
	out, port, runErr := e.runNodeWithTelemetry(ctx, st, node, attempt)
	st.mu.Lock()
	st.nodeDone[node.ID] = true
	b, _ := json.Marshal(out)
	st.vars["steps."+node.ID] = b
	st.mu.Unlock()

	if port == "waiting_human" {
		if strings.TrimSpace(st.opts.HumanChoice) == "" {
			return fmt.Errorf("fabrik: workflow paused at human CTA node %s", node.ID)
		}
	}

	// Retry loop handling for quality gates or review branches.
	if runErr != nil {
		if retryEdges := st.retryEdgesFor(node.ID, port); len(retryEdges) > 0 {
			maxRetries := configInt(node.Config, "max_retries", 3)
			if attempt <= maxRetries {
				if retryErr := e.runRetryChain(ctx, st, node, retryEdges[0]); retryErr == nil {
					return nil
				} else {
					runErr = retryErr
				}
			}
		}

		// If there is a terminal non-retry branch matching the failure port (e.g., notify on fail or human CTA),
		// route through it and remember the gate failure error so overall run status is still failed.
		if failBranches := st.forwardBranchesFor(node.ID, port); len(failBranches) > 0 {
			st.mu.Lock()
			st.resolveOutgoingLocked(node.ID, port)
			if st.terminalErr == nil {
				st.terminalErr = runErr
			}
			st.mu.Unlock()
			return nil
		}

		if strings.Contains(runErr.Error(), SandboxErrGUIRequired) && e.Fallback {
			st.mu.Lock()
			st.resolveOutgoingLocked(node.ID, "out")
			st.mu.Unlock()
			return nil
		}
		return runErr
	}

	st.mu.Lock()
	st.resolveOutgoingLocked(node.ID, port)
	st.mu.Unlock()
	return nil
}

func (st *workflowExecState) nextAttempt(nodeID string) int {
	st.mu.Lock()
	defer st.mu.Unlock()
	st.attempts[nodeID]++
	return st.attempts[nodeID]
}

func (st *workflowExecState) retryEdgesFor(nodeID, port string) []edgeOut {
	st.mu.Lock()
	defer st.mu.Unlock()
	var out []edgeOut
	for _, ed := range st.outs[nodeID] {
		if ed.isRetry && (ed.port == port || port == "" && ed.port == "fail") {
			out = append(out, ed)
		}
	}
	return out
}

func (st *workflowExecState) forwardBranchesFor(nodeID, port string) []edgeOut {
	st.mu.Lock()
	defer st.mu.Unlock()
	var out []edgeOut
	for _, ed := range st.outs[nodeID] {
		if !ed.isRetry && matchesPort(ed.port, port) {
			out = append(out, ed)
		}
	}
	return out
}

func (st *workflowExecState) resolveOutgoingLocked(nodeID, emittedPort string) {
	for _, ed := range st.outs[nodeID] {
		if ed.isRetry {
			continue
		}
		if matchesPort(ed.port, emittedPort) {
			st.edgeState[ed.id] = 1
		} else {
			st.edgeState[ed.id] = -1
		}
	}
}

func matchesPort(edgePort, emittedPort string) bool {
	if emittedPort == "" || emittedPort == "out" {
		return edgePort == "" || edgePort == "out"
	}
	return edgePort == emittedPort
}

// runRetryChain walks the retry subgraph (e.g. diagnose -> builder -> gate) up to maxRetries.
func (e *WorkflowEngine) runRetryChain(ctx context.Context, st *workflowExecState, gateNode flowcatalog.PresetNode, startEdge edgeOut) error {
	maxRetries := configInt(gateNode.Config, "max_retries", 3)
	for retry := 1; retry <= maxRetries; retry++ {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		// Walk along forward edges from startEdge.to until reaching gateNode again.
		curID := startEdge.to
		visited := map[string]bool{}
		for curID != "" && curID != gateNode.ID && !visited[curID] {
			visited[curID] = true
			n, ok := st.nodes[curID]
			if !ok {
				break
			}
			attempt := st.nextAttempt(n.ID)
			out, port, err := e.runNodeWithTelemetry(ctx, st, n, attempt)
			st.mu.Lock()
			b, _ := json.Marshal(out)
			st.vars["steps."+n.ID] = b
			st.mu.Unlock()
			if err != nil {
				return err
			}
			nextID := ""
			st.mu.Lock()
			for _, ed := range st.outs[n.ID] {
				if ed.port != "fail" && matchesPort(ed.port, port) {
					nextID = ed.to
					break
				}
			}
			st.mu.Unlock()
			curID = nextID
		}

		gateAttempt := st.nextAttempt(gateNode.ID)
		out, port, err := e.runNodeWithTelemetry(ctx, st, gateNode, gateAttempt)
		st.mu.Lock()
		b, _ := json.Marshal(out)
		st.vars["steps."+gateNode.ID] = b
		st.mu.Unlock()
		if err == nil {
			st.mu.Lock()
			st.resolveOutgoingLocked(gateNode.ID, port)
			st.mu.Unlock()
			return nil
		}
		if retry == maxRetries {
			return err
		}
	}
	return fmt.Errorf("fabrik: retries exhausted for %s", gateNode.ID)
}

func (e *WorkflowEngine) runNodeWithTelemetry(ctx context.Context, st *workflowExecState, node flowcatalog.PresetNode, attempt int) (StepOutput, string, error) {
	started := time.Now()
	if e.Emit != nil {
		e.Emit(WorkflowEvent{
			RunID:    st.opts.RunID,
			NodeID:   node.ID,
			NodeKind: node.Kind,
			Title:    node.Title,
			Status:   StepStatusRunning,
			Attempt:  attempt,
		})
	}

	st.mu.Lock()
	varsSnap := make(map[string]json.RawMessage, len(st.vars))
	for k, v := range st.vars {
		varsSnap[k] = v
	}
	activeRepo := st.activeRepo
	runOpts := st.opts
	st.mu.Unlock()

	if activeRepo != "" {
		runOpts.RepoPath = activeRepo
	}
	out, port, runErr := e.execNode(ctx, st, node, varsSnap, runOpts)
	dur := time.Since(started).Milliseconds()
	out.Attempt = attempt
	out.DurationMs = dur
	out.StartedAt = started.UTC().Format(time.RFC3339)
	out.FinishedAt = time.Now().UTC().Format(time.RFC3339)
	out.Port = port

	if e.Emit != nil {
		status := StepStatusPassed
		if runErr != nil {
			status = StepStatusFailed
		}
		if port == "waiting_human" {
			status = StepStatusWaitingHuman
		}
		if out.Status == StepStatusSkipped {
			status = StepStatusSkipped
		}
		e.Emit(WorkflowEvent{
			RunID:      st.opts.RunID,
			NodeID:     node.ID,
			NodeKind:   node.Kind,
			Title:      node.Title,
			Status:     status,
			Attempt:    attempt,
			DurationMs: dur,
			Message:    out.Error,
			Output:     out,
		})
	}
	return out, port, runErr
}

func topoSort(def WorkflowDefinition) ([]string, error) {
	indeg := map[string]int{}
	adj := map[string][]string{}
	ids := map[string]bool{}
	for _, n := range def.Nodes {
		ids[n.ID] = true
		indeg[n.ID] = 0
	}
	for _, e := range def.Edges {
		if !ids[e.From] || !ids[e.To] {
			continue
		}
		// Loopback/retry branches (e.g. quality_gate fail -> diagnose -> builder)
		// are allowed to form cycles in the visual graph; exclude them from DAG ordering.
		if e.FromPort == "fail" || e.FromPort == "review" {
			continue
		}
		adj[e.From] = append(adj[e.From], e.To)
		indeg[e.To]++
	}
	var q []string
	for id := range ids {
		if indeg[id] == 0 {
			q = append(q, id)
		}
	}
	var order []string
	for len(q) > 0 {
		n := q[0]
		q = q[1:]
		order = append(order, n)
		for _, v := range adj[n] {
			indeg[v]--
			if indeg[v] == 0 {
				q = append(q, v)
			}
		}
	}
	if len(order) != len(ids) {
		return nil, fmt.Errorf("fabrik: workflow graph has a cycle")
	}
	return order, nil
}

func (e *WorkflowEngine) execNode(ctx context.Context, st *workflowExecState, node flowcatalog.PresetNode, vars map[string]json.RawMessage, opts WorkflowRunOptions) (StepOutput, string, error) {
	kind := strings.TrimSpace(node.Kind)
	switch {
	case strings.HasPrefix(kind, "trigger."):
		return e.runTrigger(ctx, st, node, opts)
	case strings.HasPrefix(kind, "subagent."):
		return e.runSubagent(ctx, node, vars, opts)
	case kind == "fabrik.graph_explore":
		return e.runGraphExplore(ctx, node, opts)
	case kind == "fabrik.wiki_ops":
		return e.runWikiOps(ctx, node, opts)
	case kind == "fabrik.issue_ops":
		return e.runIssueOps(ctx, node, opts)
	case kind == "fabrik.memory_ops":
		return e.runMemoryOps(ctx, node, opts)
	case kind == "fabrik.git_worktree":
		return e.runGitWorktree(ctx, st, node, opts)
	case kind == "control.quality_gate":
		return e.runQualityGate(ctx, node, vars, opts)
	case kind == "control.human_cta":
		if strings.TrimSpace(opts.HumanChoice) == "" {
			return StepOutput{NodeID: node.ID, Kind: kind, Status: StepStatusWaitingHuman}, "waiting_human", nil
		}
		port := "approve"
		if opts.HumanChoice == "review" {
			port = "review"
		} else if opts.HumanChoice == "stop" {
			return StepOutput{NodeID: node.ID, Kind: kind, Status: StepStatusFailed, Error: "stopped by user"}, "", fmt.Errorf("workflow stopped")
		}
		return StepOutput{NodeID: node.ID, Kind: kind, Status: StepStatusPassed}, port, nil
	case kind == "control.condition":
		return e.runCondition(node, vars)
	case kind == "control.foreach_issue":
		return e.runForEachIssue(ctx, st, node, opts)
	case kind == "control.parallel_rollup":
		return e.runParallelRollup(st, node, vars)
	case kind == "connector.mcp_tool":
		return e.runMCPTool(ctx, node, opts)
	case kind == "connector.app_cli":
		return e.runCLI(ctx, node, vars, opts)
	case kind == "connector.http_request":
		return e.runHTTP(ctx, node, vars)
	case kind == "connector.cross_repo":
		return e.runCrossRepo(st, node, opts)
	case kind == "connector.notify":
		return e.runNotify(ctx, node, opts)
	case kind == "sandbox.unkernel":
		return e.runSandbox(ctx, node, opts)
	default:
		payload, _ := json.Marshal(map[string]string{"kind": kind, "status": "noop"})
		return StepOutput{NodeID: node.ID, Kind: kind, Status: StepStatusPassed, Payload: payload}, "out", nil
	}
}

func (e *WorkflowEngine) runTrigger(ctx context.Context, st *workflowExecState, node flowcatalog.PresetNode, opts WorkflowRunOptions) (StepOutput, string, error) {
	kind := strings.TrimSpace(node.Kind)
	issueID := strings.TrimSpace(opts.IssueID)
	if kind == "trigger.issue_ready" && issueID == "" && strings.TrimSpace(opts.RepoPath) != "" {
		db, err := issuestore.Open(ctx, opts.RepoPath)
		if err != nil {
			return StepOutput{NodeID: node.ID, Kind: kind, Status: StepStatusFailed, Error: err.Error()}, "", err
		}
		ready, rerr := db.Ready(ctx)
		_ = db.Close()
		if rerr != nil {
			return StepOutput{NodeID: node.ID, Kind: kind, Status: StepStatusFailed, Error: rerr.Error()}, "", rerr
		}
		if len(ready) == 0 {
			err := errors.New("fabrik: no ready issues found (select an issue or create one first)")
			return StepOutput{NodeID: node.ID, Kind: kind, Status: StepStatusFailed, Error: err.Error()}, "", err
		}
		issueID = ready[0].ID
		b, _ := json.Marshal(map[string]string{"id": issueID})
		st.mu.Lock()
		st.opts.IssueID = issueID
		st.vars["trigger.issue"] = b
		st.mu.Unlock()
	}
	payload, _ := json.Marshal(map[string]string{"repo_path": opts.RepoPath, "issue_id": issueID, "kind": kind})
	stdout := fmt.Sprintf("Triggered %s on %s", kind, opts.RepoPath)
	if issueID != "" {
		stdout += fmt.Sprintf(" (issue %s)", issueID)
	}
	return StepOutput{NodeID: node.ID, Kind: kind, Status: StepStatusPassed, Payload: payload, Stdout: stdout}, "out", nil
}

func (e *WorkflowEngine) runSubagent(ctx context.Context, node flowcatalog.PresetNode, vars map[string]json.RawMessage, opts WorkflowRunOptions) (StepOutput, string, error) {
	userPrompt, _ := node.Config["prompt"].(string)
	if strings.TrimSpace(userPrompt) == "" && strings.TrimSpace(node.Description) != "" {
		userPrompt = node.Description
	}
	prompt, err := CompileSubagentPrompt(node.Kind, node.Skills, vars, userPrompt)
	if err != nil {
		return StepOutput{NodeID: node.ID, Kind: node.Kind, Status: StepStatusFailed, Error: err.Error()}, "", err
	}
	dryRun, _ := node.Config["dry_run"].(bool)
	if e.SubagentRunner != nil && !dryRun && !opts.DryRun {
		out, err := e.SubagentRunner(ctx, SubagentRunRequest{
			RunID:          opts.RunID,
			Node:           node,
			RepoPath:       opts.RepoPath,
			IssueID:        opts.IssueID,
			CompiledPrompt: prompt,
		})
		if out.NodeID == "" {
			out.NodeID = node.ID
		}
		if out.Kind == "" {
			out.Kind = node.Kind
		}
		if err != nil {
			out.Status = StepStatusFailed
			if out.Error == "" {
				out.Error = err.Error()
			}
			return out, "", err
		}
		out.Status = StepStatusPassed
		return out, "out", nil
	}
	payload, _ := json.Marshal(map[string]string{"compiled_prompt": prompt})
	return StepOutput{NodeID: node.ID, Kind: node.Kind, Status: StepStatusPassed, Payload: payload}, "out", nil
}

func (e *WorkflowEngine) runGraphExplore(ctx context.Context, node flowcatalog.PresetNode, opts WorkflowRunOptions) (StepOutput, string, error) {
	repo := strings.TrimSpace(opts.RepoPath)
	if repo == "" {
		return StepOutput{NodeID: node.ID, Kind: node.Kind, Status: StepStatusPassed, Stdout: "No repo path; graph explore skipped."}, "out", nil
	}
	db, err := graph.Open(ctx, repo)
	if err != nil {
		// Non-fatal if graph.db isn't built yet.
		payload, _ := json.Marshal(map[string]string{"status": "unavailable", "reason": err.Error()})
		return StepOutput{NodeID: node.ID, Kind: node.Kind, Status: StepStatusPassed, Payload: payload, Stdout: "Graph not indexed (" + err.Error() + "); continuing."}, "out", nil
	}
	defer db.Close()
	query, _ := node.Config["query"].(string)
	if strings.TrimSpace(query) == "" {
		if opts.IssueID != "" {
			query = opts.IssueID
		} else {
			query = "architecture entrypoints"
		}
	}
	budget := configInt(node.Config, "budget", 4000)
	res, err := db.Smart(ctx, query, graph.ReadOpts{Budget: budget})
	if err != nil {
		payload, _ := json.Marshal(map[string]string{"status": "skipped", "reason": err.Error()})
		return StepOutput{NodeID: node.ID, Kind: node.Kind, Status: StepStatusPassed, Payload: payload, Stdout: err.Error()}, "out", nil
	}
	payload, _ := json.Marshal(res)
	return StepOutput{
		NodeID:  node.ID,
		Kind:    node.Kind,
		Status:  StepStatusPassed,
		Payload: payload,
		Stdout:  fmt.Sprintf("Graph smart query %q matched %d nodes", query, len(res.Nodes)),
	}, "out", nil
}

func (e *WorkflowEngine) runWikiOps(ctx context.Context, node flowcatalog.PresetNode, opts WorkflowRunOptions) (StepOutput, string, error) {
	repo := strings.TrimSpace(opts.RepoPath)
	if repo == "" {
		return StepOutput{NodeID: node.ID, Kind: node.Kind, Status: StepStatusFailed, Error: "repo_path required"}, "", fmt.Errorf("wiki_ops: repo_path required")
	}
	op, _ := node.Config["op"].(string)
	op = strings.ToLower(strings.TrimSpace(op))
	if op == "" {
		op = "build"
	}
	outDir, _ := node.Config["out_dir"].(string)
	switch op {
	case "status":
		st, err := wiki.CheckStatus(ctx, nil, repo, outDir)
		if err != nil {
			return StepOutput{NodeID: node.ID, Kind: node.Kind, Status: StepStatusFailed, Error: err.Error()}, "", err
		}
		payload, _ := json.Marshal(st)
		return StepOutput{
			NodeID:  node.ID,
			Kind:    node.Kind,
			Status:  StepStatusPassed,
			Payload: payload,
			Stdout:  fmt.Sprintf("Wiki status: exists=%t stale=%t pages=%d", st.Exists, st.Stale, st.PagesTotal),
		}, "out", nil
	default:
		mode, _ := node.Config["mode"].(string)
		if strings.TrimSpace(mode) == "" || strings.EqualFold(mode, "auto") {
			mode = "deterministic"
		}
		fresh, _ := node.Config["fresh"].(bool)
		site := true
		if rawSite, ok := node.Config["site"].(bool); ok {
			site = rawSite
		}
		res, err := wiki.Build(ctx, nil, wiki.BuildOpts{
			RepoPath: repo,
			OutDir:   outDir,
			Mode:     mode,
			Fresh:    fresh,
			Site:     site,
			SiteSet:  true,
		}, nil)
		if err != nil {
			return StepOutput{NodeID: node.ID, Kind: node.Kind, Status: StepStatusFailed, Error: err.Error()}, "", err
		}
		payload, _ := json.Marshal(res)
		return StepOutput{
			NodeID:  node.ID,
			Kind:    node.Kind,
			Status:  StepStatusPassed,
			Payload: payload,
			Stdout:  fmt.Sprintf("Wiki built (%s): %d pages (%d written), %d search chunks", res.ModeUsed, res.PagesTotal, res.PagesWritten, res.IndexedChunks),
		}, "out", nil
	}
}

func (e *WorkflowEngine) runMemoryOps(ctx context.Context, node flowcatalog.PresetNode, opts WorkflowRunOptions) (StepOutput, string, error) {
	op, _ := node.Config["op"].(string)
	op = strings.ToLower(strings.TrimSpace(op))
	if op == "" {
		op = "search"
	}
	switch op {
	case "context":
		res, err := memory.Context(ctx, memory.ContextOptions{Cwd: opts.RepoPath, Limit: 10})
		if err != nil {
			return StepOutput{NodeID: node.ID, Kind: node.Kind, Status: StepStatusFailed, Error: err.Error()}, "", err
		}
		payload, _ := json.Marshal(res)
		return StepOutput{NodeID: node.ID, Kind: node.Kind, Status: StepStatusPassed, Payload: payload, Stdout: fmt.Sprintf("Loaded %d memory observations", len(res.Observations))}, "out", nil
	case "save":
		title, _ := node.Config["title"].(string)
		body, _ := node.Config["body"].(string)
		kind, _ := node.Config["kind"].(string)
		if strings.TrimSpace(title) == "" {
			title = node.Title
		}
		if strings.TrimSpace(body) == "" {
			body = "Recorded by Flow " + opts.RunID
		}
		obs, err := memory.Save(ctx, memory.SaveOptions{Title: title, Body: body, Kind: kind, Cwd: opts.RepoPath})
		if err != nil {
			return StepOutput{NodeID: node.ID, Kind: node.Kind, Status: StepStatusFailed, Error: err.Error()}, "", err
		}
		payload, _ := json.Marshal(obs)
		return StepOutput{NodeID: node.ID, Kind: node.Kind, Status: StepStatusPassed, Payload: payload, Stdout: "Saved observation " + obs.Title}, "out", nil
	default:
		q, _ := node.Config["query"].(string)
		if strings.TrimSpace(q) == "" {
			q = filepath.Base(opts.RepoPath)
		}
		obs, err := memory.Search(ctx, memory.SearchOptions{Query: q, Limit: 10, AllProjects: true})
		if err != nil {
			return StepOutput{NodeID: node.ID, Kind: node.Kind, Status: StepStatusFailed, Error: err.Error()}, "", err
		}
		payload, _ := json.Marshal(obs)
		return StepOutput{NodeID: node.ID, Kind: node.Kind, Status: StepStatusPassed, Payload: payload, Stdout: fmt.Sprintf("Memory search %q returned %d observations", q, len(obs))}, "out", nil
	}
}

func (e *WorkflowEngine) runGitWorktree(ctx context.Context, st *workflowExecState, node flowcatalog.PresetNode, opts WorkflowRunOptions) (StepOutput, string, error) {
	op, _ := node.Config["op"].(string)
	op = strings.ToLower(strings.TrimSpace(op))
	if op == "" {
		op = "create"
	}
	if op == "cleanup" {
		st.mu.Lock()
		wt := st.activeWorktree
		st.activeWorktree = nil
		st.activeRepo = st.opts.RepoPath
		st.mu.Unlock()
		if wt == nil {
			return StepOutput{NodeID: node.ID, Kind: node.Kind, Status: StepStatusPassed, Stdout: "No active flow worktree to clean up."}, "out", nil
		}
		diff, note := wt.finalize(ctx)
		payload, _ := json.Marshal(map[string]string{"note": note, "diff_bytes": strconv.Itoa(len(diff))})
		msg := "Removed temporary worktree"
		if note != "" {
			msg = note
		}
		return StepOutput{NodeID: node.ID, Kind: node.Kind, Status: StepStatusPassed, Payload: payload, Stdout: msg}, "out", nil
	}

	wtID := opts.RunID + "-" + node.ID
	if strings.TrimSpace(wtID) == "-" {
		wtID = "flow-wt"
	}
	wt, err := prepareJobWorktree(ctx, opts.RepoPath, wtID)
	if err != nil {
		return StepOutput{NodeID: node.ID, Kind: node.Kind, Status: StepStatusFailed, Error: err.Error()}, "", err
	}
	st.mu.Lock()
	st.activeWorktree = wt
	st.activeRepo = wt.worktreePath
	b, _ := json.Marshal(wt.worktreePath)
	st.vars["worktree.path"] = b
	st.mu.Unlock()
	payload, _ := json.Marshal(map[string]string{"worktree_path": wt.worktreePath, "branch": wt.branchName})
	return StepOutput{NodeID: node.ID, Kind: node.Kind, Status: StepStatusPassed, Payload: payload, Stdout: "Created clean worktree at " + wt.worktreePath}, "out", nil
}

func (e *WorkflowEngine) runIssueOps(ctx context.Context, node flowcatalog.PresetNode, opts WorkflowRunOptions) (StepOutput, string, error) {
	op, _ := node.Config["op"].(string)
	op = strings.TrimSpace(op)
	if opts.RepoPath == "" {
		return StepOutput{}, "", fmt.Errorf("fabrik: repo path required for issue ops")
	}
	db, err := issuestore.Open(ctx, opts.RepoPath)
	if err != nil {
		return StepOutput{}, "", err
	}
	defer db.Close()
	switch op {
	case "claim":
		if opts.IssueID == "" {
			return StepOutput{}, "", fmt.Errorf("fabrik: issue_id required")
		}
		if _, err := db.Claim(ctx, opts.IssueID, "workflow"); err != nil {
			return StepOutput{}, "", err
		}
	case "close":
		if opts.IssueID == "" {
			return StepOutput{}, "", fmt.Errorf("fabrik: issue_id required")
		}
		reason, _ := node.Config["reason"].(string)
		if _, err := db.CloseIssueBy(ctx, opts.IssueID, reason, "workflow", false); err != nil {
			return StepOutput{}, "", err
		}
	case "note":
		if opts.IssueID == "" {
			return StepOutput{}, "", fmt.Errorf("fabrik: issue_id required")
		}
		reason, _ := node.Config["reason"].(string)
		if strings.TrimSpace(reason) == "" {
			reason = "Updated by Flow " + opts.RunID
		}
		if _, err := db.Note(ctx, opts.IssueID, reason); err != nil {
			return StepOutput{}, "", err
		}
	default:
		return StepOutput{}, "", fmt.Errorf("fabrik: unsupported issue op %q", op)
	}
	payload, _ := json.Marshal(map[string]string{"op": op, "issue_id": opts.IssueID})
	return StepOutput{NodeID: node.ID, Kind: node.Kind, Status: StepStatusPassed, Payload: payload, Stdout: fmt.Sprintf("Issue %s: %s", opts.IssueID, op)}, "out", nil
}

func (e *WorkflowEngine) runQualityGate(ctx context.Context, node flowcatalog.PresetNode, vars map[string]json.RawMessage, opts WorkflowRunOptions) (StepOutput, string, error) {
	if mode, _ := node.Config["mode"].(string); strings.TrimSpace(mode) == "git_hygiene" {
		return RunGitHygieneCheck(ctx, opts.RepoPath, node)
	}

	var cmdLines []string
	if rawCmds, ok := node.Config["commands"].([]any); ok {
		for _, c := range rawCmds {
			if line, ok := c.(string); ok && strings.TrimSpace(line) != "" {
				cmdLines = append(cmdLines, strings.TrimSpace(line))
			}
		}
	} else if strCmds, ok := node.Config["commands"].([]string); ok {
		for _, line := range strCmds {
			if strings.TrimSpace(line) != "" {
				cmdLines = append(cmdLines, strings.TrimSpace(line))
			}
		}
	}

	autoDetect, _ := node.Config["auto_detect"].(bool)
	if len(cmdLines) == 0 && (autoDetect || node.Config["auto_detect"] == nil) {
		profile, _ := node.Config["profile"].(string)
		cmdLines = DetectRepoGateCommands(opts.RepoPath, profile)
	}
	if len(cmdLines) == 0 {
		return StepOutput{NodeID: node.ID, Kind: node.Kind, Status: StepStatusPassed, Stdout: "No matching stack gates detected for " + opts.RepoPath}, "pass", nil
	}

	var strVars map[string]string
	b, _ := json.Marshal(vars)
	_ = json.Unmarshal(b, &strVars)

	var stdoutBuf, stderrBuf strings.Builder
	for _, line := range cmdLines {
		stdoutBuf.WriteString("$ " + line + "\n")
		res, err := connectors.RunShell(ctx, connectors.ShellRequest{
			Dir:     opts.RepoPath,
			Command: line,
			Vars:    flatVars(strVars),
		})
		if res.Stdout != "" {
			stdoutBuf.WriteString(res.Stdout)
			if !strings.HasSuffix(res.Stdout, "\n") {
				stdoutBuf.WriteByte('\n')
			}
		}
		if res.Stderr != "" {
			stderrBuf.WriteString(res.Stderr)
			if !strings.HasSuffix(res.Stderr, "\n") {
				stderrBuf.WriteByte('\n')
			}
		}
		if err != nil {
			return StepOutput{
				NodeID: node.ID, Kind: node.Kind, Status: StepStatusFailed,
				Stdout: stdoutBuf.String(), Stderr: stderrBuf.String(), Error: err.Error(),
			}, "fail", err
		}
		if res.ExitCode != 0 {
			err = fmt.Errorf("gate command %q failed (exit %d)", line, res.ExitCode)
			return StepOutput{
				NodeID: node.ID, Kind: node.Kind, Status: StepStatusFailed,
				ExitCode: res.ExitCode, Stdout: stdoutBuf.String(), Stderr: stderrBuf.String(), Error: err.Error(),
			}, "fail", err
		}
	}
	payload, _ := json.Marshal(map[string]any{"commands": cmdLines})
	return StepOutput{
		NodeID:  node.ID,
		Kind:    node.Kind,
		Status:  StepStatusPassed,
		Payload: payload,
		Stdout:  strings.TrimSpace(stdoutBuf.String()),
		Stderr:  strings.TrimSpace(stderrBuf.String()),
	}, "pass", nil
}

func (e *WorkflowEngine) runCondition(node flowcatalog.PresetNode, vars map[string]json.RawMessage) (StepOutput, string, error) {
	field, _ := node.Config["field"].(string)
	op, _ := node.Config["op"].(string)
	expected, _ := node.Config["value"].(string)
	op = strings.ToLower(strings.TrimSpace(op))
	if op == "" {
		op = "nonempty"
	}

	rawVal := lookupVarString(vars, strings.TrimSpace(field))
	matched := false
	switch op {
	case "exit_zero":
		matched = rawVal == "0" || rawVal == ""
	case "equals":
		matched = rawVal == expected
	case "contains":
		matched = expected != "" && strings.Contains(rawVal, expected)
	default:
		matched = strings.TrimSpace(rawVal) != ""
	}
	port := "false"
	if matched {
		port = "true"
	}
	payload, _ := json.Marshal(map[string]any{"field": field, "op": op, "actual": rawVal, "matched": matched})
	return StepOutput{NodeID: node.ID, Kind: node.Kind, Status: StepStatusPassed, Payload: payload, Stdout: fmt.Sprintf("Condition %s (%s) -> %s", field, op, port)}, port, nil
}

func lookupVarString(vars map[string]json.RawMessage, key string) string {
	if key == "" {
		return ""
	}
	if raw, ok := vars[key]; ok {
		var s string
		if json.Unmarshal(raw, &s) == nil {
			return s
		}
		return string(raw)
	}
	// Support steps.<nodeId>.<field>
	if strings.HasPrefix(key, "steps.") {
		parts := strings.SplitN(key, ".", 3)
		if len(parts) == 3 {
			if raw, ok := vars["steps."+parts[1]]; ok {
				var m map[string]any
				if json.Unmarshal(raw, &m) == nil {
					if v, exists := m[parts[2]]; exists {
						return fmt.Sprint(v)
					}
				}
			}
		}
	}
	return ""
}

func (e *WorkflowEngine) runParallelRollup(st *workflowExecState, node flowcatalog.PresetNode, vars map[string]json.RawMessage) (StepOutput, string, error) {
	st.mu.Lock()
	incoming := append([]edgeOut(nil), st.forwardIn[node.ID]...)
	st.mu.Unlock()

	merged := make(map[string]json.RawMessage)
	var summary strings.Builder
	for _, ed := range incoming {
		k := "steps." + ed.from
		if raw, ok := vars[k]; ok {
			merged[ed.from] = raw
			var step StepOutput
			if json.Unmarshal(raw, &step) == nil {
				summary.WriteString(fmt.Sprintf("[%s] %s\n", ed.from, step.Status))
				if strings.TrimSpace(step.Stdout) != "" {
					summary.WriteString(strings.TrimSpace(step.Stdout) + "\n")
				}
			}
		}
	}
	payload, _ := json.Marshal(merged)
	return StepOutput{
		NodeID:  node.ID,
		Kind:    node.Kind,
		Status:  StepStatusPassed,
		Payload: payload,
		Stdout:  strings.TrimSpace(summary.String()),
	}, "out", nil
}

func (e *WorkflowEngine) runForEachIssue(ctx context.Context, st *workflowExecState, node flowcatalog.PresetNode, opts WorkflowRunOptions) (StepOutput, string, error) {
	if strings.TrimSpace(opts.RepoPath) == "" {
		return StepOutput{NodeID: node.ID, Kind: node.Kind, Status: StepStatusFailed, Error: "repo path required for foreach_issue"}, "", errors.New("fabrik: repo path required for foreach_issue")
	}
	db, err := issuestore.Open(ctx, opts.RepoPath)
	if err != nil {
		return StepOutput{NodeID: node.ID, Kind: node.Kind, Status: StepStatusFailed, Error: err.Error()}, "", err
	}
	ready, err := db.Ready(ctx)
	_ = db.Close()
	if err != nil {
		return StepOutput{NodeID: node.ID, Kind: node.Kind, Status: StepStatusFailed, Error: err.Error()}, "", err
	}

	wantKind, _ := node.Config["kind"].(string)
	wantKind = strings.TrimSpace(wantKind)
	_, hasMaxPrio := node.Config["max_priority"]
	maxPrio := configInt(node.Config, "max_priority", 4)
	maxItems := configInt(node.Config, "max_items", 10)
	if maxItems <= 0 {
		maxItems = 10
	}

	var matched []issuestore.Issue
	var ids []string
	for _, iss := range ready {
		if wantKind != "" && !strings.EqualFold(iss.Kind, wantKind) {
			continue
		}
		if hasMaxPrio && iss.Priority > maxPrio {
			continue
		}
		matched = append(matched, iss)
		ids = append(ids, iss.ID)
		if len(matched) >= maxItems {
			break
		}
	}

	bIssues, _ := json.Marshal(matched)
	st.mu.Lock()
	st.vars["foreach.issues"] = bIssues
	if strings.TrimSpace(st.opts.IssueID) == "" && len(ids) > 0 {
		st.opts.IssueID = ids[0]
		bFirst, _ := json.Marshal(map[string]string{"id": ids[0]})
		st.vars["trigger.issue"] = bFirst
	}
	st.mu.Unlock()

	mode, _ := node.Config["mode"].(string)
	if strings.EqualFold(strings.TrimSpace(mode), "iterate") && len(ids) > 0 {
		subDef, downIDs := downstreamSubgraph(st.def, node.ID)
		if len(subDef.Nodes) > 0 {
			type iterResult struct {
				IssueID string `json:"issue_id"`
				OK      bool   `json:"ok"`
				Error   string `json:"error,omitempty"`
			}
			var results []iterResult
			var firstErr error
			for _, id := range ids {
				subOpts := opts
				subOpts.IssueID = id
				subOpts.ResumeNode = ""
				subOpts.HumanChoice = ""
				subErr := e.Run(ctx, subDef, subOpts)
				res := iterResult{IssueID: id, OK: subErr == nil}
				if subErr != nil {
					res.Error = subErr.Error()
					if firstErr == nil {
						firstErr = subErr
					}
				}
				results = append(results, res)
			}
			st.mu.Lock()
			for _, did := range downIDs {
				st.nodeDone[did] = true
			}
			st.mu.Unlock()

			payload, _ := json.Marshal(map[string]any{"count": len(ids), "issue_ids": ids, "results": results})
			if firstErr != nil {
				return StepOutput{NodeID: node.ID, Kind: node.Kind, Status: StepStatusFailed, Payload: payload, Error: firstErr.Error()}, "", firstErr
			}
			return StepOutput{NodeID: node.ID, Kind: node.Kind, Status: StepStatusPassed, Payload: payload, Stdout: fmt.Sprintf("Iterated %d ready issue(s)", len(ids))}, "out", nil
		}
	}

	payload, _ := json.Marshal(map[string]any{"count": len(ids), "issue_ids": ids, "issues": matched})
	return StepOutput{
		NodeID:  node.ID,
		Kind:    node.Kind,
		Status:  StepStatusPassed,
		Payload: payload,
		Stdout:  fmt.Sprintf("Collected %d ready issue(s)", len(ids)),
	}, "out", nil
}

func downstreamSubgraph(def WorkflowDefinition, rootID string) (WorkflowDefinition, []string) {
	adj := make(map[string][]flowcatalog.PresetEdge)
	for _, ed := range def.Edges {
		adj[ed.From] = append(adj[ed.From], ed)
	}
	seen := map[string]bool{}
	var q []string
	for _, ed := range adj[rootID] {
		if ed.To != rootID && !seen[ed.To] {
			seen[ed.To] = true
			q = append(q, ed.To)
		}
	}
	for len(q) > 0 {
		cur := q[0]
		q = q[1:]
		for _, ed := range adj[cur] {
			if ed.To != rootID && !seen[ed.To] {
				seen[ed.To] = true
				q = append(q, ed.To)
			}
		}
	}
	var subNodes []flowcatalog.PresetNode
	var downIDs []string
	for _, n := range def.Nodes {
		if seen[n.ID] {
			subNodes = append(subNodes, n)
			downIDs = append(downIDs, n.ID)
		}
	}
	var subEdges []flowcatalog.PresetEdge
	for _, ed := range def.Edges {
		if seen[ed.From] && seen[ed.To] {
			subEdges = append(subEdges, ed)
		}
	}
	return WorkflowDefinition{
		ID:    def.ID + "-iter",
		Slug:  def.Slug + "-iter",
		Title: def.Title,
		Nodes: subNodes,
		Edges: subEdges,
	}, downIDs
}

func (e *WorkflowEngine) runMCPTool(ctx context.Context, node flowcatalog.PresetNode, opts WorkflowRunOptions) (StepOutput, string, error) {
	serverName, _ := node.Config["server"].(string)
	toolName, _ := node.Config["tool"].(string)
	if strings.TrimSpace(serverName) == "" || strings.TrimSpace(toolName) == "" {
		return StepOutput{NodeID: node.ID, Kind: node.Kind, Status: StepStatusFailed, Error: "mcp_tool requires server and tool config"}, "", errors.New("fabrik: mcp_tool requires server and tool")
	}
	srv, err := connectors.FindServer(opts.RepoPath, serverName)
	if err != nil {
		return StepOutput{NodeID: node.ID, Kind: node.Kind, Status: StepStatusFailed, Error: err.Error()}, "", err
	}
	args, _ := node.Config["args"].(map[string]any)
	if args == nil {
		if rawArgs, ok := node.Config["args"].(string); ok && strings.TrimSpace(rawArgs) != "" {
			var parsed map[string]any
			if jerr := json.Unmarshal([]byte(rawArgs), &parsed); jerr != nil {
				return StepOutput{NodeID: node.ID, Kind: node.Kind, Status: StepStatusFailed, Error: "invalid mcp_tool args JSON: " + jerr.Error()}, "", jerr
			}
			args = parsed
		}
	}
	res, err := connectors.CallTool(ctx, srv, toolName, args)
	if err != nil {
		return StepOutput{NodeID: node.ID, Kind: node.Kind, Status: StepStatusFailed, Error: err.Error()}, "", err
	}
	payload, _ := json.Marshal(res)
	var textBuf strings.Builder
	for _, c := range res.Content {
		if c.Text != "" {
			textBuf.WriteString(c.Text + "\n")
		}
	}
	out := StepOutput{
		NodeID:  node.ID,
		Kind:    node.Kind,
		Status:  StepStatusPassed,
		Payload: payload,
		Stdout:  strings.TrimSpace(textBuf.String()),
	}
	if res.IsError {
		out.Status = StepStatusFailed
		out.Error = out.Stdout
		return out, "", errors.New("mcp tool returned error")
	}
	return out, "out", nil
}

func (e *WorkflowEngine) runCrossRepo(st *workflowExecState, node flowcatalog.PresetNode, opts WorkflowRunOptions) (StepOutput, string, error) {
	target, _ := node.Config["repo_path"].(string)
	nextRepo, err := connectors.CrossRepoPath(opts.RepoPath, target)
	if err != nil {
		return StepOutput{NodeID: node.ID, Kind: node.Kind, Status: StepStatusFailed, Error: err.Error()}, "", err
	}
	st.mu.Lock()
	st.activeRepo = nextRepo
	st.mu.Unlock()
	payload, _ := json.Marshal(map[string]string{"repo_path": nextRepo})
	return StepOutput{NodeID: node.ID, Kind: node.Kind, Status: StepStatusPassed, Payload: payload, Stdout: "Switched repo to " + nextRepo}, "out", nil
}

func (e *WorkflowEngine) runNotify(ctx context.Context, node flowcatalog.PresetNode, opts WorkflowRunOptions) (StepOutput, string, error) {
	title, _ := node.Config["title"].(string)
	message, _ := node.Config["message"].(string)
	level, _ := node.Config["level"].(string)
	if strings.TrimSpace(title) == "" {
		title = node.Title
	}
	if strings.TrimSpace(message) == "" {
		message = node.Description
	}
	ev := WorkflowNotifyEvent{
		RunID:    opts.RunID,
		NodeID:   node.ID,
		Title:    title,
		Message:  message,
		Level:    level,
		RepoPath: opts.RepoPath,
	}
	if e.Notify != nil {
		e.Notify(ctx, ev)
	}
	payload, _ := json.Marshal(ev)
	return StepOutput{
		NodeID:  node.ID,
		Kind:    node.Kind,
		Status:  StepStatusPassed,
		Payload: payload,
		Stdout:  fmt.Sprintf("%s: %s", title, message),
	}, "out", nil
}

func flatVars(nested map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range nested {
		out[k] = v
	}
	return out
}

func configInt(cfg map[string]any, key string, fallback int) int {
	if cfg == nil {
		return fallback
	}
	switch v := cfg[key].(type) {
	case int:
		return v
	case int64:
		return int(v)
	case float64:
		return int(v)
	case string:
		if parsed, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
			return parsed
		}
	}
	return fallback
}

func (e *WorkflowEngine) runCLI(ctx context.Context, node flowcatalog.PresetNode, vars map[string]json.RawMessage, opts WorkflowRunOptions) (StepOutput, string, error) {
	cmd, _ := node.Config["command"].(string)
	var strVars map[string]string
	b, _ := json.Marshal(vars)
	_ = json.Unmarshal(b, &strVars)
	res, err := connectors.RunShell(ctx, connectors.ShellRequest{Dir: opts.RepoPath, Command: cmd, Vars: flatVars(strVars)})
	out := StepOutput{NodeID: node.ID, Kind: node.Kind, ExitCode: res.ExitCode, Stdout: res.Stdout, Stderr: res.Stderr}
	if err != nil {
		out.Status = StepStatusFailed
		out.Error = err.Error()
		return out, "", err
	}
	if res.ExitCode != 0 {
		out.Status = StepStatusFailed
		out.Error = fmt.Sprintf("exit %d", res.ExitCode)
		return out, "", fmt.Errorf("exit %d", res.ExitCode)
	}
	out.Status = StepStatusPassed
	return out, "out", nil
}

func (e *WorkflowEngine) runHTTP(ctx context.Context, node flowcatalog.PresetNode, vars map[string]json.RawMessage) (StepOutput, string, error) {
	method, _ := node.Config["method"].(string)
	url, _ := node.Config["url"].(string)
	res, err := connectors.RunHTTP(ctx, connectors.HTTPRequest{Method: method, URL: url})
	out := StepOutput{NodeID: node.ID, Kind: node.Kind, ExitCode: res.StatusCode, Stdout: res.Body}
	if err != nil {
		out.Status = StepStatusFailed
		out.Error = err.Error()
		return out, "", err
	}
	out.Status = StepStatusPassed
	return out, "out", nil
}

func (e *WorkflowEngine) runSandbox(ctx context.Context, node flowcatalog.PresetNode, opts WorkflowRunOptions) (StepOutput, string, error) {
	if e.Fallback {
		return StepOutput{NodeID: node.ID, Kind: node.Kind, Status: StepStatusSkipped, Error: "sandbox skipped (headless)"}, "out", nil
	}
	stepID := node.ID + "-sandbox"
	res, err := e.Sandbox.Run(ctx, SandboxExecRequest{
		RunID:    opts.RunID,
		StepID:   stepID,
		NodeID:   node.ID,
		RepoPath: opts.RepoPath,
		Config:   node.Config,
	})
	out := StepOutput{NodeID: node.ID, Kind: node.Kind, ExitCode: res.ExitCode, Stdout: res.Stdout, Stderr: res.Stderr}
	if err != nil {
		out.Status = StepStatusFailed
		out.Error = err.Error()
		return out, "", err
	}
	out.Status = StepStatusPassed
	return out, "out", nil
}

// LoadWorkflowDefinition decodes a stored workflow row.
func LoadWorkflowDefinition(w canvasstore.Workflow) (WorkflowDefinition, error) {
	var def WorkflowDefinition
	if err := json.Unmarshal([]byte(w.DefinitionJSON), &def); err != nil {
		return WorkflowDefinition{}, err
	}
	return def, nil
}

// DefaultRepoPath resolves repo path for runs.
func DefaultRepoPath(start string) string {
	if root, ok := store.RepoRoot(start); ok {
		return root
	}
	if start != "" {
		return start
	}
	cwd, _ := os.Getwd()
	return cwd
}
