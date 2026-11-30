// Package canvasflow decides build-flow gates from precomputed facts.
// canvasapi loads the facts; this package only decides, so it stays pure.
package canvasflow

import "fmt"

// Check is one named condition a gate evaluates.
type Check struct {
	ID        string `json:"id"`
	OK        bool   `json:"ok"`
	Severity  string `json:"severity"` // "block" | "warn"
	Message   string `json:"message"`
	FixAction string `json:"fix_action"` // build-flow action name or ""
}

// Verdict is the gate decision returned to the GUI and agents.
type Verdict struct {
	Gate          string   `json:"gate"`
	Checks        []Check  `json:"checks"`
	Verdict       string   `json:"verdict"`       // "auto" | "ask" | "block"
	Reversibility string   `json:"reversibility"` // "type1" | "type2" | ""
	Confidence    int      `json:"confidence"`
	Reasons       []string `json:"reasons"`
	Model         string   `json:"model"`
}

// Facts are everything a gate needs; canvasapi loads them, this package only decides.
type Facts struct {
	Gate              string
	HasRoot           bool
	TaskCount         int // buildable task/todo-draft cards in the plan subtree (excl. root)
	UnlinkedTasks     int // tasks on the board created in this plan session that are not in the subtree; 0 if unknown
	TasksWithoutBody  int // tasks whose body is empty (no acceptance criteria)
	PendingPatches    int
	HasRepo           bool
	BoardPaused       bool
	ActiveJobs        int    // queued|running jobs for the plan subtree
	FailedJobs        int    // failed|cancelled jobs in the latest run
	BuildJobsDone     bool   // latest run has >=1 build job and all build jobs are done
	VerifyPassed      bool   // latest verify job for the plan has status done
	VerifySkipped     bool   // the user skipped verify (from the frontend)
	Reversibility     string // "type1" | "type2" | "" (unknown)
	Confidence        int
	Reasons           []string
	Model             string
	Type2Threshold    int // default 70 when <= 0
	AutoBuildMaxTasks int // default 3 when <= 0
}

const (
	severityBlock = "block"
	severityWarn  = "warn"

	verdictAuto  = "auto"
	verdictAsk   = "ask"
	verdictBlock = "block"

	defaultType2Threshold    = 70
	defaultAutoBuildMaxTasks = 3
)

// Evaluate runs the checks for f.Gate and returns the verdict.
// A failed block-severity check always yields a block verdict.
func Evaluate(f Facts) Verdict {
	if f.Type2Threshold <= 0 {
		f.Type2Threshold = defaultType2Threshold
	}
	if f.AutoBuildMaxTasks <= 0 {
		f.AutoBuildMaxTasks = defaultAutoBuildMaxTasks
	}
	v := Verdict{
		Gate:          f.Gate,
		Checks:        []Check{},
		Reversibility: f.Reversibility,
		Confidence:    f.Confidence,
		Reasons:       append([]string{}, f.Reasons...),
		Model:         f.Model,
	}
	safe := f.Reversibility == "type2" && f.Confidence >= f.Type2Threshold

	switch f.Gate {
	case "shape":
		v.Verdict = verdictAuto
	case "plan":
		v.Checks = append(v.Checks, rootCheck(f))
		v.Verdict = verdictAuto
	case "approve":
		v.Checks = []Check{
			rootCheck(f),
			tasksCheck(f),
			acceptanceCheck(f),
		}
		if !hasBlockingFailure(v.Checks) && f.Reversibility == "" {
			v.Reasons = append(v.Reasons, "No risk classification available")
		}
		v.Verdict = autoOrAsk(safe)
	case "build":
		v.Checks = []Check{
			{ID: "has_repo", OK: f.HasRepo, Severity: severityBlock, Message: "No repository linked to this project", FixAction: ""},
			{ID: "not_paused", OK: !f.BoardPaused, Severity: severityBlock, Message: "Build queue is paused", FixAction: "open_tracker"},
			{ID: "no_active_run", OK: f.ActiveJobs == 0, Severity: severityBlock, Message: "A build is already running", FixAction: "open_tracker"},
			tasksCheck(f),
		}
		fitsLimit := f.TaskCount <= f.AutoBuildMaxTasks
		if !hasBlockingFailure(v.Checks) && safe && !fitsLimit {
			v.Reasons = append(v.Reasons, fmt.Sprintf("%d tasks exceeds auto-build limit %d", f.TaskCount, f.AutoBuildMaxTasks))
		}
		v.Verdict = autoOrAsk(safe && fitsLimit)
	case "verify":
		v.Checks = []Check{
			{ID: "builds_finished", OK: f.ActiveJobs == 0, Severity: severityBlock, Message: "Builds still running", FixAction: "open_tracker"},
			{ID: "no_failures", OK: f.FailedJobs == 0, Severity: severityBlock, Message: fmt.Sprintf("%d job(s) failed", f.FailedJobs), FixAction: "retry_run"},
		}
		v.Verdict = verdictAuto
	case "ship":
		v.Checks = []Check{
			{ID: "verified", OK: f.VerifyPassed || f.VerifySkipped, Severity: severityBlock, Message: "Not verified yet", FixAction: "verify"},
		}
		if f.VerifySkipped {
			v.Checks = append(v.Checks, Check{ID: "verify_skipped", OK: false, Severity: severityWarn, Message: "Shipping without verification", FixAction: ""})
		}
		v.Verdict = autoOrAsk(safe)
	default:
		v.Checks = []Check{
			{ID: "unknown_gate", OK: false, Severity: severityBlock, Message: fmt.Sprintf("Unknown gate %q", f.Gate), FixAction: ""},
		}
		v.Verdict = verdictBlock
		return v
	}

	if hasBlockingFailure(v.Checks) {
		v.Verdict = verdictBlock
	}
	return v
}

func rootCheck(f Facts) Check {
	return Check{ID: "has_root", OK: f.HasRoot, Severity: severityBlock, Message: "No plan card yet", FixAction: "draft_plan"}
}

func tasksCheck(f Facts) Check {
	return Check{ID: "has_tasks", OK: f.TaskCount > 0, Severity: severityBlock, Message: "Plan has no task cards", FixAction: "split_tasks"}
}

func acceptanceCheck(f Facts) Check {
	return Check{
		ID:        "acceptance",
		OK:        f.TasksWithoutBody == 0,
		Severity:  severityWarn,
		Message:   fmt.Sprintf("%d task(s) have no acceptance criteria", f.TasksWithoutBody),
		FixAction: "",
	}
}

func hasBlockingFailure(checks []Check) bool {
	for _, c := range checks {
		if !c.OK && c.Severity == severityBlock {
			return true
		}
	}
	return false
}

func autoOrAsk(auto bool) string {
	if auto {
		return verdictAuto
	}
	return verdictAsk
}
