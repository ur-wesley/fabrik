package settingsfile

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/BurntSushi/toml"
	"github.com/ur-wesley/fabrik/cli/canvasapi"
)

const settingsHeader = "# Fabrik User Preferences\n" +
	"# Stored in AppData/io.w4y.fabrik/settings.toml — external edits reload automatically.\n\n"

// UserSettings is the human-editable user preferences document persisted to settings.toml.
type UserSettings struct {
	Notifications NotificationSettings `toml:"notifications" json:"notifications"`
	Hotkeys       HotkeySettings       `toml:"hotkeys" json:"hotkeys"`
	Models        ModelPickerSettings  `toml:"models" json:"models"`
	Terminal      TerminalSettings     `toml:"terminal" json:"terminal"`
	Editor        EditorSettings       `toml:"editor" json:"editor"`
	Appearance    AppearanceSettings   `toml:"appearance" json:"appearance"`
	PathDisplay   PathDisplaySettings  `toml:"path_display" json:"path_display"`
	Graph         GraphViewSettings    `toml:"graph" json:"graph"`
	Diff          DiffSettings         `toml:"diff" json:"diff"`
	Workflow      WorkflowSettings     `toml:"workflow" json:"workflow"`
	Git           GitSettings          `toml:"git" json:"git"`
	Sync          SyncSettings         `toml:"sync" json:"sync"`
	ChatEngine    ChatEngineSettings   `toml:"chat_engine" json:"chat_engine"`
}

// ChatGateSettings is the [chat_gate] section of settings.toml. It is read
// directly (ChatGateWebDir) and preserved verbatim by Save so the frontend's
// UserSettings model does not need to carry it.
type ChatGateSettings struct {
	// WebDir is the T3 fork web build folder (FABRIK_T3_WEB_DIR overrides it).
	WebDir string `toml:"web_dir" json:"web_dir"`
}

// ChatEngineSettings configures the persistent t3code chat engine backend.
type ChatEngineSettings struct {
	BaseDir    string `toml:"base_dir" json:"base_dir"`       // optional override for T3CODE_HOME ("" = share ~/.t3)
	BinaryPath string `toml:"binary_path" json:"binary_path"` // optional explicit t3 binary path
}

// SyncSettings is the machine-wide sync configuration stored in settings.toml.
// Quick Reach is intentionally absent: it is machine-local and never synced.
type SyncSettings struct {
	Global GlobalSyncSettings `toml:"global" json:"global"`
}

// GlobalSyncSettings mirrors the [sync.global] section of settings.toml.
//
// Quick Reach is intentionally absent: global sync never touches quick-reach.db.
type GlobalSyncSettings struct {
	Enabled  bool     `toml:"enabled" json:"enabled"`
	Dir      string   `toml:"dir" json:"dir"`
	Remote   string   `toml:"remote" json:"remote"`
	Branch   string   `toml:"branch" json:"branch"`
	Include  []string `toml:"include" json:"include"`
	AutoSync bool     `toml:"auto_sync" json:"auto_sync"`
}

type AppearanceSettings struct {
	Theme              string  `toml:"theme" json:"theme"`
	Accent             string  `toml:"accent" json:"accent"`
	Dither             string  `toml:"dither" json:"dither"`
	DitherStrength     float64 `toml:"dither_strength" json:"dither_strength"`
	ReduceTransparency bool    `toml:"reduce_transparency" json:"reduce_transparency"`
	ReduceMotion       string  `toml:"reduce_motion" json:"reduce_motion"`
	Ligatures          bool    `toml:"ligatures" json:"ligatures"`
	Density            string  `toml:"density" json:"density"`
}

type EditorSettings struct {
	Preset        string `toml:"preset" json:"preset"`
	CustomCommand string `toml:"custom_command" json:"custom_command"`
}

type PathDisplaySettings struct {
	Style string `toml:"style" json:"style"`
}

type AlertEventSettings struct {
	Preset string `toml:"preset" json:"preset"`
	Sound  bool   `toml:"sound" json:"sound"`
	OS     bool   `toml:"os" json:"os"`
}

type NotificationSettings struct {
	Events                 map[string]AlertEventSettings `toml:"events" json:"events"`
	Volume                 float64                       `toml:"volume" json:"volume"`
	SoundsEnabled          bool                          `toml:"sounds_enabled" json:"sounds_enabled"`
	OSNotificationsEnabled bool                          `toml:"os_notifications_enabled" json:"os_notifications_enabled"`
	OnlyUnfocusedSounds    bool                          `toml:"only_when_unfocused_sounds" json:"only_when_unfocused_sounds"`
	OnlyUnfocusedOS        bool                          `toml:"only_when_unfocused_os" json:"only_when_unfocused_os"`
}

type HotkeySettings struct {
	Overrides map[string]string `toml:"overrides" json:"overrides"`
}

type WorkflowSettings struct {
	DefaultMode       string `toml:"default_mode" json:"default_mode"`
	Type2Threshold    int    `toml:"type2_threshold" json:"type2_threshold"`
	AutoBuildMaxTasks int    `toml:"auto_build_max_tasks" json:"auto_build_max_tasks"`
	CountdownSec      int    `toml:"countdown_sec" json:"countdown_sec"`
}

type TerminalSettings struct {
	CursorStyle    string `toml:"cursor_style" json:"cursor_style"`
	DefaultShellID string `toml:"default_shell_id" json:"default_shell_id"`
	FontSize       int    `toml:"font_size" json:"font_size"`
	Scrollback     int    `toml:"scrollback" json:"scrollback"`
	CursorBlink    bool   `toml:"cursor_blink" json:"cursor_blink"`
	CopyOnSelect   bool   `toml:"copy_on_select" json:"copy_on_select"`
}

type DiffSettings struct {
	Mode             string `toml:"mode" json:"mode"`
	LineDiffType     string `toml:"line_diff_type" json:"line_diff_type"`
	Wrap             bool   `toml:"wrap" json:"wrap"`
	IgnoreWhitespace bool   `toml:"ignore_whitespace" json:"ignore_whitespace"`
	ShowFileTree     bool   `toml:"show_file_tree" json:"show_file_tree"`
}

type GitSettings struct {
	AutoCommitMessage bool `toml:"auto_commit_message" json:"auto_commit_message"`
}

type ModelSelectionChoice struct {
	Provider string `toml:"provider" json:"provider"`
	Model    string `toml:"model" json:"model"`
}

type ModelPickerSettings struct {
	ThinkingMap map[string]string    `toml:"thinking_map" json:"thinking_map"`
	BuildQueue  ModelSelectionChoice `toml:"build_queue" json:"build_queue"`
	Wiki        ModelSelectionChoice `toml:"wiki" json:"wiki"`
	GitCommit   ModelSelectionChoice `toml:"git_commit" json:"git_commit"`
	Favorites   []string             `toml:"favorites" json:"favorites"`
	Recents     []string             `toml:"recents" json:"recents"`
}

type GraphViewSettings struct {
	Background       string `toml:"background" json:"background"`
	Intensity        string `toml:"intensity" json:"intensity"`
	EdgeStyle        string `toml:"edge_style" json:"edge_style"`
	LayoutDirection  string `toml:"layout_direction" json:"layout_direction"`
	Spacing          int    `toml:"spacing" json:"spacing"`
	SnapToGrid       bool   `toml:"snap_to_grid" json:"snap_to_grid"`
	ShowMinimap      bool   `toml:"show_minimap" json:"show_minimap"`
	MinimapMinimized bool   `toml:"minimap_minimized" json:"minimap_minimized"`
	ShowAutoLinks    bool   `toml:"show_auto_links" json:"show_auto_links"`
}

// DefaultUserSettings returns the factory defaults for settings.toml.
func DefaultUserSettings() UserSettings {
	return UserSettings{
		Appearance: AppearanceSettings{
			Theme:              "system",
			Accent:             "cobalt",
			Dither:             "off",
			DitherStrength:     0.35,
			ReduceTransparency: false,
			ReduceMotion:       "system",
			Ligatures:          true,
			Density:            "default",
		},
		Editor: EditorSettings{Preset: "auto", CustomCommand: ""},
		PathDisplay: PathDisplaySettings{
			Style: "unix",
		},
		Notifications: NotificationSettings{
			SoundsEnabled:          true,
			OSNotificationsEnabled: true,
			OnlyUnfocusedSounds:    false,
			OnlyUnfocusedOS:        true,
			Volume:                 0.45,
			Events: map[string]AlertEventSettings{
				"inputRequired": {Sound: true, OS: true, Preset: "gentle-bell"},
				"chatReady":     {Sound: true, OS: true, Preset: "soft-chime"},
				"jobReady":      {Sound: true, OS: true, Preset: "warm-marimba"},
				"errorAlert":    {Sound: false, OS: false, Preset: "singing-bowl"},
			},
		},
		Hotkeys: HotkeySettings{
			Overrides: map[string]string{},
		},
		Workflow: WorkflowSettings{
			DefaultMode:       "guided",
			Type2Threshold:    70,
			AutoBuildMaxTasks: 3,
			CountdownSec:      5,
		},
		Terminal: TerminalSettings{
			FontSize:       13,
			CursorStyle:    "bar",
			CursorBlink:    true,
			CopyOnSelect:   false,
			Scrollback:     10000,
			DefaultShellID: "",
		},
		Diff: DiffSettings{
			Mode:             "unified",
			Wrap:             false,
			IgnoreWhitespace: false,
			LineDiffType:     "word-alt",
			ShowFileTree:     true,
		},
		Git: GitSettings{
			AutoCommitMessage: true,
		},
		Sync: SyncSettings{
			Global: GlobalSyncSettings{
				Enabled: false,
				Branch:  "main",
				Include: []string{"memory", "canvas", "flows"},
			},
		},
		ChatEngine: ChatEngineSettings{
			BaseDir:    "",
			BinaryPath: "",
		},
		Models: ModelPickerSettings{
			Favorites:   []string{},
			Recents:     []string{},
			ThinkingMap: map[string]string{},
			BuildQueue:  ModelSelectionChoice{},
			Wiki:        ModelSelectionChoice{Provider: "opencode"},
			GitCommit:   ModelSelectionChoice{Provider: "opencode"},
		},
		Graph: GraphViewSettings{
			Background:       "dots",
			Spacing:          24,
			Intensity:        "medium",
			EdgeStyle:        "curved",
			LayoutDirection:  "RIGHT",
			SnapToGrid:       true,
			ShowMinimap:      true,
			MinimapMinimized: false,
			ShowAutoLinks:    true,
		},
	}
}

// Normalize clamps and canonicalizes all fields against allowed values.
// normalizeEnum returns the canonical allowed option matching value
// (case-insensitive), or fallback when nothing matches.
func normalizeEnum(value, fallback string, allowed ...string) string {
	v := strings.ToLower(strings.TrimSpace(value))
	for _, a := range allowed {
		if v == strings.ToLower(a) {
			return a
		}
	}
	return fallback
}

func Normalize(in UserSettings) UserSettings {
	def := DefaultUserSettings()
	out := in

	out.Appearance.Theme = normalizeEnum(out.Appearance.Theme, def.Appearance.Theme, "light", "dark", "system")
	out.Appearance.Accent = normalizeEnum(
		out.Appearance.Accent, def.Appearance.Accent,
		"cobalt", "indigo", "emerald", "amber", "rose", "graphite",
	)
	out.Appearance.Dither = normalizeEnum(out.Appearance.Dither, def.Appearance.Dither, "off", "bayer", "grain", "halftone")
	if math.IsNaN(out.Appearance.DitherStrength) || math.IsInf(out.Appearance.DitherStrength, 0) {
		out.Appearance.DitherStrength = def.Appearance.DitherStrength
	} else {
		out.Appearance.DitherStrength = math.Min(1, math.Max(0, out.Appearance.DitherStrength))
	}
	out.Appearance.ReduceMotion = normalizeEnum(
		out.Appearance.ReduceMotion, def.Appearance.ReduceMotion,
		"system", "reduce",
	)
	out.Appearance.Density = normalizeEnum(
		out.Appearance.Density, def.Appearance.Density,
		"compact", "default", "comfortable",
	)

	out.Editor.Preset = normalizeEnum(
		out.Editor.Preset, def.Editor.Preset,
		"auto", "cursor", "vscode", "zed", "windsurf", "system", "custom",
	)

	out.PathDisplay.Style = normalizeEnum(out.PathDisplay.Style, def.PathDisplay.Style, "unix", "native")

	if math.IsNaN(out.Notifications.Volume) || math.IsInf(out.Notifications.Volume, 0) {
		out.Notifications.Volume = def.Notifications.Volume
	} else {
		out.Notifications.Volume = math.Min(1, math.Max(0, out.Notifications.Volume))
	}
	if out.Notifications.Events == nil {
		out.Notifications.Events = map[string]AlertEventSettings{}
	}
	for k, evDef := range def.Notifications.Events {
		cur, ok := out.Notifications.Events[k]
		if !ok {
			out.Notifications.Events[k] = evDef
			continue
		}
		if strings.TrimSpace(cur.Preset) == "" {
			cur.Preset = evDef.Preset
		}
		out.Notifications.Events[k] = cur
	}

	if out.Hotkeys.Overrides == nil {
		out.Hotkeys.Overrides = map[string]string{}
	}

	out.Workflow.DefaultMode = normalizeEnum(
		out.Workflow.DefaultMode, def.Workflow.DefaultMode,
		"manual", "guided", "autopilot",
	)
	out.Workflow.Type2Threshold = clampInt(out.Workflow.Type2Threshold, 50, 100, def.Workflow.Type2Threshold)
	out.Workflow.AutoBuildMaxTasks = clampInt(out.Workflow.AutoBuildMaxTasks, 1, 20, def.Workflow.AutoBuildMaxTasks)
	if out.Workflow.CountdownSec < 0 || out.Workflow.CountdownSec > 30 {
		out.Workflow.CountdownSec = clampInt(out.Workflow.CountdownSec, 0, 30, def.Workflow.CountdownSec)
	}

	out.Terminal.FontSize = clampInt(out.Terminal.FontSize, 10, 24, def.Terminal.FontSize)
	out.Terminal.CursorStyle = normalizeEnum(
		out.Terminal.CursorStyle, def.Terminal.CursorStyle,
		"block", "underline", "bar",
	)
	out.Terminal.Scrollback = clampInt(out.Terminal.Scrollback, 1000, 50000, def.Terminal.Scrollback)

	out.Diff.Mode = normalizeEnum(out.Diff.Mode, def.Diff.Mode, "unified", "split")
	out.Diff.LineDiffType = normalizeEnum(
		out.Diff.LineDiffType, def.Diff.LineDiffType,
		"word-alt", "word", "char", "none",
	)

	if out.Models.Favorites == nil {
		out.Models.Favorites = []string{}
	}
	if out.Models.Recents == nil {
		out.Models.Recents = []string{}
	}
	if out.Models.ThinkingMap == nil {
		out.Models.ThinkingMap = map[string]string{}
	}

	out.Graph.Background = normalizeEnum(
		out.Graph.Background, def.Graph.Background,
		"dots", "grid", "cross", "none",
	)
	if out.Graph.Spacing != 16 && out.Graph.Spacing != 24 && out.Graph.Spacing != 36 {
		out.Graph.Spacing = def.Graph.Spacing
	}
	out.Graph.Intensity = normalizeEnum(
		out.Graph.Intensity, def.Graph.Intensity,
		"subtle", "medium", "strong",
	)
	out.Graph.EdgeStyle = normalizeEnum(out.Graph.EdgeStyle, def.Graph.EdgeStyle, "curved", "straight")
	out.Graph.LayoutDirection = normalizeEnum(
		out.Graph.LayoutDirection, def.Graph.LayoutDirection,
		"RIGHT", "DOWN",
	)

	out.Sync.Global = normalizeGlobalSyncSettings(out.Sync.Global, def.Sync.Global)

	out.ChatEngine.BaseDir = strings.TrimSpace(out.ChatEngine.BaseDir)
	out.ChatEngine.BinaryPath = strings.TrimSpace(out.ChatEngine.BinaryPath)

	return out
}

// normalizeGlobalSyncSettings sanitizes [sync.global] while preserving user values.
// Quick Reach is never a valid include target.
func normalizeGlobalSyncSettings(in, def GlobalSyncSettings) GlobalSyncSettings {
	out := in
	out.Dir = strings.TrimSpace(out.Dir)
	out.Remote = strings.TrimSpace(out.Remote)
	out.Branch = strings.TrimSpace(out.Branch)
	if out.Branch == "" {
		out.Branch = def.Branch
	}
	out.Include = normalizeGlobalSyncInclude(out.Include, def.Include)
	return out
}

func normalizeGlobalSyncInclude(in, def []string) []string {
	allowed := map[string]bool{"memory": true, "canvas": true, "flows": true}
	out := make([]string, 0, len(in))
	seen := map[string]bool{}
	for _, raw := range in {
		v := strings.ToLower(strings.TrimSpace(raw))
		if v == "quickreach" || v == "quick-reach" || v == "quick_reach" {
			continue
		}
		if !allowed[v] || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	if len(out) == 0 {
		return append([]string(nil), def...)
	}
	return out
}

func clampInt(v, minV, maxV, fallback int) int {
	if v == 0 && minV > 0 {
		return fallback
	}
	if v < minV {
		return minV
	}
	if v > maxV {
		return maxV
	}
	return v
}

// Store manages reading, atomic saving, and change-watching for settings.toml.
type Store struct {
	pathFn   func() (string, error)
	mu       sync.Mutex
	lastHash [32]byte
	hasHash  bool
}

// NewStore returns a settings.toml store using canvasapi.SettingsTOMLPath by default.
func NewStore(pathFn func() (string, error)) *Store {
	if pathFn == nil {
		pathFn = canvasapi.SettingsTOMLPath
	}
	return &Store{pathFn: pathFn}
}

// Path returns the resolved settings.toml path.
func (s *Store) Path() (string, error) {
	return s.pathFn()
}

// Exists reports whether settings.toml already exists on disk.
func (s *Store) Exists() bool {
	p, err := s.pathFn()
	if err != nil {
		return false
	}
	fi, err := os.Stat(p)
	return err == nil && !fi.IsDir()
}

// LoadOrInit loads settings.toml (creating it with defaults if missing).
func (s *Store) LoadOrInit() (UserSettings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, err := s.pathFn()
	if err != nil {
		return DefaultUserSettings(), err
	}
	raw, err := os.ReadFile(p) //nolint:gosec // internal store path
	if errors.Is(err, os.ErrNotExist) {
		def := DefaultUserSettings()
		if werr := s.writeLocked(p, def); werr != nil {
			return def, werr
		}
		return def, nil
	}
	if err != nil {
		return DefaultUserSettings(), err
	}
	cfg := DefaultUserSettings()
	if _, decErr := toml.Decode(string(raw), &cfg); decErr != nil {
		return DefaultUserSettings(), decErr
	}
	s.lastHash = sha256.Sum256(raw)
	s.hasHash = true
	return Normalize(cfg), nil
}

// Save normalizes and atomically writes settings.toml.
func (s *Store) Save(in UserSettings) (UserSettings, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, err := s.pathFn()
	if err != nil {
		return in, err
	}
	clean := Normalize(in)
	if err := s.writeLocked(p, clean); err != nil {
		return clean, err
	}
	return clean, nil
}

// ChatGateWebDir reads [chat_gate].web_dir without loading the whole user
// settings document. A missing file or section returns "".
func (s *Store) ChatGateWebDir() (string, error) {
	p, err := s.pathFn()
	if err != nil {
		return "", err
	}
	raw, err := os.ReadFile(p) //nolint:gosec // internal store path
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	var doc struct {
		ChatGate ChatGateSettings `toml:"chat_gate"`
	}
	if _, err := toml.Decode(string(raw), &doc); err != nil {
		return "", err
	}
	return strings.TrimSpace(doc.ChatGate.WebDir), nil
}

// SetChatGateWebDir stores [chat_gate].web_dir and keeps every other setting.
func (s *Store) SetChatGateWebDir(dir string) error {
	cfg, err := s.LoadOrInit()
	if err != nil {
		return err
	}
	var section bytes.Buffer
	if err := toml.NewEncoder(&section).Encode(struct {
		ChatGate ChatGateSettings `toml:"chat_gate"`
	}{ChatGateSettings{WebDir: strings.TrimSpace(dir)}}); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	p, err := s.pathFn()
	if err != nil {
		return err
	}
	return s.writeWithChatGateLocked(p, cfg, section.String())
}

// extractTOMLSection returns a top-level [name] section verbatim, including
// key/values up to the next top-level table or EOF.
func extractTOMLSection(raw []byte, name string) string {
	lines := strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n")
	start := -1
	header := "[" + name + "]"
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if start < 0 {
			if trimmed == header {
				start = i
			}
			continue
		}
		if strings.HasPrefix(trimmed, "[") && !strings.HasPrefix(trimmed, "[[") {
			return strings.Join(lines[start:i], "\n") + "\n"
		}
	}
	if start < 0 {
		return ""
	}
	return strings.Join(lines[start:], "\n")
}

func (s *Store) writeLocked(p string, cfg UserSettings) error {
	// The frontend does not carry chat_gate; keep any user-edited section.
	preservedChatGate := ""
	if existing, err := os.ReadFile(p); err == nil { //nolint:gosec // internal store path
		preservedChatGate = extractTOMLSection(existing, "chat_gate")
	}
	return s.writeWithChatGateLocked(p, cfg, preservedChatGate)
}

func (s *Store) writeWithChatGateLocked(p string, cfg UserSettings, chatGate string) error {
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		return err
	}
	var buf bytes.Buffer
	buf.WriteString(settingsHeader)
	enc := toml.NewEncoder(&buf)
	if err := enc.Encode(cfg); err != nil {
		return err
	}
	if chatGate != "" {
		buf.WriteString("\n")
		buf.WriteString(chatGate)
		if !strings.HasSuffix(buf.String(), "\n") {
			buf.WriteString("\n")
		}
	}
	data := buf.Bytes()
	dir := filepath.Dir(p)
	f, err := os.CreateTemp(dir, filepath.Base(p)+".*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	if cerr := f.Chmod(0o600); cerr != nil {
		//nolint:errcheck // best-effort: temp cleanup on chmod failure.
		_ = f.Close()
		//nolint:errcheck // best-effort: temp cleanup on chmod failure.
		_ = os.Remove(tmp)
		return cerr
	}
	if _, err := f.Write(data); err != nil {
		//nolint:errcheck // best-effort: temp cleanup on a failing write; the write error is returned.
		_ = f.Close()
		//nolint:errcheck // best-effort: temp cleanup on a failing write; the write error is returned.
		_ = os.Remove(tmp)
		return err
	}
	if err := f.Sync(); err != nil {
		//nolint:errcheck // best-effort: temp cleanup on a failing sync; the sync error is returned.
		_ = f.Close()
		//nolint:errcheck // best-effort: temp cleanup on a failing sync; the sync error is returned.
		_ = os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		//nolint:errcheck // best-effort: temp cleanup on a failing close; the close error is returned.
		_ = os.Remove(tmp)
		return err
	}
	if err := renameWithRetry(tmp, p); err != nil {
		//nolint:errcheck // best-effort: temp cleanup on a failing rename; the rename error is returned.
		_ = os.Remove(tmp)
		return err
	}
	s.lastHash = sha256.Sum256(data)
	s.hasHash = true
	return nil
}

func renameWithRetry(src, dst string) error {
	var err error
	attempts := 1
	if runtime.GOOS == "windows" {
		attempts = 6
	}
	for i := range attempts {
		err = os.Rename(src, dst)
		if err == nil {
			return nil
		}
		if i < attempts-1 {
			time.Sleep(time.Duration(i+1) * 15 * time.Millisecond)
		}
	}
	return err
}

// CheckExternalChange reloads settings.toml if its content hash changed outside Save().
func (s *Store) CheckExternalChange() (UserSettings, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, err := s.pathFn()
	if err != nil {
		return UserSettings{}, false
	}
	raw, err := os.ReadFile(p) //nolint:gosec // internal store path
	if err != nil {
		return UserSettings{}, false
	}
	sum := sha256.Sum256(raw)
	if s.hasHash && sum == s.lastHash {
		return UserSettings{}, false
	}
	cfg := DefaultUserSettings()
	if _, err := toml.Decode(string(raw), &cfg); err != nil {
		return UserSettings{}, false
	}
	s.lastHash = sum
	s.hasHash = true
	return Normalize(cfg), true
}

// Watch polls settings.toml for external edits until ctx is canceled.
func (s *Store) Watch(ctx context.Context, interval time.Duration, onChange func(UserSettings)) {
	if interval <= 0 {
		interval = 1500 * time.Millisecond
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if updated, changed := s.CheckExternalChange(); changed && onChange != nil {
				onChange(updated)
			}
		}
	}
}

// ApplyPatchJSON merges partial JSON fields onto current settings (used by legacy import).
func (s *Store) ApplyPatchJSON(rawJSON []byte) (UserSettings, error) {
	cur, err := s.LoadOrInit()
	if err != nil {
		cur = DefaultUserSettings()
	}
	if len(bytes.TrimSpace(rawJSON)) == 0 {
		return cur, nil
	}
	if err := json.Unmarshal(rawJSON, &cur); err != nil {
		return cur, err
	}
	return s.Save(cur)
}
