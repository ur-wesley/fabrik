package canvasflow

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// cleanFacts returns facts that pass every check for gate.
func cleanFacts(gate string) Facts {
	return Facts{
		Gate:      gate,
		HasRoot:   true,
		HasRepo:   true,
		TaskCount: 2,
		Model:     "test-model",
	}
}

// blocker breaks one block check for a gate.
type blocker struct {
	mutate func(*Facts)
	name   string
	gate   string
}

var blockers = []blocker{
	{mutate: func(f *Facts) { f.HasRoot = false }, name: "no root", gate: "plan"},
	{mutate: func(f *Facts) { f.HasRoot = false }, name: "no root approve", gate: "approve"},
	{mutate: func(f *Facts) { f.TaskCount = 0 }, name: "no tasks approve", gate: "approve"},
	{mutate: func(f *Facts) { f.HasRepo = false }, name: "no repo build", gate: "build"},
	{mutate: func(f *Facts) { f.BoardPaused = true }, name: "paused build", gate: "build"},
	{mutate: func(f *Facts) { f.ActiveJobs = 1 }, name: "active build", gate: "build"},
	{mutate: func(f *Facts) { f.TaskCount = 0 }, name: "no tasks build", gate: "build"},
	{mutate: func(f *Facts) { f.ActiveJobs = 1 }, name: "active verify", gate: "verify"},
	{mutate: func(f *Facts) { f.FailedJobs = 2 }, name: "failed verify", gate: "verify"},
	{
		mutate: func(f *Facts) { f.VerifyPassed = false; f.VerifySkipped = false },
		name:   "not verified ship", gate: "ship",
	},
}

// reversibilityCases covers type1, type2 above and below the threshold, and unknown.
var reversibilityCases = []struct {
	name          string
	reversibility string
	confidence    int
}{
	{"type1", "type1", 90},
	{"type2-high", "type2", 90},
	{"type2-low", "type2", 10},
	{"unknown", "", 0},
}

// wantVerdict is the expected non-blocked verdict for gate and classification.
func wantVerdict(gate, rev string, conf int) string {
	safe := rev == "type2" && conf >= defaultType2Threshold
	switch gate {
	case "shape", "plan", "verify":
		return "auto"
	case "approve", "ship":
		if safe {
			return "auto"
		}
		return "ask"
	case "build":
		if safe && cleanFacts("build").TaskCount <= defaultAutoBuildMaxTasks {
			return "auto"
		}
		return "ask"
	}
	return "block"
}

func TestEvaluateTable(t *testing.T) {
	gates := []string{"shape", "plan", "approve", "build", "verify", "ship"}
	for _, gate := range gates {
		for _, rc := range reversibilityCases {
			t.Run(gate+"/"+rc.name+"/clean", func(t *testing.T) {
				f := cleanFacts(gate)
				f.Reversibility = rc.reversibility
				f.Confidence = rc.confidence
				f.VerifyPassed = true
				v := Evaluate(f)
				assert.Equal(t, gate, v.Gate)
				assert.Equal(t, wantVerdict(gate, rc.reversibility, rc.confidence), v.Verdict)
				assert.Equal(t, rc.reversibility, v.Reversibility)
				assert.Equal(t, rc.confidence, v.Confidence)
				assert.Equal(t, "test-model", v.Model)
				assert.NotNil(t, v.Checks)
				assert.NotNil(t, v.Reasons)
			})
			for _, b := range blockers {
				if b.gate != gate {
					continue
				}
				t.Run(gate+"/"+rc.name+"/"+b.name, func(t *testing.T) {
					f := cleanFacts(gate)
					f.Reversibility = rc.reversibility
					f.Confidence = rc.confidence
					f.VerifyPassed = true
					b.mutate(&f)
					v := Evaluate(f)
					assert.Equal(t, "block", v.Verdict)
					assert.True(t, hasFailedBlock(v.Checks), "expected a failed block check")
				})
			}
		}
	}
}

func hasFailedBlock(checks []Check) bool {
	return hasBlockingFailure(checks)
}

func TestEvaluateShapeHasNoChecks(t *testing.T) {
	v := Evaluate(Facts{Gate: "shape"})
	assert.Empty(t, v.Checks)
	assert.Equal(t, "auto", v.Verdict)
}

func TestEvaluateApproveChecks(t *testing.T) {
	f := cleanFacts("approve")
	f.TasksWithoutBody = 2
	f.Reversibility = "type2"
	f.Confidence = 80
	v := Evaluate(f)
	require.Len(t, v.Checks, 3)
	assert.Equal(t, "has_root", v.Checks[0].ID)
	assert.Equal(t, "draft_plan", v.Checks[0].FixAction)
	assert.Equal(t, "has_tasks", v.Checks[1].ID)
	acc := v.Checks[2]
	assert.Equal(t, "acceptance", acc.ID)
	assert.False(t, acc.OK)
	assert.Equal(t, "warn", acc.Severity)
	assert.Equal(t, "2 task(s) have no acceptance criteria", acc.Message)
	// A warn check never blocks.
	assert.Equal(t, "auto", v.Verdict)
}

func TestEvaluateApproveUnknownReversibilityReason(t *testing.T) {
	v := Evaluate(cleanFacts("approve"))
	assert.Equal(t, "ask", v.Verdict)
	assert.Contains(t, v.Reasons, "No risk classification available")
}

func TestEvaluateReasonsStartWithClassification(t *testing.T) {
	f := cleanFacts("approve")
	f.Reversibility = "type2"
	f.Confidence = 95
	f.Reasons = []string{"classifier said so"}
	v := Evaluate(f)
	require.NotEmpty(t, v.Reasons)
	assert.Equal(t, "classifier said so", v.Reasons[0])
}

func TestEvaluateBuildTaskLimitReason(t *testing.T) {
	f := cleanFacts("build")
	f.Reversibility = "type2"
	f.Confidence = 90
	f.TaskCount = 5
	f.AutoBuildMaxTasks = 3
	v := Evaluate(f)
	assert.Equal(t, "ask", v.Verdict)
	assert.Contains(t, v.Reasons, "5 tasks exceeds auto-build limit 3")
}

func TestEvaluateDefaultsThresholds(t *testing.T) {
	f := cleanFacts("ship")
	f.VerifyPassed = true
	f.Reversibility = "type2"
	f.Confidence = 70 // exactly the default threshold
	assert.Equal(t, "auto", Evaluate(f).Verdict)
	f.Confidence = 69
	assert.Equal(t, "ask", Evaluate(f).Verdict)
}

func TestEvaluateShipSkippedVerifyWarns(t *testing.T) {
	f := cleanFacts("ship")
	f.VerifySkipped = true
	f.Reversibility = "type2"
	f.Confidence = 90
	v := Evaluate(f)
	assert.Equal(t, "auto", v.Verdict)
	require.Len(t, v.Checks, 2)
	warn := v.Checks[1]
	assert.Equal(t, "verify_skipped", warn.ID)
	assert.Equal(t, "warn", warn.Severity)
	assert.False(t, warn.OK)
	assert.Equal(t, "Shipping without verification", warn.Message)
}

func TestEvaluateUnknownGateBlocks(t *testing.T) {
	v := Evaluate(Facts{Gate: "launch"})
	assert.Equal(t, "block", v.Verdict)
	require.Len(t, v.Checks, 1)
	assert.Equal(t, "unknown_gate", v.Checks[0].ID)
	assert.False(t, v.Checks[0].OK)
	assert.Equal(t, "block", v.Checks[0].Severity)
}
