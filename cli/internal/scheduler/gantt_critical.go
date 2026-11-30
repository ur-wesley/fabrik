package scheduler

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
)

func markCriticalPath(bars []FeatureGanttBar, deps []FeatureGanttDep) (int, string) {
	if len(bars) == 0 {
		return 0, ""
	}
	idxByID := map[string]int{}
	for i := range bars {
		idxByID[bars[i].ID] = i
	}
	preds := map[string][]string{}
	succs := map[string][]string{}
	inDeg := make([]int, len(bars))
	for _, d := range deps {
		idxA, okA := idxByID[d.FromBarID]
		idxB, okB := idxByID[d.ToBarID]
		if !okA || !okB || idxA == idxB {
			continue
		}
		preds[d.ToBarID] = append(preds[d.ToBarID], d.FromBarID)
		succs[d.FromBarID] = append(succs[d.FromBarID], d.ToBarID)
		inDeg[idxB]++
	}

	var ready []int
	for i := range bars {
		if inDeg[i] == 0 {
			ready = append(ready, i)
		}
	}
	sortReady := func() {
		sort.SliceStable(ready, func(i, j int) bool {
			return bars[ready[i]].StartAt < bars[ready[j]].StartAt
		})
	}
	sortReady()
	seen := make([]bool, len(bars))
	order := make([]int, 0, len(bars))
	for len(order) < len(bars) {
		if len(ready) == 0 {
			var rem []int
			for i := range bars {
				if !seen[i] {
					rem = append(rem, i)
				}
			}
			sort.SliceStable(rem, func(i, j int) bool {
				return bars[rem[i]].StartAt < bars[rem[j]].StartAt
			})
			ready = append(ready, rem[0])
		}
		cur := ready[0]
		ready = ready[1:]
		if seen[cur] {
			continue
		}
		seen[cur] = true
		order = append(order, cur)
		for _, nxtID := range succs[bars[cur].ID] {
			nIdx := idxByID[nxtID]
			inDeg[nIdx]--
			if inDeg[nIdx] <= 0 && !seen[nIdx] {
				ready = append(ready, nIdx)
			}
		}
		sortReady()
	}

	dist := make([]int, len(bars))
	parent := make([]int, len(bars))
	for i := range parent {
		parent[i] = -1
	}

	bestIdx, bestDist := -1, -1
	var maxEnd time.Time
	for _, idx := range order {
		b := bars[idx]
		if en, ok := parseTimeAny(b.EndAt); ok && en.After(maxEnd) {
			maxEnd = en
		}
		bestPred, bestPredDist := -1, 0
		for _, pID := range preds[b.ID] {
			pIdx := idxByID[pID]
			if dist[pIdx] > bestPredDist {
				bestPredDist = dist[pIdx]
				bestPred = pIdx
			}
		}
		dist[idx] = b.DurationSec + bestPredDist
		parent[idx] = bestPred
		if dist[idx] > bestDist {
			bestDist = dist[idx]
			bestIdx = idx
		}
	}

	critSet := map[string]bool{}
	visited := map[int]bool{}
	for cur := bestIdx; cur >= 0 && !visited[cur]; cur = parent[cur] {
		visited[cur] = true
		bars[cur].IsCritical = true
		critSet[bars[cur].ID] = true
	}
	for i := range deps {
		if critSet[deps[i].FromBarID] && critSet[deps[i].ToBarID] {
			deps[i].IsCritical = true
		}
	}
	projectedFinish := ""
	if !maxEnd.IsZero() {
		projectedFinish = formatTimeUTC(maxEnd)
	}
	return max(0, bestDist), projectedFinish
}

func appendIssueMilestones(milestones []FeatureGanttMilestone, th canvasstore.Thought, lane string, iss issuestore.Issue) []FeatureGanttMilestone {
	iid := iss.ID
	add := func(id, kind, title, ts string) {
		if _, ok := parseTimeAny(ts); !ok {
			return
		}
		milestones = append(milestones, FeatureGanttMilestone{
			ID: id, ThoughtID: th.ID, LaneID: lane, Kind: kind,
			Title: title, Subtitle: iid, StartAt: ts, EndAt: ts,
			EntityKind: "issue", EntityID: iid,
		})
	}
	add("m-iss-c-"+iid, "issue_created", "Issue created: "+iss.Title, iss.CreatedAt)
	if ts := derefStr(iss.StartedAt); ts != "" {
		add("m-iss-s-"+iid, "issue_claimed", "Issue claimed: "+iss.Title, ts)
	}
	if ts := derefStr(iss.ClosedAt); ts != "" {
		add("m-iss-d-"+iid, "issue_closed", "Issue closed: "+iss.Title, ts)
	}
	return milestones
}

func buildLifecycleMilestones(ctx context.Context, gd *ganttData) []FeatureGanttMilestone {
	milestones := make([]FeatureGanttMilestone, 0)
	seenIssues := map[string]bool{}

	for _, id := range gd.trav.order {
		th, ok := gd.thoughtByID[id]
		if !ok {
			continue
		}
		lane := gd.resolveLaneID(th.ID)
		if _, okT := parseTimeAny(th.CreatedAt); okT {
			milestones = append(milestones, FeatureGanttMilestone{
				ID: "m-th-" + th.ID, ThoughtID: th.ID, LaneID: lane,
				Kind: "thought_created", Title: "Created: " + thoughtLabel(th), Subtitle: th.Kind,
				StartAt: th.CreatedAt, EndAt: th.CreatedAt, EntityKind: "thought", EntityID: th.ID,
			})
		}
		if dec, derr := canvasstore.GetDecision(ctx, th.ID); derr == nil && derefStr(dec.DecidedAt) != "" {
			ts := derefStr(dec.DecidedAt)
			milestones = append(milestones, FeatureGanttMilestone{
				ID: "m-dec-" + th.ID, ThoughtID: th.ID, LaneID: lane,
				Kind: "decision", Title: "Decided: " + thoughtLabel(th), Subtitle: dec.Reversibility,
				StartAt: ts, EndAt: ts, EntityKind: "thought", EntityID: th.ID,
			})
		}
		if iid := derefStr(th.IssueID); iid != "" && !seenIssues[iid] {
			seenIssues[iid] = true
			if iss, okIss := gd.issuesByID[iid]; okIss {
				milestones = appendIssueMilestones(milestones, th, lane, iss)
			}
		}
	}

	for _, sess := range gd.sessions {
		matchedTh, ok := scopeContainsAnyThought(sess.ScopeJSON, gd.subtreeSet)
		if !ok {
			continue
		}
		start := sess.CreatedAt
		end := sess.LastTurnAt
		if strings.TrimSpace(end) == "" {
			end = sess.LastMessageAt
		}
		if strings.TrimSpace(end) == "" {
			end = start
		}
		if st, okS := parseTimeAny(start); okS {
			if en, okE := parseTimeAny(end); okE && en.Before(st) {
				end = start
			}
		}
		title := strings.TrimSpace(sess.Title)
		if title == "" {
			title = "Chat (" + sess.Agent + ")"
		}
		milestones = append(milestones, FeatureGanttMilestone{
			ID: "m-chat-" + sess.ID, ThoughtID: matchedTh, LaneID: gd.resolveLaneID(matchedTh),
			Kind: "chat_session", Title: title, Subtitle: sess.Model,
			StartAt: start, EndAt: end, EntityKind: "chat", EntityID: sess.ID,
		})
	}

	for _, out := range gd.outcomes {
		thID := derefStr(out.TargetThoughtID)
		if thID == "" || !gd.subtreeSet[thID] {
			thID = derefStr(out.ThoughtID)
		}
		if thID == "" || !gd.subtreeSet[thID] {
			continue
		}
		milestones = append(milestones, FeatureGanttMilestone{
			ID: "m-out-" + out.ID, ThoughtID: thID, LaneID: gd.resolveLaneID(thID),
			Kind: "outcome", Title: "Rollup: " + out.Summary, Subtitle: out.Status,
			StartAt: out.CreatedAt, EndAt: out.CreatedAt, EntityKind: "outcome", EntityID: out.ID,
		})
	}

	sort.SliceStable(milestones, func(i, j int) bool {
		return milestones[i].StartAt < milestones[j].StartAt
	})
	return milestones
}

func summarizeGanttRuns(bars []FeatureGanttBar) []FeatureGanttRunSummary {
	byRun := map[string]*FeatureGanttRunSummary{}
	order := []string{}
	for _, b := range bars {
		rid := strings.TrimSpace(b.RunID)
		if rid == "" {
			rid = "adhoc"
		}
		s, ok := byRun[rid]
		if !ok {
			label := rid
			if rid == "adhoc" {
				label = "Ad-hoc builds"
			} else if rid == "planned" {
				label = "Planned (not yet queued)"
			}
			s = &FeatureGanttRunSummary{RunID: rid, Label: label, StartAt: b.StartAt, EndAt: b.EndAt}
			byRun[rid] = s
			order = append(order, rid)
		}
		s.StepCount++
		s.TokensIn += b.TokensIn
		s.TokensOut += b.TokensOut
		if b.StartAt != "" && (s.StartAt == "" || b.StartAt < s.StartAt) {
			s.StartAt = b.StartAt
		}
		if b.EndAt != "" && (s.EndAt == "" || b.EndAt > s.EndAt) {
			s.EndAt = b.EndAt
		}
		switch b.Status {
		case canvasstore.QueueStatusDone:
			s.DoneCount++
		case canvasstore.QueueStatusFailed, canvasstore.QueueStatusCancelled, "blocked_instant":
			s.FailedCount++
		case canvasstore.QueueStatusRunning:
			s.RunningCount++
		case canvasstore.QueueStatusQueued:
			s.QueuedCount++
		case "planned":
			s.PlannedCount++
		}
	}
	out := make([]FeatureGanttRunSummary, 0, len(order))
	for _, rid := range order {
		s := byRun[rid]
		switch {
		case s.RunningCount > 0:
			s.Status = "running"
		case s.FailedCount > 0:
			s.Status = "failed"
		case s.QueuedCount > 0:
			s.Status = "queued"
		case s.PlannedCount > 0 && s.DoneCount == 0:
			s.Status = "planned"
		default:
			s.Status = "done"
		}
		out = append(out, *s)
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].StartAt < out[j].StartAt
	})
	return out
}
