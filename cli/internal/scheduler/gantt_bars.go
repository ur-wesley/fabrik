package scheduler

import (
	"sort"
	"strings"
	"time"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

func (gd *ganttData) appendExecutedBars() time.Time {
	var runningEnd time.Time
	hasBoardRunning := false
	for _, j := range gd.jobs {
		if j.Status != canvasstore.QueueStatusRunning {
			continue
		}
		hasBoardRunning = true
		st, okS := parseTimeAny(derefStr(j.StartedAt))
		if !okS {
			st, okS = parseTimeAny(j.UpdatedAt)
		}
		if !okS {
			st = gd.now
		}
		estEnd := st.Add(time.Duration(gd.estDurationFor(j.Kind)) * time.Second)
		if minEnd := gd.now.Add(5 * time.Second); estEnd.Before(minEnd) {
			estEnd = minEnd
		}
		if estEnd.After(runningEnd) {
			runningEnd = estEnd
		}
	}
	if !hasBoardRunning {
		runningEnd = gd.now
	}

	for _, j := range gd.featureJobs {
		if j.Status == canvasstore.QueueStatusQueued {
			continue
		}
		laneID := gd.laneForJob(j)
		tid, iid := derefStr(j.ThoughtID), derefStr(j.IssueID)
		isArchived := (tid != "" && strings.TrimSpace(gd.thoughtByID[tid].ArchivedAt) != "") ||
			strings.TrimSpace(gd.thoughtByID[laneID].ArchivedAt) != ""

		stTime, enTime, status, isLive, isMilestone, durSrc := resolveExecutedBarTiming(j, gd.now)
		durSec := int(enTime.Sub(stTime).Seconds())
		if !isMilestone && durSec < 1 {
			durSec = 1
		}
		bar := FeatureGanttBar{
			ID: j.ID, LaneID: laneID, Title: j.Title, Kind: j.Kind, Status: status,
			RunID: strings.TrimSpace(j.RunID), StepIndex: j.StepIndex, JobID: j.ID,
			ThoughtID: tid, IssueID: iid, Provider: j.Provider, Model: j.Model,
			StartAt: formatTimeUTC(stTime), EndAt: formatTimeUTC(enTime), DurationSec: durSec,
			IsLive: isLive, IsMilestone: isMilestone, DurationSource: durSrc,
			TokensIn: j.TokensIn, TokensOut: j.TokensOut, ErrorText: j.ErrorText,
			HasDiff:        strings.TrimSpace(j.DiffText) != "",
			DependsOnJobID: strings.TrimSpace(j.DependsOnJobID), Archived: isArchived,
		}
		gd.bars = append(gd.bars, bar)
		gd.barByID[bar.ID] = bar
		if isLive {
			estEnd := stTime.Add(time.Duration(gd.estDurationFor(j.Kind)) * time.Second)
			if minEnd := gd.now.Add(5 * time.Second); estEnd.Before(minEnd) {
				estEnd = minEnd
			}
			gd.barEndByID[bar.ID] = estEnd
		} else {
			gd.barEndByID[bar.ID] = enTime
		}
	}
	return runningEnd
}

func resolveExecutedBarTiming(j canvasstore.QueueJob, now time.Time) (
	stTime, enTime time.Time, status string, isLive, isMilestone bool, durSrc string,
) {
	if j.Status == canvasstore.QueueStatusRunning {
		return resolveRunningBarTiming(j, now)
	}
	return resolveFinishedBarTiming(j, now, j.Status)
}

// firstValidTime returns the first parseable timestamp, falling back to now.
func firstValidTime(now time.Time, candidates ...string) time.Time {
	for _, c := range candidates {
		if t, ok := parseTimeAny(c); ok {
			return t
		}
	}
	return now
}

func resolveRunningBarTiming(j canvasstore.QueueJob, now time.Time) (
	time.Time, time.Time, string, bool, bool, string,
) {
	stTime := firstValidTime(now, derefStr(j.StartedAt), j.UpdatedAt, j.CreatedAt)
	enTime := now
	if !enTime.After(stTime) {
		enTime = stTime.Add(time.Second)
	}
	return stTime, enTime, j.Status, true, false, "running"
}

func resolveFinishedBarTiming(j canvasstore.QueueJob, now time.Time, status string) (
	time.Time, time.Time, string, bool, bool, string,
) {
	stParsed, okS := parseTimeAny(derefStr(j.StartedAt))
	enParsed, okE := parseTimeAny(derefStr(j.FinishedAt))
	if !okS && okE {
		return enParsed, enParsed, "blocked_instant", false, true, "actual"
	}
	if !okS {
		stParsed = firstValidTime(now, j.CreatedAt)
	}
	if !okE {
		if up, okU := parseTimeAny(j.UpdatedAt); okU {
			enParsed = up
		} else {
			enParsed = stParsed.Add(time.Second)
		}
	}
	if !enParsed.After(stParsed) {
		enParsed = stParsed.Add(time.Second)
	}
	return stParsed, enParsed, status, false, false, "actual"
}

func (gd *ganttData) appendQueuedBars(queueCursor time.Time) (time.Time, int, int) {
	var boardQueued []canvasstore.QueueJob
	for _, j := range gd.jobs {
		if j.Status == canvasstore.QueueStatusQueued && IsSequentialKind(j.Kind) {
			boardQueued = append(boardQueued, j)
		}
	}
	sort.SliceStable(boardQueued, func(i, j int) bool {
		return queueJobOrderLess(boardQueued[i], boardQueued[j])
	})
	aheadCount, aheadSec, seenFeatureQueued := 0, 0, false
	for _, q := range boardQueued {
		estSec := gd.estDurationFor(q.Kind)
		if !gd.featureJobSet[q.ID] {
			if !seenFeatureQueued {
				aheadCount++
				aheadSec += estSec
			}
			queueCursor = queueCursor.Add(time.Duration(estSec) * time.Second)
			continue
		}
		seenFeatureQueued = true
		start := queueCursor
		if dep := strings.TrimSpace(q.DependsOnJobID); dep != "" {
			if depEnd, ok := gd.barEndByID[dep]; ok && depEnd.After(start) {
				start = depEnd
			}
		}
		end := start.Add(time.Duration(estSec) * time.Second)
		queueCursor = end

		bar := FeatureGanttBar{
			ID: q.ID, LaneID: gd.laneForJob(q), Title: q.Title, Kind: q.Kind, Status: canvasstore.QueueStatusQueued,
			RunID: strings.TrimSpace(q.RunID), StepIndex: q.StepIndex, JobID: q.ID,
			ThoughtID: derefStr(q.ThoughtID), IssueID: derefStr(q.IssueID),
			Provider: q.Provider, Model: q.Model, StartAt: formatTimeUTC(start), EndAt: formatTimeUTC(end),
			DurationSec: estSec, IsProjected: true, DurationSource: gd.durSourceFor(q.Kind),
			TokensIn: q.TokensIn, TokensOut: q.TokensOut, DependsOnJobID: strings.TrimSpace(q.DependsOnJobID),
		}
		gd.bars = append(gd.bars, bar)
		gd.barByID[bar.ID] = bar
		gd.barEndByID[bar.ID] = end
	}
	return queueCursor, aheadCount, aheadSec
}

func (gd *ganttData) appendPlannedBarsAndDeps(queueCursor time.Time) (bool, string) {
	laneCompletedOrActive, laneLatestBarID := gd.collectLaneStates()
	var allBuildable []canvasstore.Thought
	for _, id := range gd.trav.order {
		if th := gd.thoughtByID[id]; isBuildableTaskThought(th) {
			allBuildable = append(allBuildable, th)
		}
	}
	orderedAll, blockerMap, hasCycle, cycleWarn := topoSortTasksCycleSafe(allBuildable, gd.edges,
		gd.issueDeps, gd.layoutMap)
	plannedTasks := gd.filterPlannedTasks(orderedAll, laneCompletedOrActive)

	var lastPlannedBarID string
	for idx, th := range plannedTasks {
		start := queueCursor
		for _, blockerLaneID := range blockerMap[th.ID] {
			if bBarID, ok := laneLatestBarID[blockerLaneID]; ok {
				if bEnd, okE := gd.barEndByID[bBarID]; okE && bEnd.After(start) {
					start = bEnd
				}
			}
		}
		end := start.Add(time.Duration(gd.estBuildSec) * time.Second)
		queueCursor = end
		bar := FeatureGanttBar{
			ID: "planned:" + th.ID, LaneID: th.ID, Title: thoughtLabel(th), Kind: canvasstore.QueueKindBuild,
			Status: "planned", RunID: "planned", StepIndex: idx, ThoughtID: th.ID, IssueID: derefStr(th.IssueID),
			StartAt: formatTimeUTC(start), EndAt: formatTimeUTC(end), DurationSec: gd.estBuildSec,
			IsProjected: true, DurationSource: gd.durSourceFor(canvasstore.QueueKindBuild),
		}
		gd.bars = append(gd.bars, bar)
		gd.barByID[bar.ID] = bar
		gd.barEndByID[bar.ID] = end
		laneLatestBarID[th.ID] = bar.ID
		for _, blockerLaneID := range blockerMap[th.ID] {
			if bBarID, ok := laneLatestBarID[blockerLaneID]; ok {
				gd.addDep(bBarID, bar.ID, "blocks")
			}
		}
		if lastPlannedBarID != "" {
			gd.addDep(lastPlannedBarID, bar.ID, "sequence")
		}
		lastPlannedBarID = bar.ID
	}
	if len(plannedTasks) > 0 {
		gd.appendPlannedVerifyBar(queueCursor, len(plannedTasks), lastPlannedBarID)
	}
	gd.wireGanttDependencies(blockerMap, laneLatestBarID)
	return hasCycle, cycleWarn
}

func (gd *ganttData) collectLaneStates() (map[string]bool, map[string]string) {
	laneCompletedOrActive := map[string]bool{}
	laneLatestBarID := map[string]string{}
	for _, b := range gd.bars {
		laneLatestBarID[b.LaneID] = b.ID
		switch b.Status {
		case canvasstore.QueueStatusDone, canvasstore.QueueStatusRunning, canvasstore.QueueStatusQueued:
			laneCompletedOrActive[b.LaneID] = true
		}
	}
	return laneCompletedOrActive, laneLatestBarID
}

func (gd *ganttData) filterPlannedTasks(orderedAll []canvasstore.Thought,
	laneCompletedOrActive map[string]bool) []canvasstore.Thought {
	var plannedTasks []canvasstore.Thought
	for _, th := range orderedAll {
		if laneCompletedOrActive[th.ID] {
			continue
		}
		if iid := derefStr(th.IssueID); iid != "" {
			if iss, ok := gd.issuesByID[iid]; ok {
				s := strings.ToLower(strings.TrimSpace(iss.Status))
				if s == "done" || s == "closed" || s == "verified" {
					continue
				}
			}
		}
		plannedTasks = append(plannedTasks, th)
	}
	return plannedTasks
}

func (gd *ganttData) appendPlannedVerifyBar(vStart time.Time, stepIndex int, lastPlannedBarID string) {
	vEnd := vStart.Add(time.Duration(gd.estVerifySec) * time.Second)
	vBar := FeatureGanttBar{
		ID: "planned-verify:" + gd.root.ID, LaneID: gd.root.ID, Title: "Verify: " + thoughtLabel(gd.root),
		Kind: canvasstore.QueueKindVerify, Status: "planned", RunID: "planned", StepIndex: stepIndex,
		ThoughtID: gd.root.ID, IssueID: derefStr(gd.root.IssueID), StartAt: formatTimeUTC(vStart),
		EndAt: formatTimeUTC(vEnd), DurationSec: gd.estVerifySec, IsProjected: true,
		DurationSource: gd.durSourceFor(canvasstore.QueueKindVerify), DependsOnJobID: lastPlannedBarID,
	}
	gd.bars = append(gd.bars, vBar)
	gd.barByID[vBar.ID] = vBar
	gd.barEndByID[vBar.ID] = vEnd
	if lastPlannedBarID != "" {
		gd.addDep(lastPlannedBarID, vBar.ID, "verify")
	}
}

func (gd *ganttData) wireGanttDependencies(blockerMap map[string][]string, laneLatestBarID map[string]string) {
	jobByID := make(map[string]canvasstore.QueueJob, len(gd.featureJobs))
	for _, fj := range gd.featureJobs {
		jobByID[fj.ID] = fj
	}
	for _, b := range gd.bars {
		if b.DependsOnJobID != "" {
			if _, ok := gd.barByID[b.DependsOnJobID]; ok {
				gd.addDep(b.DependsOnJobID, b.ID, "depends_on")
			}
		}
		if fj, ok := jobByID[b.JobID]; ok {
			for _, depID := range effectiveJobDeps(fj) {
				if _, okBar := gd.barByID[depID]; okBar {
					gd.addDep(depID, b.ID, "depends_on")
				}
			}
		}
	}
	for toLane, blockers := range blockerMap {
		if toBarID, okTo := laneLatestBarID[toLane]; okTo {
			for _, fromLane := range blockers {
				if fromBarID, okFrom := laneLatestBarID[fromLane]; okFrom {
					gd.addDep(fromBarID, toBarID, "blocks")
				}
			}
		}
	}
}
