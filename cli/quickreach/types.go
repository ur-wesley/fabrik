package quickreach

// Group organizes Quick Reach items in the sidebar.
type Group struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Icon       string `json:"icon"`
	Color      string `json:"color"`
	Collapsed  bool   `json:"collapsed"`
	SortOrder  int    `json:"sort_order"`
	ProjectKey string `json:"project_key"`
	CreatedAt  string `json:"created_at"`
	UpdatedAt  string `json:"updated_at"`
}

// Item is a Quick Reach shortcut (binary, file, image, dir, url, command, or pinned stack).
type Item struct {
	ID           string `json:"id"`
	Label        string `json:"label"`
	Kind         string `json:"kind"`
	Target       string `json:"target"`
	Args         string `json:"args"`
	WorkingDir   string `json:"working_dir"`
	OpenWith     string `json:"open_with"`
	GroupID      string `json:"group_id"`
	StackID      string `json:"stack_id"`
	ProjectKey   string `json:"project_key"`
	Icon         string `json:"icon"`
	Color        string `json:"color"`
	PinnedToRail bool   `json:"pinned_to_rail"`
	SortOrder    int    `json:"sort_order"`
	UseCount     int    `json:"use_count"`
	LastUsedAt   string `json:"last_used_at"`
	CreatedAt    string `json:"created_at"`
	UpdatedAt    string `json:"updated_at"`
}

// Stack is a WorkspaceLauncher multi-action environment stack.
type Stack struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Icon        string `json:"icon"`
	Color       string `json:"color"`
	ProjectKey  string `json:"project_key"`
	SortOrder   int    `json:"sort_order"`
	CreatedAt   string `json:"created_at"`
	UpdatedAt   string `json:"updated_at"`
}

// StackAction is an ordered step inside a Stack.
type StackAction struct {
	ID               string `json:"id"`
	StackID          string `json:"stack_id"`
	Name             string `json:"name"`
	ActionType       string `json:"action_type"`
	ConfigJSON       string `json:"config_json"`
	DependenciesJSON string `json:"dependencies_json"`
	TimeoutSeconds   int    `json:"timeout_seconds"`
	Detached         bool   `json:"detached"`
	TrackProcess     bool   `json:"track_process"`
	AutoLaunch       bool   `json:"auto_launch"`
	OSOverridesJSON  string `json:"os_overrides_json"`
	SortOrder        int    `json:"sort_order"`
	CreatedAt        string `json:"created_at"`
	UpdatedAt        string `json:"updated_at"`
}

// Variable defines a ${KEY} variable globally (StackID == "") or scoped to a Stack.
type Variable struct {
	ID        string `json:"id"`
	StackID   string `json:"stack_id"`
	Key       string `json:"key"`
	Value     string `json:"value"`
	IsSecret  bool   `json:"is_secret"`
	Enabled   bool   `json:"enabled"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

// Tool is a reusable binary or CLI preset for WorkspaceLauncher actions.
type Tool struct {
	ID               string `json:"id"`
	Name             string `json:"name"`
	Description      string `json:"description"`
	Icon             string `json:"icon"`
	Enabled          bool   `json:"enabled"`
	ToolType         string `json:"tool_type"`
	Template         string `json:"template"`
	PlaceholdersJSON string `json:"placeholders_json"`
	Category         string `json:"category"`
	CreatedAt        string `json:"created_at"`
	UpdatedAt        string `json:"updated_at"`
}

// RunRecord persists one action execution inside a Stack run.
type RunRecord struct {
	ID           string `json:"id"`
	StackID      string `json:"stack_id"`
	ActionID     string `json:"action_id"`
	Status       string `json:"status"`
	PID          int    `json:"pid"`
	StartedAt    string `json:"started_at"`
	CompletedAt  string `json:"completed_at"`
	ExitCode     *int   `json:"exit_code,omitempty"`
	ErrorMessage string `json:"error_message"`
	CreatedAt    string `json:"created_at"`
}

// LogRecord persists one stdout/stderr/info line for a Stack run.
type LogRecord struct {
	ID        int64  `json:"id"`
	RunID     string `json:"run_id"`
	StackID   string `json:"stack_id"`
	ActionID  string `json:"action_id"`
	Level     string `json:"level"`
	Message   string `json:"message"`
	Timestamp string `json:"timestamp"`
}

// Prefs stores all Quick Reach & WorkspaceLauncher UI/runtime preferences in SQLite (no localStorage).
type Prefs struct {
	SortMode            string   `json:"sort_mode"`
	GroupMode           string   `json:"group_mode"`
	ScopeFilter         string   `json:"scope_filter"`
	PanelTab            string   `json:"panel_tab"`
	DropCollapsed       bool     `json:"drop_collapsed"`
	QuickReachCollapsed bool     `json:"quick_reach_collapsed"`
	SidebarSplitRatio   []int    `json:"sidebar_split_ratio"`
	ExtraPathDirs       []string `json:"extra_path_dirs"`
	LogRetentionDays    int      `json:"log_retention_days"`
}

// State is the full SQLite snapshot returned to the frontend.
type State struct {
	Groups    []Group       `json:"groups"`
	Items     []Item        `json:"items"`
	Stacks    []Stack       `json:"stacks"`
	Actions   []StackAction `json:"actions"`
	Variables []Variable    `json:"variables"`
	Tools     []Tool        `json:"tools"`
	Prefs     Prefs         `json:"prefs"`
	Runs      []RunRecord   `json:"runs"`
}

// ExportBundle serializes Quick Reach + WorkspaceLauncher data for backup/sharing.
type ExportBundle struct {
	Version   int           `json:"version"`
	Groups    []Group       `json:"groups"`
	Items     []Item        `json:"items"`
	Stacks    []Stack       `json:"stacks"`
	Actions   []StackAction `json:"actions"`
	Variables []Variable    `json:"variables"`
	Tools     []Tool        `json:"tools"`
}
