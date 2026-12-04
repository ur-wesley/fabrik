package flowcatalog

// FlowConcurrency configures concurrent execution behavior for a workflow.
type FlowConcurrency struct {
	Group string `yaml:"group" json:"group"`
	Mode  string `yaml:"mode" json:"mode"` // "cancel" | "queue" | "skip"
}

// PresetDefinition is a portable workflow blueprint (nodes + edges).
type PresetDefinition struct {
	ID          string            `yaml:"id" json:"id"`
	Slug        string            `yaml:"slug" json:"slug"`
	Title       string            `yaml:"title" json:"title"`
	Description string            `yaml:"description" json:"description"`
	Category    string            `yaml:"category,omitempty" json:"category,omitempty"`
	Enabled     bool              `yaml:"enabled,omitempty" json:"enabled,omitempty"`
	Env         map[string]string `yaml:"env,omitempty" json:"env,omitempty"`
	Concurrency *FlowConcurrency  `yaml:"concurrency,omitempty" json:"concurrency,omitempty"`
	TimeoutSec  int               `yaml:"timeout_sec,omitempty" json:"timeout_sec,omitempty"`
	Nodes       []PresetNode      `yaml:"nodes" json:"nodes"`
	Edges       []PresetEdge      `yaml:"edges" json:"edges"`
}

type PresetNode struct {
	ID               string             `yaml:"id" json:"id"`
	Kind             string             `yaml:"kind" json:"kind"`
	Title            string             `yaml:"title" json:"title"`
	Description      string             `yaml:"description,omitempty" json:"description,omitempty"`
	Position         map[string]float64 `yaml:"position" json:"position"`
	Config           map[string]any     `yaml:"config,omitempty" json:"config,omitempty"`
	Provider         string             `yaml:"provider,omitempty" json:"provider,omitempty"`
	Skills           []string           `yaml:"skills,omitempty" json:"skills,omitempty"`
	If               string             `yaml:"if,omitempty" json:"if,omitempty"`
	Env              map[string]string  `yaml:"env,omitempty" json:"env,omitempty"`
	WorkingDirectory string             `yaml:"working_directory,omitempty" json:"working_directory,omitempty"`
	TimeoutSec       int                `yaml:"timeout_sec,omitempty" json:"timeout_sec,omitempty"`
	ContinueOnError  bool               `yaml:"continue_on_error,omitempty" json:"continue_on_error,omitempty"`
}

type PresetEdge struct {
	ID       string `yaml:"id" json:"id"`
	From     string `yaml:"from" json:"from"`
	FromPort string `yaml:"from_port" json:"from_port"`
	To       string `yaml:"to" json:"to"`
	ToPort   string `yaml:"to_port" json:"to_port"`
}

func BuiltinPresets() []PresetDefinition {
	return []PresetDefinition{
		presetLocalCIGate(),
		presetPrePushHygiene(),
		presetWatchTestLoop(),
		presetNightlyRepoHealth(),
		presetWorktreeCleanCI(),
		presetAITDDAutoHeal(),
		presetParallel360Audit(),
		presetSandboxCIVerify(),
		presetAutoWiki(),
	}
}

func presetLocalCIGate() PresetDefinition {
	return PresetDefinition{
		ID:          "flow-local-ci-gate",
		Slug:        "local-ci-gate",
		Title:       "Local Machine CI",
		Category:    "Machine CI",
		Description: "Auto-detects repo toolchains (Go, Bun/Node, Rust, Python) and runs test, " +
			"vet/lint, and build gates locally with desktop notifications on pass or fail.",
		Nodes: []PresetNode{
			{
				ID:          "n_trigger",
				Kind:        "trigger.manual",
				Title:       "Repo CI Trigger",
				Description: "Starts a local CI run against the active repository working tree.",
				Position:    map[string]float64{"x": 80, "y": 192},
			},
			{
				ID:          "n_gate",
				Kind:        "control.quality_gate",
				Title:       "Auto-Detect Stack Gates",
				Description: "Detects Go, Bun/Node, Rust, Python, or Taskfile/Makefile targets and runs " +
					"test, lint, and build checks locally.",
				Position:    map[string]float64{"x": 384, "y": 192},
				Config:      map[string]any{"auto_detect": true, "profile": "full", "max_retries": 0},
			},
			{
				ID:          "n_notify_pass",
				Kind:        "connector.notify",
				Title:       "Notify CI Passed",
				Description: "Sends a desktop notification confirming all local CI checks succeeded.",
				Position:    map[string]float64{"x": 704, "y": 96},
				Config: map[string]any{
					"title":   "Local Machine CI Passed",
					"message": "All detected test, lint, and build gates passed.",
					"level":   "info",
				},
			},
			{
				ID:          "n_notify_fail",
				Kind:        "connector.notify",
				Title:       "Notify CI Failed",
				Description: "Alerts on desktop when any local CI gate fails so you can inspect step logs.",
				Position:    map[string]float64{"x": 704, "y": 288},
				Config: map[string]any{
					"title":   "Local Machine CI Failed",
					"message": "One or more local CI gates failed. Inspect step output in Flows.",
					"level":   "error",
				},
			},
		},
		Edges: []PresetEdge{
			{ID: "e1", From: "n_trigger", FromPort: "out", To: "n_gate", ToPort: "in"},
			{ID: "e2", From: "n_gate", FromPort: "pass", To: "n_notify_pass", ToPort: "in"},
			{ID: "e3", From: "n_gate", FromPort: "fail", To: "n_notify_fail", ToPort: "in"},
		},
	}
}

func presetPrePushHygiene() PresetDefinition {
	return PresetDefinition{
		ID:          "flow-pre-push-hygiene",
		Slug:        "pre-push-hygiene",
		Title:       "Pre-Push Diff & Hygiene Gate",
		Category:    "Git & Hygiene",
		Description: "Scans working tree and untracked files for conflict markers, large binaries, " +
			"and leaked secrets, then runs fast local tests before you push.",
		Nodes: []PresetNode{
			{
				ID:          "n_trigger",
				Kind:        "trigger.git_hook",
				Title:       "Pre-Push Hook",
				Description: "Fires on git pre-push (blocking) and captures branch and changed file context.",
				Position:    map[string]float64{"x": 80, "y": 192},
				Config:      map[string]any{"events": []string{"pre-push"}, "blocking": true},
			},
			{
				ID:          "n_hygiene",
				Kind:        "control.quality_gate",
				Title:       "Git Hygiene Scan",
				Description: "Checks tracked diff and untracked files for merge conflict markers, " +
					"oversized files (>5MB), and secret key patterns.",
				Position:    map[string]float64{"x": 384, "y": 192},
				Config:      map[string]any{"mode": "git_hygiene", "max_retries": 0},
			},
			{
				ID:          "n_fast_tests",
				Kind:        "control.quality_gate",
				Title:       "Fast Stack Tests",
				Description: "Runs fast auto-detected unit tests and linters after hygiene passes.",
				Position:    map[string]float64{"x": 688, "y": 112},
				Config:      map[string]any{"auto_detect": true, "profile": "fast", "max_retries": 0},
			},
			{
				ID:          "n_notify_ok",
				Kind:        "connector.notify",
				Title:       "Ready to Push",
				Description: "Notifies that diff hygiene and fast tests passed cleanly.",
				Position:    map[string]float64{"x": 992, "y": 112},
				Config: map[string]any{
					"title":   "Pre-Push Gate Passed",
					"message": "Hygiene scan and fast tests succeeded.",
					"level":   "info",
				},
			},
			{
				ID:          "n_cta",
				Kind:        "control.human_cta",
				Title:       "Review Hygiene Findings",
				Description: "Pauses for human review if hygiene or fast test checks flag an issue.",
				Position:    map[string]float64{"x": 688, "y": 304},
			},
		},
		Edges: []PresetEdge{
			{ID: "e1", From: "n_trigger", FromPort: "out", To: "n_hygiene", ToPort: "in"},
			{ID: "e2", From: "n_hygiene", FromPort: "pass", To: "n_fast_tests", ToPort: "in"},
			{ID: "e3", From: "n_hygiene", FromPort: "fail", To: "n_cta", ToPort: "in"},
			{ID: "e4", From: "n_fast_tests", FromPort: "pass", To: "n_notify_ok", ToPort: "in"},
			{ID: "e5", From: "n_fast_tests", FromPort: "fail", To: "n_cta", ToPort: "in"},
		},
	}
}

func presetWorktreeCleanCI() PresetDefinition {
	return PresetDefinition{
		ID:          "flow-worktree-clean-ci",
		Slug:        "worktree-clean-ci",
		Title:       "Isolated Worktree Clean CI",
		Category:    "Machine CI",
		Description: "Checks out HEAD into a temporary isolated git worktree so your dirty working tree stays " +
			"untouched, runs full CI gates, and cleans up.",
		Nodes: []PresetNode{
			{
				ID:          "n_trigger",
				Kind:        "trigger.manual",
				Title:       "Start Clean CI",
				Description: "Triggers a clean-room build & test check against HEAD.",
				Position:    map[string]float64{"x": 80, "y": 192},
			},
			{
				ID:          "n_wt_create",
				Kind:        "fabrik.git_worktree",
				Title:       "Create Clean Worktree",
				Description: "Creates an isolated git worktree from HEAD under .fabrik/worktrees/ and switches " +
					"downstream execution to it.",
				Position:    map[string]float64{"x": 368, "y": 192},
				Config:      map[string]any{"op": "create", "ref": "HEAD"},
			},
			{
				ID:          "n_gate",
				Kind:        "control.quality_gate",
				Title:       "Clean Worktree CI Gates",
				Description: "Runs full auto-detected test, lint, and build checks inside the clean worktree.",
				Position:    map[string]float64{"x": 656, "y": 192},
				Config:      map[string]any{"auto_detect": true, "profile": "full", "max_retries": 0},
			},
			{
				ID:          "n_wt_cleanup",
				Kind:        "fabrik.git_worktree",
				Title:       "Cleanup Worktree",
				Description: "Removes the temporary git worktree and prunes temporary branch state.",
				Position:    map[string]float64{"x": 944, "y": 192},
				Config:      map[string]any{"op": "cleanup"},
			},
			{
				ID:          "n_notify",
				Kind:        "connector.notify",
				Title:       "Notify Clean CI Result",
				Description: "Emits a desktop notification once clean-worktree CI finishes.",
				Position:    map[string]float64{"x": 1232, "y": 192},
				Config: map[string]any{
					"title":   "Clean Worktree CI Passed",
					"message": "HEAD passed full CI in an isolated git worktree.",
					"level":   "info",
				},
			},
		},
		Edges: []PresetEdge{
			{ID: "e1", From: "n_trigger", FromPort: "out", To: "n_wt_create", ToPort: "in"},
			{ID: "e2", From: "n_wt_create", FromPort: "out", To: "n_gate", ToPort: "in"},
			{ID: "e3", From: "n_gate", FromPort: "pass", To: "n_wt_cleanup", ToPort: "in"},
			{ID: "e4", From: "n_wt_cleanup", FromPort: "out", To: "n_notify", ToPort: "in"},
		},
	}
}

func presetAITDDAutoHeal() PresetDefinition {
	return PresetDefinition{
		ID:          "flow-ai-tdd-auto-heal",
		Slug:        "ai-tdd-auto-heal",
		Title:       "TDD Build + AI Auto-Heal",
		Category:    "AI + CI",
		Description: "Loads code graph context, claims the issue, runs Builder (TDD) via ACP, executes " +
			"auto-detected CI gates, and heals up to 3 times on failure before closing.",
		Nodes: []PresetNode{
			{
				ID:          "n_trigger",
				Kind:        "trigger.issue_ready",
				Title:       "Ready Issue",
				Description: "Starts from the target Fabrik issue ID or next ready issue.",
				Position:    map[string]float64{"x": 80, "y": 176},
			},
			{
				ID:          "n_graph",
				Kind:        "fabrik.graph_explore",
				Title:       "Graph Context",
				Description: "Queries .fabrik/graph.db (smart mode) to gather relevant symbol and architecture context.",
				Position:    map[string]float64{"x": 368, "y": 176},
				Config:      map[string]any{"mode": "smart", "budget": 4000},
			},
			{
				ID:          "n_claim",
				Kind:        "fabrik.issue_ops",
				Title:       "Claim Issue",
				Description: "Atomically claims the target issue in .fabrik/issues.db before editing code.",
				Position:    map[string]float64{"x": 656, "y": 176},
				Config:      map[string]any{"op": "claim"},
			},
			{
				ID:          "n_builder",
				Kind:        "subagent.builder",
				Title:       "Builder (TDD + Ponytail)",
				Description: "Invokes the Builder ACP subagent with TDD and Ponytail skills to write tests first " +
					"and implement minimal changes.",
				Position:    map[string]float64{"x": 944, "y": 176},
				Provider:    "default",
				Skills:      []string{"tdd", "ponytail", "guardrails"},
			},
			{
				ID:          "n_gate",
				Kind:        "control.quality_gate",
				Title:       "Auto-Detect CI Gates",
				Description: "Runs local test, vet/lint, and build checks; loops to Diagnose on failure up to 3 attempts.",
				Position:    map[string]float64{"x": 1232, "y": 176},
				Config:      map[string]any{"auto_detect": true, "profile": "full", "max_retries": 3},
			},
			{
				ID:          "n_diagnose",
				Kind:        "subagent.explore",
				Title:       "Diagnose Gate Failure",
				Description: "Analyzes gate stderr/stdout and identifies the root cause before looping back to Builder.",
				Position:    map[string]float64{"x": 1088, "y": 384},
				Provider:    "default",
				Skills:      []string{"diagnose"},
			},
			{
				ID:          "n_close",
				Kind:        "fabrik.issue_ops",
				Title:       "Close Issue",
				Description: "Closes the issue with verification metadata once all CI gates pass.",
				Position:    map[string]float64{"x": 1520, "y": 176},
				Config:      map[string]any{"op": "close", "reason": "Verified by TDD Auto-Heal CI Flow"},
			},
		},
		Edges: []PresetEdge{
			{ID: "e1", From: "n_trigger", FromPort: "out", To: "n_graph", ToPort: "in"},
			{ID: "e2", From: "n_graph", FromPort: "out", To: "n_claim", ToPort: "in"},
			{ID: "e3", From: "n_claim", FromPort: "out", To: "n_builder", ToPort: "in"},
			{ID: "e4", From: "n_builder", FromPort: "out", To: "n_gate", ToPort: "in"},
			{ID: "e5", From: "n_gate", FromPort: "pass", To: "n_close", ToPort: "in"},
			{ID: "e6", From: "n_gate", FromPort: "fail", To: "n_diagnose", ToPort: "in"},
			{ID: "e7", From: "n_diagnose", FromPort: "out", To: "n_builder", ToPort: "in"},
		},
	}
}

func presetParallel360Audit() PresetDefinition {
	return PresetDefinition{
		ID:          "flow-parallel-360-audit",
		Slug:        "parallel-360-audit",
		Title:       "Parallel 360° Code & Security Audit",
		Category:    "Review",
		Description: "Fans out working-tree git diff concurrently to Reviewer, Security, and Style-Smells " +
			"ACP subagents and merges their findings into one summary.",
		Nodes: []PresetNode{
			{
				ID:          "n_trigger",
				Kind:        "trigger.git_diff",
				Title:       "Git Diff",
				Description: "Collects current git diff context for parallel review.",
				Position:    map[string]float64{"x": 80, "y": 240},
			},
			{
				ID:          "n_rev",
				Kind:        "subagent.reviewer",
				Title:       "Code Reviewer",
				Description: "Reviews diff for correctness, edge cases, and regressions (read-only).",
				Position:    map[string]float64{"x": 400, "y": 80},
				Provider:    "default",
			},
			{
				ID:          "n_sec",
				Kind:        "subagent.security",
				Title:       "Security Audit",
				Description: "Checks diff for auth, injection, secret exposure, and trust boundaries (read-only).",
				Position:    map[string]float64{"x": 400, "y": 240},
				Provider:    "default",
			},
			{
				ID:          "n_style",
				Kind:        "subagent.style-smells",
				Title:       "Style & Smells",
				Description: "Audits diff for duplication, complexity, and repo conventions (read-only).",
				Position:    map[string]float64{"x": 400, "y": 400},
				Provider:    "default",
			},
			{
				ID:          "n_merge",
				Kind:        "control.parallel_rollup",
				Title:       "Roll-up Findings",
				Description: "Waits for all three audit branches and combines their outputs into one report.",
				Position:    map[string]float64{"x": 720, "y": 240},
			},
			{
				ID:          "n_notify",
				Kind:        "connector.notify",
				Title:       "Audit Complete",
				Description: "Sends a desktop notification when the 360° audit report is ready.",
				Position:    map[string]float64{"x": 1008, "y": 240},
				Config: map[string]any{
					"title":   "360° Audit Complete",
					"message": "Reviewer, Security, and Style-Smells roll-up is ready.",
					"level":   "info",
				},
			},
		},
		Edges: []PresetEdge{
			{ID: "e1", From: "n_trigger", FromPort: "out", To: "n_rev", ToPort: "in"},
			{ID: "e2", From: "n_trigger", FromPort: "out", To: "n_sec", ToPort: "in"},
			{ID: "e3", From: "n_trigger", FromPort: "out", To: "n_style", ToPort: "in"},
			{ID: "e4", From: "n_rev", FromPort: "out", To: "n_merge", ToPort: "in"},
			{ID: "e5", From: "n_sec", FromPort: "out", To: "n_merge", ToPort: "in"},
			{ID: "e6", From: "n_style", FromPort: "out", To: "n_merge", ToPort: "in"},
			{ID: "e7", From: "n_merge", FromPort: "out", To: "n_notify", ToPort: "in"},
		},
	}
}

func presetSandboxCIVerify() PresetDefinition {
	return PresetDefinition{
		ID:          "flow-sandbox-ci-verify",
		Slug:        "sandbox-ci-verify",
		Title:       "Offline Sandbox CI Verify",
		Category:    "Sandbox",
		Description: "Mounts repo files into an offline WebAssembly Alpine Linux sandbox (GUI required, " +
			"network disabled) and verifies repo hygiene and project layout.",
		Nodes: []PresetNode{
			{
				ID:          "n_trigger",
				Kind:        "trigger.manual",
				Title:       "Manual Sandbox Trigger",
				Description: "Starts an isolated offline sandbox verification run.",
				Position:    map[string]float64{"x": 80, "y": 192},
			},
			{
				ID:          "n_sandbox",
				Kind:        "sandbox.unkernel",
				Title:       "Offline Alpine Repo Check",
				Description: "Runs deterministic repo structure and conflict-marker verification inside an " +
					"offline WebAssembly Linux sandbox.",
				Position:    map[string]float64{"x": 400, "y": 192},
				Config: map[string]any{
					"distro":     "alpine",
					"memory_mib": 512,
					"net":        false,
					"command": "sh -c 'pwd && ls -la && " +
						"! grep -rnE \"^(<<<<<<<|>>>>>>>)\" . --exclude-dir=.git --exclude-dir=node_modules'",
				},
			},
			{
				ID:          "n_notify",
				Kind:        "connector.notify",
				Title:       "Notify Sandbox Result",
				Description: "Sends a desktop notification when offline sandbox verification completes.",
				Position:    map[string]float64{"x": 704, "y": 192},
				Config: map[string]any{
					"title":   "Sandbox CI Passed",
					"message": "Offline Alpine sandbox verification completed cleanly.",
					"level":   "info",
				},
			},
		},
		Edges: []PresetEdge{
			{ID: "e1", From: "n_trigger", FromPort: "out", To: "n_sandbox", ToPort: "in"},
			{ID: "e2", From: "n_sandbox", FromPort: "out", To: "n_notify", ToPort: "in"},
		},
	}
}

func presetAutoWiki() PresetDefinition {
	return PresetDefinition{
		ID:          "flow-auto-wiki",
		Slug:        "auto-wiki",
		Title:       "Auto-Wiki & GitBook Sync",
		Category:    "Documentation",
		Description: "Refreshes the code graph, builds incremental wiki/GitBook-style pages, llms.txt, and " +
			"fuzzy search index, and notifies on completion.",
		Nodes: []PresetNode{
			{
				ID:          "n_trigger",
				Kind:        "trigger.git_diff",
				Title:       "Repo Change Trigger",
				Description: "Triggers documentation refresh against the current repository state.",
				Position:    map[string]float64{"x": 80, "y": 192},
			},
			{
				ID:          "n_graph",
				Kind:        "fabrik.graph_explore",
				Title:       "Refresh Graph Context",
				Description: "Checks architecture and entrypoint context from .fabrik/graph.db.",
				Position:    map[string]float64{"x": 368, "y": 192},
				Config:      map[string]any{"query": "architecture entrypoints", "budget": 4000},
			},
			{
				ID:          "n_wiki",
				Kind:        "fabrik.wiki_ops",
				Title:       "Build Wiki & GitBook Site",
				Description: "Generates incremental markdown pages, llms.txt, manifest.json, fuzzy FTS wiki.db, " +
					"and static GitBook site.",
				Position:    map[string]float64{"x": 672, "y": 192},
				Config:      map[string]any{"op": "build", "mode": "deterministic", "site": true},
			},
			{
				ID:          "n_notify",
				Kind:        "connector.notify",
				Title:       "Notify Wiki Updated",
				Description: "Sends a desktop notification summarizing updated wiki pages and provenance.",
				Position:    map[string]float64{"x": 976, "y": 192},
				Config: map[string]any{
					"title":   "Auto-Wiki Updated",
					"message": "Repository wiki, llms.txt, fuzzy index, and GitBook site refreshed.",
					"level":   "info",
				},
			},
		},
		Edges: []PresetEdge{
			{ID: "e1", From: "n_trigger", FromPort: "out", To: "n_graph", ToPort: "in"},
			{ID: "e2", From: "n_graph", FromPort: "out", To: "n_wiki", ToPort: "in"},
			{ID: "e3", From: "n_wiki", FromPort: "out", To: "n_notify", ToPort: "in"},
		},
	}
}

func presetWatchTestLoop() PresetDefinition {
	return PresetDefinition{
		ID:          "flow-watch-test-loop",
		Slug:        "watch-test-loop",
		Title:       "Watch & Fast Test Loop",
		Category:    "Machine CI",
		Description: "Watches source files for saves (debounced 1.5s), runs fast auto-detected tests, and notifies on failure.",
		Concurrency: &FlowConcurrency{Group: "watch-${{ trigger.repo }}", Mode: "cancel"},
		Nodes: []PresetNode{
			{
				ID:          "n_trigger",
				Kind:        "trigger.file_watch",
				Title:       "Watch Source Files",
				Description: "Triggers after Go, TypeScript, Rust, or Python file edits settle.",
				Position:    map[string]float64{"x": 80, "y": 192},
				Config: map[string]any{
					"paths":       []string{"**/*.go", "**/*.ts", "**/*.tsx", "**/*.rs", "**/*.py"},
					"ignore":      []string{".git/**", "node_modules/**", "dist/**", ".fabrik/**"},
					"events":      []string{"write", "create"},
					"debounce_ms": 1500,
				},
			},
			{
				ID:          "n_gate",
				Kind:        "control.quality_gate",
				Title:       "Fast Stack Tests",
				Description: "Runs fast auto-detected unit tests and linters after file save.",
				Position:    map[string]float64{"x": 384, "y": 192},
				Config:      map[string]any{"auto_detect": true, "profile": "fast", "max_retries": 0},
			},
			{
				ID:          "n_notify_fail",
				Kind:        "connector.notify",
				Title:       "Notify Test Failure",
				Description: "Alerts on desktop when fast watch tests fail.",
				Position:    map[string]float64{"x": 704, "y": 192},
				Config: map[string]any{
					"title":   "Watch Tests Failed",
					"message": "Fast tests failed after file changes: ${{ trigger.files }}",
					"level":   "error",
				},
			},
		},
		Edges: []PresetEdge{
			{ID: "e1", From: "n_trigger", FromPort: "out", To: "n_gate", ToPort: "in"},
			{ID: "e2", From: "n_gate", FromPort: "fail", To: "n_notify_fail", ToPort: "in"},
		},
	}
}

func presetNightlyRepoHealth() PresetDefinition {
	return PresetDefinition{
		ID:          "flow-nightly-repo-health",
		Slug:        "nightly-repo-health",
		Title:       "Nightly Repo Health",
		Category:    "Maintenance",
		Description: "Runs on a daily 02:00 cron schedule to inspect code graph context and wiki freshness.",
		Nodes: []PresetNode{
			{
				ID:          "n_trigger",
				Kind:        "trigger.schedule",
				Title:       "Daily 02:00 Schedule",
				Description: "Fires daily at 02:00 local time when working tree is clean.",
				Position:    map[string]float64{"x": 80, "y": 192},
				Config: map[string]any{
					"cron":          "0 2 * * *",
					"timezone":      "Local",
					"skip_if_dirty": true,
				},
			},
			{
				ID:          "n_graph",
				Kind:        "fabrik.graph_explore",
				Title:       "Check Graph Context",
				Description: "Queries .fabrik/graph.db architecture entrypoints.",
				Position:    map[string]float64{"x": 368, "y": 128},
				Config:      map[string]any{"query": "architecture entrypoints", "budget": 4000},
			},
			{
				ID:          "n_wiki",
				Kind:        "fabrik.wiki_ops",
				Title:       "Check Wiki Freshness",
				Description: "Verifies whether repo wiki pages need regeneration.",
				Position:    map[string]float64{"x": 368, "y": 272},
				Config:      map[string]any{"op": "status"},
			},
			{
				ID:          "n_rollup",
				Kind:        "control.parallel_rollup",
				Title:       "Summarize Health",
				Description: "Combines graph and wiki health reports.",
				Position:    map[string]float64{"x": 672, "y": 192},
			},
			{
				ID:          "n_notify",
				Kind:        "connector.notify",
				Title:       "Notify Nightly Health",
				Description: "Sends a desktop summary of scheduled repo health checks.",
				Position:    map[string]float64{"x": 960, "y": 192},
				Config: map[string]any{
					"title":   "Nightly Repo Health Complete",
					"message": "Scheduled graph and wiki health checks completed.",
					"level":   "info",
				},
			},
		},
		Edges: []PresetEdge{
			{ID: "e1", From: "n_trigger", FromPort: "out", To: "n_graph", ToPort: "in"},
			{ID: "e2", From: "n_trigger", FromPort: "out", To: "n_wiki", ToPort: "in"},
			{ID: "e3", From: "n_graph", FromPort: "out", To: "n_rollup", ToPort: "in"},
			{ID: "e4", From: "n_wiki", FromPort: "out", To: "n_rollup", ToPort: "in"},
			{ID: "e5", From: "n_rollup", FromPort: "out", To: "n_notify", ToPort: "in"},
		},
	}
}