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
	OnLog          func(WorkflowLogChunk)
	Sandbox        *SandboxBridge
	SubagentRunner SubagentRunner
	WikiRunner     func(ctx context.Context, req WikiOpRequest) (StepOutput, error)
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
	id      string
	from    string
	to      string
	port    string
	toPort  string
	isRetry bool
}

type workflowExecState struct {
	terminalErr    error
	edgeState      map[string]int
	nodes          map[string]flowcatalog.PresetNode
	outs           map[string][]edgeOut
	forwardIn      map[string][]edgeOut
	nodeDone       map[string]bool
	vars           map[string]json.RawMessage
	attempts       map[string]int
	activeWorktree *jobWorktree
	activeRepo     string
	opts           WorkflowRunOptions
	def            WorkflowDefinition
	mu             sync.Mutex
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
	if def.TimeoutSec > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, time.Duration(def.TimeoutSec)*time.Second)
		defer cancel()
	}

	st := newWorkflowExecState(def, opts)
	defer func() {
		if st.activeWorktree != nil {
			_, _ = st.activeWorktree.finalize(ctx)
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
	nodes, outs, forwardIn, edgeState := buildWorkflowGraph(def)
	return &workflowExecState{
		def:        def,
		opts:       opts,
		nodes:      nodes,
		outs:       outs,
		forwardIn:  forwardIn,
		edgeState:  edgeState,
		nodeDone:   make(map[string]bool, len(def.Nodes)),
		vars:       buildWorkflowVars(def, opts),
		attempts:   make(map[string]int),
		activeRepo: strings.TrimSpace(opts.RepoPath),
	}
}

// buildWorkflowGraph indexes nodes and edges, separating forward from retry edges.
func buildWorkflowGraph(def WorkflowDefinition) (
	nodes map[string]flowcatalog.PresetNode,
	outs map[string][]edgeOut,
	forwardIn map[string][]edgeOut,
	edgeState map[string]int,
) {
	nodes = make(map[string]flowcatalog.PresetNode, len(def.Nodes))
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

	outs = make(map[string][]edgeOut)
	forwardIn = make(map[string][]edgeOut)
	edgeState = make(map[string]int)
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
		if !isRetry {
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
	return nodes, outs, forwardIn, edgeState
}

// buildWorkflowVars marshals run, env, inputs and trigger data into the run var table.
func buildWorkflowVars(def WorkflowDefinition, opts WorkflowRunOptions) map[string]json.RawMessage {
	vars := map[string]json.RawMessage{}
	if b, merr := json.Marshal(map[string]string{
		"id":            opts.RunID,
		"workflow_slug": def.Slug,
	}); merr == nil {
		vars["run"] = b
	}
	if len(def.Env) > 0 {
		if b, merr := json.Marshal(def.Env); merr == nil {
			vars["env"] = b
		}
	}
	if inputsMap := collectWorkflowInputs(def, opts.Inputs); len(inputsMap) > 0 {
		if b, merr := json.Marshal(inputsMap); merr == nil {
			vars["inputs"] = b
		}
	}
	triggerMap := map[string]any{}
	for k, v := range opts.TriggerPayload {
		triggerMap[k] = v
	}
	if opts.TriggerKind != "" {
		triggerMap["kind"] = opts.TriggerKind
	}
	if opts.TriggerRef != "" {
		triggerMap["ref"] = opts.TriggerRef
	}
	repo := strings.TrimSpace(opts.RepoPath)
	if repo != "" {
		triggerMap["repo"] = repo
		if b, merr := json.Marshal(map[string]string{"repo_path": repo}); merr == nil {
			vars["trigger.repo"] = b
		}
	}
	if opts.IssueID != "" {
		triggerMap["issue_id"] = opts.IssueID
		if b, merr := json.Marshal(map[string]string{"id": opts.IssueID}); merr == nil {
			vars["trigger.issue"] = b
		}
	}
	if len(triggerMap) > 0 {
		if b, merr := json.Marshal(triggerMap); merr == nil {
			vars["trigger"] = b
		}
	}
	return vars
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
			if anyTaken || shouldRunSkippedBranch(n, st.vars, st.terminalErr != nil) {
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

func (e *WorkflowEngine) executeBatch(ctx context.Context, st *workflowExecState,
	ready []flowcatalog.PresetNode) error {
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

func (e *WorkflowEngine) executeSingleNode(ctx context.Context, st *workflowExecState,
	node flowcatalog.PresetNode) error {
	skipped, err := e.maybeSkipByCondition(st, node)
	if err != nil {
		return err
	}
	if skipped {
		return nil
	}
	attempt := st.nextAttempt(node.ID)
	nodeCtx := ctx
	if node.TimeoutSec > 0 {
		var cancel context.CancelFunc
		nodeCtx, cancel = context.WithTimeout(ctx, time.Duration(node.TimeoutSec)*time.Second)
		defer cancel()
	}
	out, port, runErr := e.runNodeWithTelemetry(nodeCtx, st, node, attempt)
	st.mu.Lock()
	st.nodeDone[node.ID] = true
	if b, merr := json.Marshal(out); merr == nil {
		st.vars["steps."+node.ID] = b
	}
	st.mu.Unlock()

	if port == "waiting_human" {
		if strings.TrimSpace(st.opts.HumanChoice) == "" {
			return fmt.Errorf("fabrik: workflow paused at human CTA node %s", node.ID)
		}
	}

	if port == "__skip__" {
		st.mu.Lock()
		st.resolveOutgoingLocked(node.ID, "__skip__")
		st.mu.Unlock()
		return nil
	}

	// Retry loop handling for quality gates or review branches.
	if runErr != nil {
		if node.ContinueOnError {
			st.mu.Lock()
			outPort := port
			if outPort == "" {
				outPort = "out"
			}
			st.resolveOutgoingLocked(node.ID, outPort)
			st.mu.Unlock()
			return nil
		}
		return e.routeNodeFailure(ctx, st, node, port, attempt, runErr)
	}

	st.mu.Lock()
	st.resolveOutgoingLocked(node.ID, port)
	st.mu.Unlock()
	return nil
}

// maybeSkipByCondition evaluates node.If and, when false, marks the node skipped
// and routes the __skip__ port. It reports whether the node was skipped.
func (e *WorkflowEngine) maybeSkipByCondition(st *workflowExecState, node flowcatalog.PresetNode) (bool, error) {
	if strings.HasPrefix(strings.TrimSpace(node.Kind), "trigger.") || strings.TrimSpace(node.If) == "" {
		return false, nil
	}
	st.mu.Lock()
	varsSnap := copyVarsMap(st.vars)
	hasFailed := st.terminalErr != nil
	st.mu.Unlock()
	ok, err := EvaluateIf(node.If, varsSnap, hasFailed)
	if err != nil {
		return false, err
	}
	if ok {
		return false, nil
	}
	st.mu.Lock()
	st.nodeDone[node.ID] = true
	out := StepOutput{
		NodeID: node.ID, Kind: node.Kind, Status: StepStatusSkipped,
		Stdout: "Skipped by condition: " + node.If,
	}
	if b, merr := json.Marshal(out); merr == nil {
		st.vars["steps."+node.ID] = b
	}
	st.resolveOutgoingLocked(node.ID, "__skip__")
	st.mu.Unlock()
	if e.Emit != nil {
		e.Emit(WorkflowEvent{
			RunID: st.opts.RunID, NodeID: node.ID, NodeKind: node.Kind,
			Title: node.Title, Status: StepStatusSkipped, Output: out,
		})
	}
	return true, nil
}

// routeNodeFailure handles retry chains and terminal fail branches for a failed node.
// A nil return means the failure was absorbed (retry, fail branch, or fallback).
func (e *WorkflowEngine) routeNodeFailure(ctx context.Context, st *workflowExecState, node flowcatalog.PresetNode,
	port string, attempt int, runErr error) error {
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
func (e *WorkflowEngine) runRetryChain(ctx context.Context, st *workflowExecState, gateNode flowcatalog.PresetNode,
	startEdge edgeOut) error {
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
			b := marshalPayload(out)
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
		b := marshalPayload(out)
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

func (e *WorkflowEngine) runNodeWithTelemetry(ctx context.Context, st *workflowExecState, node flowcatalog.PresetNode,
	attempt int) (StepOutput, string, error) {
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

func (e *WorkflowEngine) execNode(ctx context.Context, st *workflowExecState, node flowcatalog.PresetNode,
	vars map[string]json.RawMessage, opts WorkflowRunOptions) (StepOutput, string, error) {
	kind := strings.TrimSpace(node.Kind)
	switch {
	case strings.HasPrefix(kind, "trigger."):
		return e.runTrigger(ctx, st, node, opts)
	case strings.HasPrefix(kind, "subagent."):
		return e.runSubagent(ctx, node, vars, opts)
	case kind == "fabrik.graph_explore":
		return e.runGraphExplore(ctx, node, vars, opts)
	case kind == "fabrik.wiki_ops":
		return e.runWikiOps(ctx, node, vars, opts)
	case kind == "fabrik.issue_ops":
		return e.runIssueOps(ctx, st, node, vars, opts)
	case kind == "fabrik.memory_ops":
		return e.runMemoryOps(ctx, node, vars, opts)
	case kind == "fabrik.git_worktree":
		return e.runGitWorktree(ctx, st, node, opts)
	case kind == "control.quality_gate":
		return e.runQualityGate(ctx, node, vars, opts)
	case kind == "control.human_cta":
		return runHumanCTA(node, kind, opts)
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
		return e.runNotify(ctx, node, vars, opts)
	case kind == "sandbox.unkernel":
		return e.runSandbox(ctx, node, opts)
	default:
		payload, merr := json.Marshal(map[string]string{"kind": kind, "status": "noop"})
		if merr != nil {
			return StepOutput{NodeID: node.ID, Kind: kind, Status: StepStatusFailed, Error: merr.Error()}, "", merr
		}
		return StepOutput{NodeID: node.ID, Kind: kind, Status: StepStatusPassed, Payload: payload}, "out", nil
	}
}

// runHumanCTA resolves a control.human_cta node from the operator's choice.
func runHumanCTA(node flowcatalog.PresetNode, kind string, opts WorkflowRunOptions) (StepOutput, string, error) {
	if strings.TrimSpace(opts.HumanChoice) == "" {
		return StepOutput{NodeID: node.ID, Kind: kind, Status: StepStatusWaitingHuman}, "waiting_human", nil
	}
	port := "approve"
	switch opts.HumanChoice {
	case "review":
		port = "review"
	case "stop":
		return StepOutput{NodeID: node.ID, Kind: kind, Status: StepStatusFailed, Error: "stopped by user"},
			"", fmt.Errorf("workflow stopped")
	}
	return StepOutput{NodeID: node.ID, Kind: kind, Status: StepStatusPassed}, port, nil
}

func (e *WorkflowEngine) runTrigger(ctx context.Context, st *workflowExecState, node flowcatalog.PresetNode,
	opts WorkflowRunOptions) (StepOutput, string, error) {
	kind := strings.TrimSpace(node.Kind)
	if !triggerNodeMatchesRun(node, opts) {
		return StepOutput{
			NodeID: node.ID,
			Kind:   kind,
			Status: StepStatusSkipped,
			Stdout: fmt.Sprintf("Skipped non-matching trigger %s", kind),
		}, "__skip__", nil
	}
	issueID := strings.TrimSpace(opts.IssueID)
	if kind == "trigger.issue_ready" && issueID == "" && strings.TrimSpace(opts.RepoPath) != "" {
		resolved, rerr := resolveReadyIssue(ctx, st, opts.RepoPath)
		if rerr != nil {
			return StepOutput{NodeID: node.ID, Kind: kind, Status: StepStatusFailed, Error: rerr.Error()}, "", rerr
		}
		issueID = resolved
	}
	payloadData := map[string]any{
		"repo_path": opts.RepoPath,
		"issue_id":  issueID,
		"kind":      kind,
	}
	if len(opts.TriggerPayload) > 0 {
		payloadData["event"] = opts.TriggerPayload
	}
	if len(opts.Inputs) > 0 {
		payloadData["inputs"] = opts.Inputs
	}
	payload, merr := json.Marshal(payloadData)
	if merr != nil {
		return StepOutput{NodeID: node.ID, Kind: kind, Status: StepStatusFailed, Error: merr.Error()}, "", merr
	}
	stdout := fmt.Sprintf("Triggered %s on %s", kind, opts.RepoPath)
	if opts.TriggerKind != "" && opts.TriggerKind != kind {
		stdout = fmt.Sprintf("Triggered %s via %s on %s", kind, opts.TriggerKind, opts.RepoPath)
	}
	if issueID != "" {
		stdout += fmt.Sprintf(" (issue %s)", issueID)
	}
	return StepOutput{NodeID: node.ID, Kind: kind, Status: StepStatusPassed, Payload: payload, Stdout: stdout}, "out", nil
}

// resolveReadyIssue picks the first ready issue and records it on the run state.
func resolveReadyIssue(ctx context.Context, st *workflowExecState, repoPath string) (string, error) {
	db, err := issuestore.Open(ctx, repoPath)
	if err != nil {
		return "", err
	}
	ready, rerr := db.Ready(ctx)
	closeQuiet(db)
	if rerr != nil {
		return "", rerr
	}
	if len(ready) == 0 {
		return "", errors.New("fabrik: no ready issues found (select an issue or create one first)")
	}
	issueID := ready[0].ID
	ib, merr := json.Marshal(map[string]string{"id": issueID})
	if merr != nil {
		return "", merr
	}
	st.mu.Lock()
	st.opts.IssueID = issueID
	st.vars["trigger.issue"] = ib
	st.mu.Unlock()
	return issueID, nil
}

func (e *WorkflowEngine) runSubagent(ctx context.Context, node flowcatalog.PresetNode, vars map[string]json.RawMessage,
	opts WorkflowRunOptions) (StepOutput, string, error) {
	userPrompt := ""
	if up, ok := node.Config["prompt"].(string); ok {
		userPrompt = up
	}
	if strings.TrimSpace(userPrompt) == "" && strings.TrimSpace(node.Description) != "" {
		userPrompt = node.Description
	}
	prompt, err := CompileSubagentPrompt(node.Kind, node.Skills, vars, userPrompt)
	if err != nil {
		return StepOutput{NodeID: node.ID, Kind: node.Kind, Status: StepStatusFailed, Error: err.Error()}, "", err
	}
	dryRun := false
	if dr, ok := node.Config["dry_run"].(bool); ok {
		dryRun = dr
	}
	if e.SubagentRunner != nil && !dryRun && !opts.DryRun {
		return e.invokeSubagentRunner(ctx, node, opts, prompt)
	}
	payload, merr := json.Marshal(map[string]string{"compiled_prompt": prompt})
	if merr != nil {
		return StepOutput{NodeID: node.ID, Kind: node.Kind, Status: StepStatusFailed, Error: merr.Error()}, "", merr
	}
	return StepOutput{NodeID: node.ID, Kind: node.Kind, Status: StepStatusPassed, Payload: payload}, "out", nil
}

// invokeSubagentRunner delegates node execution to the configured subagent runner.
func (e *WorkflowEngine) invokeSubagentRunner(ctx context.Context, node flowcatalog.PresetNode,
	opts WorkflowRunOptions, prompt string) (StepOutput, string, error) {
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

func (e *WorkflowEngine) runGraphExplore(ctx context.Context, node flowcatalog.PresetNode,
	vars map[string]json.RawMessage, opts WorkflowRunOptions) (StepOutput, string, error) {
	failIfMissing := configBool(node.Config, "fail_if_missing")
	repo := strings.TrimSpace(opts.RepoPath)
	if repo == "" {
		if failIfMissing {
			return StepOutput{NodeID: node.ID, Kind: node.Kind, Status: StepStatusFailed, Error: "repo_path required"},
				"", errors.New("graph_explore: repo_path required")
		}
		return StepOutput{NodeID: node.ID, Kind: node.Kind, Status: StepStatusPassed,
			Stdout: "No repo path; graph explore skipped.",
		}, "out", nil
	}
	db, err := graph.Open(ctx, repo)
	if err != nil {
		if failIfMissing {
			return StepOutput{NodeID: node.ID, Kind: node.Kind, Status: StepStatusFailed, Error: err.Error()}, "", err
		}
		payload, merr := json.Marshal(map[string]string{"status": "unavailable", "reason": err.Error()})
		if merr != nil {
			return StepOutput{NodeID: node.ID, Kind: node.Kind, Status: StepStatusFailed, Error: merr.Error()}, "", merr
		}
		return StepOutput{NodeID: node.ID, Kind: node.Kind, Status: StepStatusPassed, Payload: payload,
			Stdout: "Graph not indexed (" + err.Error() + "); continuing.",
		}, "out", nil
	}
	defer closeQuiet(db)
	flat := FlattenVars(vars)
	query := connectors.Interpolate(configString(node.Config, "query"), flat)
	if strings.TrimSpace(query) == "" {
		if opts.IssueID != "" {
			query = opts.IssueID
		} else {
			query = "architecture entrypoints"
		}
	}
	mode := strings.ToLower(strings.TrimSpace(configString(node.Config, "mode")))
	budget := configInt(node.Config, "budget", 4000)
	if mode == "context360" {
		res, cerr := db.Context360(ctx, query, graph.ReadOpts{Budget: budget})
		if cerr != nil {
			payload := marshalPayload(map[string]string{"status": "skipped", "reason": cerr.Error()})
			return StepOutput{NodeID: node.ID, Kind: node.Kind, Status: StepStatusPassed, Payload: payload,
				Stdout: cerr.Error(),
			}, "out", nil
		}
		return StepOutput{
			NodeID:  node.ID,
			Kind:    node.Kind,
			Status:  StepStatusPassed,
			Payload: marshalPayload(res),
			Stdout:  fmt.Sprintf("Graph context360 query %q matched %d nodes, %d edges", query, len(res.Nodes), len(res.Edges)),
		}, "out", nil
	}
	res, err := db.Smart(ctx, query, graph.ReadOpts{Budget: budget})
	if err != nil {
		payload := marshalPayload(map[string]string{"status": "skipped", "reason": err.Error()})
		return StepOutput{NodeID: node.ID, Kind: node.Kind, Status: StepStatusPassed, Payload: payload,
			Stdout: err.Error(),
		}, "out", nil
	}
	payload := marshalPayload(res)
	return StepOutput{
		NodeID:  node.ID,
		Kind:    node.Kind,
		Status:  StepStatusPassed,
		Payload: payload,
		Stdout:  fmt.Sprintf("Graph smart query %q matched %d nodes", query, len(res.Nodes)),
	}, "out", nil
}

func (e *WorkflowEngine) stepLogEmitter(nodeID string, opts WorkflowRunOptions) func(stream, chunk string) {
	if e == nil || e.OnLog == nil {
		return nil
	}
	return func(stream, chunk string) {
		e.OnLog(WorkflowLogChunk{
			RunID:     opts.RunID,
			NodeID:    nodeID,
			Stream:    stream,
			Chunk:     chunk,
			Timestamp: time.Now().UTC().Format(time.RFC3339Nano),
		})
	}
}

func (e *WorkflowEngine) runWikiOps(ctx context.Context, node flowcatalog.PresetNode,
	vars map[string]json.RawMessage, opts WorkflowRunOptions) (StepOutput, string, error) {
	repo := strings.TrimSpace(opts.RepoPath)
	if repo == "" {
		return StepOutput{NodeID: node.ID, Kind: node.Kind, Status: StepStatusFailed, Error: "repo_path required"},
			"", fmt.Errorf("wiki_ops: repo_path required")
	}
	req := e.buildWikiOpRequest(node, opts, vars, repo)
	op, outDir, siteDir := req.Op, req.OutDir, req.SiteDir
	mode, provider, model := req.Mode, req.Provider, req.Model
	if e.WikiRunner != nil {
		return e.runWikiRunner(ctx, node, req)
	}
	switch op {
	case "status":
		st, err := wiki.CheckStatus(ctx, nil, repo, outDir)
		if err != nil {
			return StepOutput{NodeID: node.ID, Kind: node.Kind, Status: StepStatusFailed, Error: err.Error()}, "", err
		}
		payload := marshalPayload(st)
		summary := fmt.Sprintf("Wiki status: exists=%t stale=%t pages=%d", st.Exists, st.Stale, st.PagesTotal)
		if req.FailIfStale && (!st.Exists || st.Stale) {
			return StepOutput{
				NodeID: node.ID, Kind: node.Kind, Status: StepStatusFailed,
				Payload: payload, Stdout: summary, Error: summary,
			}, "", errors.New(summary)
		}
		return StepOutput{
			NodeID: node.ID, Kind: node.Kind, Status: StepStatusPassed, Payload: payload, Stdout: summary,
		}, "out", nil
	case "export_site":
		exported, err := wiki.ExportSiteFromRepo(ctx, nil, repo, outDir, siteDir)
		if err != nil {
			return StepOutput{NodeID: node.ID, Kind: node.Kind, Status: StepStatusFailed, Error: err.Error()}, "", err
		}
		payload := marshalPayload(map[string]string{"site_dir": exported})
		return StepOutput{
			NodeID: node.ID, Kind: node.Kind, Status: StepStatusPassed, Payload: payload,
			Stdout: "Exported GitBook static site to " + exported,
		}, "out", nil
	case "ask":
		return StepOutput{
			NodeID: node.ID, Kind: node.Kind, Status: StepStatusFailed,
			Error: "wiki_ops ask requires ACP synthesizer",
		}, "", errors.New("fabrik: wiki_ops ask requires ACP synthesizer")
	default:
		fallbackMode := mode
		if fallbackMode == "" || fallbackMode == "auto" {
			fallbackMode = "deterministic"
		}
		res, err := wiki.Build(ctx, nil, wiki.BuildOpts{
			RepoPath:    repo,
			OutDir:      outDir,
			Mode:        fallbackMode,
			Provider:    provider,
			Model:       model,
			Concurrency: req.Concurrency,
			Fresh:       req.Fresh,
			Replan:      req.Replan,
			Site:        req.Site,
			SiteSet:     true,
			RootLLMsTxt: req.RootLLMsTxt,
		}, nil)
		if err != nil {
			return StepOutput{NodeID: node.ID, Kind: node.Kind, Status: StepStatusFailed, Error: err.Error()}, "", err
		}
		payload := marshalPayload(res)
		return StepOutput{
			NodeID:  node.ID,
			Kind:    node.Kind,
			Status:  StepStatusPassed,
			Payload: payload,
			Stdout: fmt.Sprintf("Wiki built (%s): %d pages (%d written), %d search chunks",
				res.ModeUsed, res.PagesTotal, res.PagesWritten, res.IndexedChunks),
		}, "out", nil
	}
}

// buildWikiOpRequest interpolates node config into a WikiOpRequest for the runner.
func (e *WorkflowEngine) buildWikiOpRequest(
	node flowcatalog.PresetNode, opts WorkflowRunOptions,
	vars map[string]json.RawMessage, repo string,
) WikiOpRequest {
	flat := FlattenVars(vars)
	interp := func(key string) string {
		return strings.TrimSpace(connectors.Interpolate(configString(node.Config, key), flat))
	}
	op := strings.ToLower(interp("op"))
	if op == "" {
		op = "build"
	}
	site := true
	if rawSite, ok := node.Config["site"].(bool); ok {
		site = rawSite
	}
	return WikiOpRequest{
		Op:          op,
		RepoPath:    repo,
		OutDir:      interp("out_dir"),
		SiteDir:     interp("site_dir"),
		Mode:        strings.ToLower(interp("mode")),
		Provider:    interp("provider"),
		Model:       interp("model"),
		Question:    interp("question"),
		Fresh:       configBool(node.Config, "fresh"),
		Replan:      configBool(node.Config, "replan"),
		Site:        site,
		RootLLMsTxt: configBool(node.Config, "root_llms_txt"),
		FailIfStale: configBool(node.Config, "fail_if_stale"),
		Concurrency: configInt(node.Config, "concurrency", 0),
		OnLog:       e.stepLogEmitter(node.ID, opts),
	}
}

// runWikiRunner delegates a wiki_op to the configured WikiRunner and normalizes its output.
func (e *WorkflowEngine) runWikiRunner(
	ctx context.Context, node flowcatalog.PresetNode, req WikiOpRequest,
) (StepOutput, string, error) {
	out, err := e.WikiRunner(ctx, req)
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

func (e *WorkflowEngine) runMemoryOps(ctx context.Context, node flowcatalog.PresetNode,
	vars map[string]json.RawMessage, opts WorkflowRunOptions) (StepOutput, string, error) {
	flat := FlattenVars(vars)
	op := strings.ToLower(strings.TrimSpace(configString(node.Config, "op")))
	if op == "" {
		op = "search"
	}
	limit := configInt(node.Config, "limit", 10)
	if limit <= 0 {
		limit = 10
	}
	project := strings.TrimSpace(connectors.Interpolate(configString(node.Config, "project"), flat))
	switch op {
	case "context":
		res, err := memory.Context(ctx, memory.ContextOptions{
			Cwd:     opts.RepoPath,
			Project: project,
			Limit:   limit,
		})
		if err != nil {
			return StepOutput{NodeID: node.ID, Kind: node.Kind, Status: StepStatusFailed, Error: err.Error()}, "", err
		}
		payload := marshalPayload(res)
		return StepOutput{NodeID: node.ID, Kind: node.Kind, Status: StepStatusPassed, Payload: payload,
			Stdout: fmt.Sprintf("Loaded %d memory observations", len(res.Observations)),
		}, "out", nil
	case "save":
		title := connectors.Interpolate(configString(node.Config, "title"), flat)
		body := connectors.Interpolate(configString(node.Config, "body"), flat)
		kind := strings.TrimSpace(configString(node.Config, "kind"))
		topicKey := strings.TrimSpace(connectors.Interpolate(configString(node.Config, "topic_key"), flat))
		if strings.TrimSpace(title) == "" {
			title = node.Title
		}
		if strings.TrimSpace(body) == "" {
			body = "Recorded by Flow " + opts.RunID
		}
		obs, err := memory.Save(ctx, memory.SaveOptions{
			Title:    title,
			Body:     body,
			Kind:     kind,
			TopicKey: topicKey,
			Cwd:      opts.RepoPath,
		})
		if err != nil {
			return StepOutput{NodeID: node.ID, Kind: node.Kind, Status: StepStatusFailed, Error: err.Error()}, "", err
		}
		payload := marshalPayload(obs)
		return StepOutput{NodeID: node.ID, Kind: node.Kind, Status: StepStatusPassed, Payload: payload,
			Stdout: "Saved observation " + obs.Title,
		}, "out", nil
	default:
		q := connectors.Interpolate(configString(node.Config, "query"), flat)
		if strings.TrimSpace(q) == "" {
			q = filepath.Base(opts.RepoPath)
		}
		allProjects := true
		if rawAll, ok := node.Config["all_projects"].(bool); ok {
			allProjects = rawAll
		}
		obs, err := memory.Search(ctx, memory.SearchOptions{
			Query:       q,
			Project:     project,
			Kind:        strings.TrimSpace(configString(node.Config, "kind")),
			Limit:       limit,
			AllProjects: allProjects,
		})
		if err != nil {
			return StepOutput{NodeID: node.ID, Kind: node.Kind, Status: StepStatusFailed, Error: err.Error()}, "", err
		}
		payload := marshalPayload(obs)
		return StepOutput{NodeID: node.ID, Kind: node.Kind, Status: StepStatusPassed, Payload: payload,
			Stdout: fmt.Sprintf("Memory search %q returned %d observations", q, len(obs)),
		}, "out", nil
	}
}

func (e *WorkflowEngine) runGitWorktree(ctx context.Context, st *workflowExecState, node flowcatalog.PresetNode,
	opts WorkflowRunOptions) (StepOutput, string, error) {
	op := configString(node.Config, "op")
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
			return StepOutput{NodeID: node.ID, Kind: node.Kind, Status: StepStatusPassed,
				Stdout: "No active flow worktree to clean up.",
			}, "out", nil
		}
		diff, note := wt.finalize(ctx)
		payload := marshalPayload(map[string]string{"note": note, "diff_bytes": strconv.Itoa(len(diff))})
		msg := "Removed temporary worktree"
		if note != "" {
			msg = note
		}
		return StepOutput{NodeID: node.ID, Kind: node.Kind, Status: StepStatusPassed, Payload: payload,
			Stdout: msg,
		}, "out", nil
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
	b := marshalPayload(wt.worktreePath)
	st.vars["worktree.path"] = b
	st.mu.Unlock()
	payload := marshalPayload(map[string]string{"worktree_path": wt.worktreePath, "branch": wt.branchName})
	return StepOutput{NodeID: node.ID, Kind: node.Kind, Status: StepStatusPassed, Payload: payload,
		Stdout: "Created clean worktree at " + wt.worktreePath,
	}, "out", nil
}

func configStringSlice(cfg map[string]any, key string) []string {
	if cfg == nil {
		return nil
	}
	switch v := cfg[key].(type) {
	case []string:
		return v
	case []any:
		var out []string
		for _, item := range v {
			if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
				out = append(out, strings.TrimSpace(s))
			}
		}
		return out
	case string:
		var out []string
		for _, part := range strings.Split(v, ",") {
			if trimmed := strings.TrimSpace(part); trimmed != "" {
				out = append(out, trimmed)
			}
		}
		return out
	}
	return nil
}

func (e *WorkflowEngine) runIssueOps(ctx context.Context, st *workflowExecState, node flowcatalog.PresetNode,
	vars map[string]json.RawMessage, opts WorkflowRunOptions) (StepOutput, string, error) {
	flat := FlattenVars(vars)
	op := strings.ToLower(strings.TrimSpace(configString(node.Config, "op")))
	if opts.RepoPath == "" {
		return StepOutput{}, "", fmt.Errorf("fabrik: repo path required for issue ops")
	}
	db, err := issuestore.Open(ctx, opts.RepoPath)
	if err != nil {
		return StepOutput{}, "", err
	}
	defer closeQuiet(db)
	issueID := strings.TrimSpace(connectors.Interpolate(configString(node.Config, "issue_id"), flat))
	if issueID == "" {
		issueID = strings.TrimSpace(opts.IssueID)
	}
	var payloadObj any
	stdout := fmt.Sprintf("Issue %s: %s", issueID, op)
	needsIssue := op == "claim" || op == "unclaim" || op == "close" || op == "note"
	if needsIssue && issueID == "" {
		return StepOutput{}, "", fmt.Errorf("fabrik: issue_id required")
	}
	switch op {
	case "claim", "unclaim":
		res, oerr := issueOpClaim(ctx, db, issueID, op, configBool(node.Config, "force"))
		if oerr != nil {
			return StepOutput{}, "", oerr
		}
		payloadObj = res
	case "close":
		res, oerr := issueOpClose(ctx, db, node, flat, issueID)
		if oerr != nil {
			return StepOutput{}, "", oerr
		}
		payloadObj = res
	case "note":
		res, oerr := issueOpNote(ctx, db, node, flat, issueID, opts.RunID)
		if oerr != nil {
			return StepOutput{}, "", oerr
		}
		payloadObj = res
	case "create":
		res, out, oerr := e.issueOpCreate(ctx, st, node, flat, db)
		if oerr != nil {
			return StepOutput{}, "", oerr
		}
		payloadObj, stdout = res, out
	case "dep":
		if issueID == "" {
			return StepOutput{}, "", fmt.Errorf("fabrik: blocked issue_id required")
		}
		res, out, oerr := issueOpDep(ctx, db, node, flat, issueID)
		if oerr != nil {
			return StepOutput{}, "", oerr
		}
		payloadObj, stdout = res, out
	default:
		return StepOutput{}, "", fmt.Errorf("fabrik: unsupported issue op %q", op)
	}
	payload := marshalPayload(payloadObj)
	return StepOutput{NodeID: node.ID, Kind: node.Kind, Status: StepStatusPassed, Payload: payload,
		Stdout: stdout,
	}, "out", nil
}

// issueOpClaim claims or unclaims issueID on behalf of the workflow.
func issueOpClaim(
	ctx context.Context, db *issuestore.Store, issueID, op string, force bool,
) (any, error) {
	if op == "unclaim" {
		iss, err := db.Unclaim(ctx, issueID, "workflow", force)
		if err != nil {
			return nil, err
		}
		return iss, nil
	}
	iss, err := db.Claim(ctx, issueID, "workflow")
	if err != nil {
		return nil, err
	}
	return iss, nil
}

// issueOpClose closes issueID using the node's reason and force config.
func issueOpClose(
	ctx context.Context, db *issuestore.Store, node flowcatalog.PresetNode,
	flat map[string]string, issueID string,
) (any, error) {
	reason := connectors.Interpolate(configString(node.Config, "reason"), flat)
	res, err := db.CloseIssueBy(ctx, issueID, reason, "workflow", configBool(node.Config, "force"))
	if err != nil {
		return nil, err
	}
	return res, nil
}

// issueOpNote appends a note to issueID, defaulting to the run id as reason.
func issueOpNote(
	ctx context.Context, db *issuestore.Store, node flowcatalog.PresetNode,
	flat map[string]string, issueID, runID string,
) (any, error) {
	reason := connectors.Interpolate(configString(node.Config, "reason"), flat)
	if strings.TrimSpace(reason) == "" {
		reason = "Updated by Flow " + runID
	}
	note, err := db.Note(ctx, issueID, reason)
	if err != nil {
		return nil, err
	}
	return note, nil
}

// issueOpDep links issueID to its configured blocker.
func issueOpDep(
	ctx context.Context, db *issuestore.Store, node flowcatalog.PresetNode,
	flat map[string]string, issueID string,
) (any, string, error) {
	blockerID := strings.TrimSpace(connectors.Interpolate(configString(node.Config, "blocker_id"), flat))
	if blockerID == "" {
		return nil, "", fmt.Errorf("fabrik: blocker_id required")
	}
	depKind := strings.TrimSpace(configString(node.Config, "dep_kind"))
	if depKind == "" {
		depKind = "blocks"
	}
	res, err := db.Dep(ctx, issueID, blockerID, depKind)
	if err != nil {
		return nil, "", err
	}
	return res, fmt.Sprintf("Linked %s <- %s (%s)", issueID, blockerID, depKind), nil
}

// issueOpCreate creates an issue from node config and records it on the run state.
func (e *WorkflowEngine) issueOpCreate(
	ctx context.Context, st *workflowExecState, node flowcatalog.PresetNode,
	flat map[string]string, db *issuestore.Store,
) (any, string, error) {
	prio := configInt(node.Config, "priority", 2)
	in := issuestore.CreateInput{
		Priority:   &prio,
		Title:      strings.TrimSpace(connectors.Interpolate(configString(node.Config, "title"), flat)),
		Body:       connectors.Interpolate(configString(node.Config, "body"), flat),
		Acceptance: connectors.Interpolate(configString(node.Config, "acceptance"), flat),
		Kind:       strings.TrimSpace(configString(node.Config, "kind")),
		Labels:     configStringSlice(node.Config, "labels"),
		Reporter:   "workflow",
	}
	created, err := db.Create(ctx, in)
	if err != nil {
		return nil, "", err
	}
	if st != nil {
		st.mu.Lock()
		if strings.TrimSpace(st.opts.IssueID) == "" {
			st.opts.IssueID = created.ID
			st.vars["trigger.issue"] = marshalPayload(map[string]string{"id": created.ID})
		}
		st.mu.Unlock()
	}
	return created, fmt.Sprintf("Created issue %s: %s", created.ID, created.Title), nil
}

func (e *WorkflowEngine) runQualityGate(ctx context.Context,
	node flowcatalog.PresetNode, vars map[string]json.RawMessage, opts WorkflowRunOptions) (StepOutput, string, error) {
	if mode := configString(node.Config, "mode"); strings.TrimSpace(mode) == "git_hygiene" {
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

	autoDetect := configBool(node.Config, "auto_detect")
	if len(cmdLines) == 0 && (autoDetect || node.Config["auto_detect"] == nil) {
		profile := configString(node.Config, "profile")
		cmdLines = DetectRepoGateCommands(opts.RepoPath, profile)
	}
	if len(cmdLines) == 0 {
		return StepOutput{NodeID: node.ID, Kind: node.Kind, Status: StepStatusPassed,
			Stdout: "No matching stack gates detected for " + opts.RepoPath,
		}, "pass", nil
	}

	flat := FlattenVars(vars)
	workDir, werr := resolveNodeWorkDir(opts.RepoPath, node.WorkingDirectory)
	if werr != nil {
		return StepOutput{NodeID: node.ID, Kind: node.Kind, Status: StepStatusFailed, Error: werr.Error()}, "fail", werr
	}
	nodeEnv := mergedNodeEnv(node, opts, flat)
	var onChunk func(stream, chunk string)
	if e.OnLog != nil {
		onChunk = func(stream, chunk string) {
			e.OnLog(WorkflowLogChunk{
				RunID:     opts.RunID,
				NodeID:    node.ID,
				Stream:    stream,
				Chunk:     chunk,
				Timestamp: time.Now().UTC().Format(time.RFC3339Nano),
			})
		}
	}

	var stdoutBuf, stderrBuf strings.Builder
	for _, line := range cmdLines {
		stdoutBuf.WriteString("$ " + line + "\n")
		if onChunk != nil {
			onChunk("stdout", "$ "+line+"\n")
		}
		res, err := connectors.RunShell(ctx, connectors.ShellRequest{
			Dir:     workDir,
			Command: line,
			Vars:    flat,
			Env:     nodeEnv,
			Timeout: node.TimeoutSec,
			OnChunk: onChunk,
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
	payload := marshalPayload(map[string]any{"commands": cmdLines})
	return StepOutput{
		NodeID:  node.ID,
		Kind:    node.Kind,
		Status:  StepStatusPassed,
		Payload: payload,
		Stdout:  strings.TrimSpace(stdoutBuf.String()),
		Stderr:  strings.TrimSpace(stderrBuf.String()),
	}, "pass", nil
}

func (e *WorkflowEngine) runCondition(node flowcatalog.PresetNode,
	vars map[string]json.RawMessage) (StepOutput, string, error) {
	field := configString(node.Config, "field")
	op := strings.ToLower(strings.TrimSpace(configString(node.Config, "op")))
	expected := configString(node.Config, "value")
	if op == "" {
		op = "nonempty"
	}

	if op == "expr" {
		expr := strings.TrimSpace(configString(node.Config, "expr"))
		if expr == "" {
			expr = strings.TrimSpace(field)
		}
		matched, reason := EvaluateIf(expr, vars, false)
		port := "false"
		if matched {
			port = "true"
		}
		payload := marshalPayload(map[string]any{"expr": expr, "op": op, "matched": matched, "reason": reason})
		return StepOutput{
			NodeID: node.ID, Kind: node.Kind, Status: StepStatusPassed, Payload: payload,
			Stdout: fmt.Sprintf("Condition expr (%s) -> %s", expr, port),
		}, port, nil
	}

	rawVal := lookupVarString(vars, strings.TrimSpace(field))
	matched := false
	switch op {
	case "exit_zero":
		matched = rawVal == "0" || rawVal == ""
	case "equals":
		matched = rawVal == expected
	case "not_equals":
		matched = rawVal != expected
	case "starts_with":
		matched = expected != "" && strings.HasPrefix(rawVal, expected)
	case "contains":
		matched = expected != "" && strings.Contains(rawVal, expected)
	default:
		matched = strings.TrimSpace(rawVal) != ""
	}
	port := "false"
	if matched {
		port = "true"
	}
	payload := marshalPayload(map[string]any{"field": field, "op": op, "actual": rawVal, "matched": matched})
	return StepOutput{NodeID: node.ID, Kind: node.Kind, Status: StepStatusPassed, Payload: payload,
		Stdout: fmt.Sprintf("Condition %s (%s) -> %s", field, op, port),
	}, port, nil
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
		if v, ok := lookupStepVar(key, vars); ok {
			return v
		}
	}
	return ""
}

// lookupStepVar resolves steps.<nodeId>.<field> references.
func lookupStepVar(key string, vars map[string]json.RawMessage) (string, bool) {
	parts := strings.SplitN(key, ".", 3)
	if len(parts) != 3 {
		return "", false
	}
	raw, ok := vars["steps."+parts[1]]
	if !ok {
		return "", false
	}
	var m map[string]any
	if json.Unmarshal(raw, &m) != nil {
		return "", false
	}
	v, exists := m[parts[2]]
	if !exists {
		return "", false
	}
	return fmt.Sprint(v), true
}

func (e *WorkflowEngine) runParallelRollup(st *workflowExecState, node flowcatalog.PresetNode,
	vars map[string]json.RawMessage) (StepOutput, string, error) {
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
				fmt.Fprintf(&summary, "[%s] %s\n", ed.from, step.Status)
				if strings.TrimSpace(step.Stdout) != "" {
					summary.WriteString(strings.TrimSpace(step.Stdout) + "\n")
				}
			}
		}
	}
	payload := marshalPayload(merged)
	return StepOutput{
		NodeID:  node.ID,
		Kind:    node.Kind,
		Status:  StepStatusPassed,
		Payload: payload,
		Stdout:  strings.TrimSpace(summary.String()),
	}, "out", nil
}

func (e *WorkflowEngine) runForEachIssue(ctx context.Context, st *workflowExecState, node flowcatalog.PresetNode,
	opts WorkflowRunOptions) (StepOutput, string, error) {
	if strings.TrimSpace(opts.RepoPath) == "" {
		return StepOutput{NodeID: node.ID, Kind: node.Kind, Status: StepStatusFailed,
			Error: "repo path required for foreach_issue",
		}, "", errors.New("fabrik: repo path required for foreach_issue")
	}
	db, err := issuestore.Open(ctx, opts.RepoPath)
	if err != nil {
		return StepOutput{NodeID: node.ID, Kind: node.Kind, Status: StepStatusFailed, Error: err.Error()}, "", err
	}
	ready, err := db.Ready(ctx)
	closeQuiet(db)
	if err != nil {
		return StepOutput{NodeID: node.ID, Kind: node.Kind, Status: StepStatusFailed, Error: err.Error()}, "", err
	}

	wantKind := configString(node.Config, "kind")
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

	storeMatchedIssues(st, matched, ids)

	mode := configString(node.Config, "mode")
	if strings.EqualFold(strings.TrimSpace(mode), "iterate") && len(ids) > 0 {
		if out, port, err, ok := e.iterateMatchedIssues(ctx, st, node, opts, ids); ok {
			return out, port, err
		}
	}

	payload := marshalPayload(map[string]any{"count": len(ids), "issue_ids": ids, "issues": matched})
	return StepOutput{
		NodeID:  node.ID,
		Kind:    node.Kind,
		Status:  StepStatusPassed,
		Payload: payload,
		Stdout:  fmt.Sprintf("Collected %d ready issue(s)", len(ids)),
	}, "out", nil
}

// storeMatchedIssues publishes the matched-issue set to workflow vars.
func storeMatchedIssues(st *workflowExecState, matched []issuestore.Issue, ids []string) {
	if bIssues, merr := json.Marshal(matched); merr == nil {
		st.mu.Lock()
		st.vars["foreach.issues"] = bIssues
		if strings.TrimSpace(st.opts.IssueID) == "" && len(ids) > 0 {
			st.opts.IssueID = ids[0]
			if bFirst, merr := json.Marshal(map[string]string{"id": ids[0]}); merr == nil {
				st.vars["trigger.issue"] = bFirst
			}
		}
		st.mu.Unlock()
	} else {
		st.mu.Lock()
		st.vars["foreach.issues"] = nil
		st.mu.Unlock()
	}
}

// iterateMatchedIssues runs the downstream subgraph once per issue.
// ok is false when iteration does not apply (no downstream nodes).
func (e *WorkflowEngine) iterateMatchedIssues(ctx context.Context, st *workflowExecState,
	node flowcatalog.PresetNode, opts WorkflowRunOptions, ids []string) (StepOutput, string, error, bool) {
	subDef, downIDs := downstreamSubgraph(st.def, node.ID)
	if len(subDef.Nodes) == 0 {
		return StepOutput{}, "", nil, false
	}
	type iterResult struct {
		IssueID string `json:"issue_id"`
		Error   string `json:"error,omitempty"`
		OK      bool   `json:"ok"`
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

	payload := marshalPayload(map[string]any{"count": len(ids), "issue_ids": ids, "results": results})
	if firstErr != nil {
		return StepOutput{NodeID: node.ID, Kind: node.Kind, Status: StepStatusFailed, Payload: payload,
			Error: firstErr.Error(),
		}, "", firstErr, true
	}
	return StepOutput{NodeID: node.ID, Kind: node.Kind, Status: StepStatusPassed, Payload: payload,
		Stdout: fmt.Sprintf("Iterated %d ready issue(s)", len(ids)),
	}, "out", nil, true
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

func (e *WorkflowEngine) runMCPTool(ctx context.Context, node flowcatalog.PresetNode,
	opts WorkflowRunOptions) (StepOutput, string, error) {
	serverName := configString(node.Config, "server")
	toolName := configString(node.Config, "tool")
	if strings.TrimSpace(serverName) == "" || strings.TrimSpace(toolName) == "" {
		return StepOutput{NodeID: node.ID, Kind: node.Kind, Status: StepStatusFailed,
			Error: "mcp_tool requires server and tool config",
		}, "", errors.New("fabrik: mcp_tool requires server and tool")
	}
	srv, err := connectors.FindServer(opts.RepoPath, serverName)
	if err != nil {
		return StepOutput{NodeID: node.ID, Kind: node.Kind, Status: StepStatusFailed, Error: err.Error()}, "", err
	}
	args := configMap(node.Config, "args")
	if args == nil {
		if rawArgs, ok := node.Config["args"].(string); ok && strings.TrimSpace(rawArgs) != "" {
			var parsed map[string]any
			if jerr := json.Unmarshal([]byte(rawArgs), &parsed); jerr != nil {
				return StepOutput{NodeID: node.ID, Kind: node.Kind, Status: StepStatusFailed,
					Error: "invalid mcp_tool args JSON: " + jerr.Error(),
				}, "", jerr
			}
			args = parsed
		}
	}
	res, err := connectors.CallTool(ctx, srv, toolName, args)
	if err != nil {
		return StepOutput{NodeID: node.ID, Kind: node.Kind, Status: StepStatusFailed, Error: err.Error()}, "", err
	}
	payload := marshalPayload(res)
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

func (e *WorkflowEngine) runCrossRepo(st *workflowExecState, node flowcatalog.PresetNode,
	opts WorkflowRunOptions) (StepOutput, string, error) {
	target := configString(node.Config, "repo_path")
	nextRepo, err := connectors.CrossRepoPath(opts.RepoPath, target)
	if err != nil {
		return StepOutput{NodeID: node.ID, Kind: node.Kind, Status: StepStatusFailed, Error: err.Error()}, "", err
	}
	st.mu.Lock()
	st.activeRepo = nextRepo
	st.mu.Unlock()
	payload := marshalPayload(map[string]string{"repo_path": nextRepo})
	return StepOutput{NodeID: node.ID, Kind: node.Kind, Status: StepStatusPassed, Payload: payload,
		Stdout: "Switched repo to " + nextRepo,
	}, "out", nil
}

func (e *WorkflowEngine) runNotify(ctx context.Context, node flowcatalog.PresetNode,
	vars map[string]json.RawMessage, opts WorkflowRunOptions) (StepOutput, string, error) {
	flat := FlattenVars(vars)
	title := configString(node.Config, "title")
	message := configString(node.Config, "message")
	level := configString(node.Config, "level")
	if strings.TrimSpace(title) == "" {
		title = node.Title
	}
	if strings.TrimSpace(message) == "" {
		message = node.Description
	}
	title = connectors.Interpolate(title, flat)
	message = connectors.Interpolate(message, flat)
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
	payload := marshalPayload(ev)
	return StepOutput{
		NodeID:  node.ID,
		Kind:    node.Kind,
		Status:  StepStatusPassed,
		Payload: payload,
		Stdout:  fmt.Sprintf("%s: %s", title, message),
	}, "out", nil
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

// configString reads an optional string config value, tolerating missing keys
// and wrong types (the zero value wins). It replaces `x, _ := cfg[k].(string)`
// patterns that errcheck would otherwise flag.
func configString(cfg map[string]any, key string) string {
	if cfg == nil {
		return ""
	}
	if s, ok := cfg[key].(string); ok {
		return s
	}
	return ""
}

// configBool reads an optional bool config value with the same tolerance.
func configBool(cfg map[string]any, key string) bool {
	if cfg == nil {
		return false
	}
	if b, ok := cfg[key].(bool); ok {
		return b
	}
	return false
}

// configMap reads an optional object config value with the same tolerance.
func configMap(cfg map[string]any, key string) map[string]any {
	if cfg == nil {
		return nil
	}
	if m, ok := cfg[key].(map[string]any); ok {
		return m
	}
	return nil
}

// marshalPayload marshals v for StepOutput payloads. Payloads are best-effort
// diagnostics, so a marshal failure yields nil instead of an error.
func marshalPayload(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	return b
}

func (e *WorkflowEngine) runCLI(ctx context.Context, node flowcatalog.PresetNode, vars map[string]json.RawMessage,
	opts WorkflowRunOptions) (StepOutput, string, error) {
	cmd := configString(node.Config, "command")
	flat := FlattenVars(vars)
	workDir, werr := resolveNodeWorkDir(opts.RepoPath, node.WorkingDirectory)
	if werr != nil {
		return StepOutput{NodeID: node.ID, Kind: node.Kind, Status: StepStatusFailed, Error: werr.Error()}, "", werr
	}
	var onChunk func(stream, chunk string)
	if e.OnLog != nil {
		onChunk = func(stream, chunk string) {
			e.OnLog(WorkflowLogChunk{
				RunID:     opts.RunID,
				NodeID:    node.ID,
				Stream:    stream,
				Chunk:     chunk,
				Timestamp: time.Now().UTC().Format(time.RFC3339Nano),
			})
		}
	}
	res, err := connectors.RunShell(ctx, connectors.ShellRequest{
		Dir:     workDir,
		Command: cmd,
		Vars:    flat,
		Env:     mergedNodeEnv(node, opts, flat),
		Timeout: node.TimeoutSec,
		OnChunk: onChunk,
	})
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

func (e *WorkflowEngine) runHTTP(ctx context.Context, node flowcatalog.PresetNode,
	vars map[string]json.RawMessage) (StepOutput, string, error) {
	method := configString(node.Config, "method")
	url := configString(node.Config, "url")
	body := configString(node.Config, "body")
	headers := map[string]string{}
	if rawH, ok := node.Config["headers"].(map[string]any); ok {
		for k, v := range rawH {
			if s, ok := v.(string); ok {
				headers[k] = s
			}
		}
	} else if strH, ok := node.Config["headers"].(map[string]string); ok {
		for k, v := range strH {
			headers[k] = v
		}
	}
	res, err := connectors.RunHTTP(ctx, connectors.HTTPRequest{
		Method:  method,
		URL:     url,
		Body:    body,
		Headers: headers,
		Vars:    FlattenVars(vars),
		Timeout: node.TimeoutSec,
	})
	out := StepOutput{NodeID: node.ID, Kind: node.Kind, ExitCode: res.StatusCode, Stdout: res.Body}
	if err != nil {
		out.Status = StepStatusFailed
		out.Error = err.Error()
		return out, "", err
	}
	expectedStatus := configInt(node.Config, "expected_status", 0)
	if expectedStatus > 0 && res.StatusCode != expectedStatus {
		err = fmt.Errorf("http status %d != expected %d", res.StatusCode, expectedStatus)
		out.Status = StepStatusFailed
		out.Error = err.Error()
		return out, "", err
	}
	if configBool(node.Config, "fail_on_error_status") && res.StatusCode >= 400 {
		err = fmt.Errorf("http error status %d", res.StatusCode)
		out.Status = StepStatusFailed
		out.Error = err.Error()
		return out, "", err
	}
	out.Status = StepStatusPassed
	return out, "out", nil
}

func (e *WorkflowEngine) runSandbox(ctx context.Context, node flowcatalog.PresetNode,
	opts WorkflowRunOptions) (StepOutput, string, error) {
	if e.Fallback {
		return StepOutput{NodeID: node.ID, Kind: node.Kind, Status: StepStatusSkipped,
			Error: "sandbox skipped (headless)",
		}, "out", nil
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
	if cwd, cerr := os.Getwd(); cerr == nil {
		return cwd
	}
	return ""
}
