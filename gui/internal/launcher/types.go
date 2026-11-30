package launcher

// TargetKind identifies what a Quick Reach item or stack action points to.
type TargetKind string

const (
	KindBinary  TargetKind = "binary"
	KindCLI     TargetKind = "cli"
	KindFile    TargetKind = "file"
	KindImage   TargetKind = "image"
	KindDir     TargetKind = "dir"
	KindURL     TargetKind = "url"
	KindDelay   TargetKind = "delay"
	KindTool    TargetKind = "tool"
	KindStack   TargetKind = "stack"
	KindCommand TargetKind = "command"
)

// OpenAction specifies how a target should be opened or launched.
type OpenAction string

const (
	ActionDefault OpenAction = "default"
	ActionLaunch  OpenAction = "launch"
	ActionOpen    OpenAction = "open"
	ActionEditor  OpenAction = "editor"
	ActionReveal  OpenAction = "reveal"
)

// EditorInfo describes a launchable editor preset for the settings and launcher UIs.
type EditorInfo struct {
	ID        string `json:"id"`
	Label     string `json:"label"`
	Command   string `json:"command,omitempty"`
	Available bool   `json:"available"`
}

// VariableEntry represents a key/value variable used for ${VAR} substitution.
type VariableEntry struct {
	Key      string `json:"key"`
	Value    string `json:"value"`
	IsSecret bool   `json:"is_secret"`
	Enabled  bool   `json:"enabled"`
}

// ProbeResult describes a filesystem path probed for Quick Reach auto-classification.
type ProbeResult struct {
	Kind         TargetKind `json:"kind"`
	Name         string     `json:"name"`
	AbsPath      string     `json:"abs_path"`
	Ext          string     `json:"ext"`
	MimeType     string     `json:"mime_type"`
	Exists       bool       `json:"exists"`
	IsDir        bool       `json:"is_dir"`
	IsExecutable bool       `json:"is_executable"`
}

// DiscoverRequest asks the launcher to locate a binary/CLI on disk or PATH.
type DiscoverRequest struct {
	Command    string   `json:"command"`
	WorkingDir string   `json:"working_dir"`
	ExtraPaths []string `json:"extra_paths"`
}

// DiscoverResult reports whether an executable candidate resolved on the host.
type DiscoverResult struct {
	ResolvedPath    string   `json:"resolved_path"`
	Message         string   `json:"message"`
	CandidatesTried []string `json:"candidates_tried"`
	Found           bool     `json:"found"`
}

// LaunchRequest describes a single item or stack action launch.
type LaunchRequest struct {
	Variables    map[string]string `json:"variables"`
	EditorPreset string            `json:"editor_preset"`
	Action       OpenAction        `json:"action"`
	RunID        string            `json:"run_id"`
	Kind         TargetKind        `json:"kind"`
	WorkingDir   string            `json:"working_dir"`
	ActionName   string            `json:"action_name"`
	ActionID     string            `json:"action_id"`
	StackID      string            `json:"stack_id"`
	Target       string            `json:"target"`
	CustomEditor string            `json:"custom_editor"`
	RawArgs      string            `json:"raw_args"`
	RepoPath     string            `json:"repo_path"`
	ExtraPaths   []string          `json:"extra_paths"`
	Secrets      []string          `json:"secrets"`
	Args         []string          `json:"args"`
	DurationMs   int               `json:"duration_ms"`
	TimeoutSecs  int               `json:"timeout_secs"`
	TrackProcess bool              `json:"track_process"`
	Detached     bool              `json:"detached"`
}

// LaunchResult reports the outcome of launching a single target.
type LaunchResult struct {
	Message        string `json:"message"`
	RunID          string `json:"run_id,omitempty"`
	ResolvedBinary string `json:"resolved_binary,omitempty"`
	WorkingDir     string `json:"working_dir,omitempty"`
	PID            int    `json:"pid,omitempty"`
	Success        bool   `json:"success"`
}

// ExposedPort describes an active listening socket bound by a tracked process or its descendants.
type ExposedPort struct {
	Protocol string `json:"protocol"`
	Address  string `json:"address"`
	URL      string `json:"url,omitempty"`
	Port     int    `json:"port"`
	PID      int    `json:"pid"`
}

// RunningProcess tracks a process spawned by the launcher Manager.
type RunningProcess struct {
	ID         string        `json:"id"`
	StackID    string        `json:"stack_id"`
	ActionID   string        `json:"action_id"`
	ActionName string        `json:"action_name"`
	RunID      string        `json:"run_id"`
	Command    string        `json:"command"`
	WorkingDir string        `json:"working_dir"`
	StartedAt  string        `json:"started_at"`
	Status     string        `json:"status"`
	Ports      []ExposedPort `json:"ports,omitempty"`
	PID        int           `json:"pid"`
}

// LogEvent is emitted over events.Emitter during tracked process execution.
type LogEvent struct {
	RunID     string `json:"run_id"`
	StackID   string `json:"stack_id"`
	ActionID  string `json:"action_id"`
	Level     string `json:"level"`
	Message   string `json:"message"`
	Timestamp string `json:"timestamp"`
}

// ActionStateEvent is emitted when a tracked action starts, finishes, or fails.
type ActionStateEvent struct {
	ExitCode  *int   `json:"exit_code,omitempty"`
	RunID     string `json:"run_id"`
	StackID   string `json:"stack_id"`
	ActionID  string `json:"action_id"`
	Status    string `json:"status"`
	Error     string `json:"error,omitempty"`
	Timestamp string `json:"timestamp"`
	PID       int    `json:"pid,omitempty"`
}

// StackStep defines one ordered step in a Workspace Launcher stack execution.
type StackStep struct {
	OSOverrides map[string]LaunchRequest
	ID          string
	Name        string
	Request     LaunchRequest
}

// StackExecutionPlan defines a multi-step Workspace Launcher run.
type StackExecutionPlan struct {
	Variables   map[string]string
	BrowserOpen func(string) error
	OnStepStart func(step StackStep, runID string, pid int)
	OnStepDone  func(step StackStep, runID string, exitCode *int, errMsg string)
	OnLog       func(ev LogEvent)
	StackID     string
	StackName   string
	RunID       string
	RepoPath    string
	ExtraPaths  []string
	Secrets     []string
	Steps       []StackStep
}
