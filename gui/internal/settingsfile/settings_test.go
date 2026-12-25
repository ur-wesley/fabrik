package settingsfile

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStoreLoadSaveAndExternalReload(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.toml")
	st := NewStore(func() (string, error) { return path, nil })

	cfg, err := st.LoadOrInit()
	if err != nil {
		t.Fatalf("LoadOrInit: %v", err)
	}
	if cfg.Appearance.Theme != "system" || cfg.Workflow.Type2Threshold != 70 {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
	if _, statErr := os.Stat(path); statErr != nil {
		t.Fatalf("expected settings.toml to be created: %v", statErr)
	}

	cfg.Appearance.Theme = "dark"
	cfg.Terminal.FontSize = 99 // clamped to 24
	cfg.Hotkeys.Overrides["workspace.quickOpen"] = "Mod+P"
	saved, err := st.Save(cfg)
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	if saved.Terminal.FontSize != 24 {
		t.Fatalf("expected FontSize clamped to 24, got %d", saved.Terminal.FontSize)
	}

	// Self-writes should not trigger external change.
	if _, changed := st.CheckExternalChange(); changed {
		t.Fatalf("expected no external change after Save")
	}

	// Simulate manual user edit in external editor.
	if err := os.WriteFile(path, []byte("[appearance]\ntheme = \"light\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	reloaded, changed := st.CheckExternalChange()
	if !changed {
		t.Fatalf("expected CheckExternalChange to detect external edit")
	}
	if reloaded.Appearance.Theme != "light" || !reloaded.Notifications.SoundsEnabled {
		t.Fatalf("expected partial TOML to keep defaults: %+v", reloaded)
	}
}

func TestSyncGlobalRoundTripsAndNeverIncludesQuickReach(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.toml")
	st := NewStore(func() (string, error) { return path, nil })

	cfg, err := st.LoadOrInit()
	if err != nil {
		t.Fatalf("LoadOrInit: %v", err)
	}
	cfg.Sync.Global = GlobalSyncSettings{
		Enabled:  true,
		Dir:      "/home/user/.fabrik/global-sync",
		Remote:   "git@example.com:me/fabrik-sync.git",
		Branch:   "",
		Include:  []string{"memory", "quickreach", "canvas", "memory", "unknown"},
		AutoSync: true,
	}
	saved, err := st.Save(cfg)
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	if saved.Sync.Global.Branch != "main" {
		t.Fatalf("expected branch default main, got %q", saved.Sync.Global.Branch)
	}
	if strings.Join(saved.Sync.Global.Include, ",") != "memory,canvas" {
		t.Fatalf("expected sanitized include, got %v", saved.Sync.Global.Include)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "[sync.global]") {
		t.Fatalf("expected [sync.global] in settings.toml:\n%s", raw)
	}
	if strings.Contains(strings.ToLower(string(raw)), "quickreach") {
		t.Fatalf("settings.toml must never contain Quick Reach sync:\n%s", raw)
	}

	reloaded, err := st.LoadOrInit()
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if !reloaded.Sync.Global.Enabled || reloaded.Sync.Global.Remote != cfg.Sync.Global.Remote {
		t.Fatalf("expected [sync.global] to survive save+reload, got %+v", reloaded.Sync.Global)
	}
}

func TestSyncGlobalDefaultsWhenAbsent(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.toml")
	st := NewStore(func() (string, error) { return path, nil })

	def := DefaultUserSettings()
	if def.Sync.Global.Branch != "main" {
		t.Fatalf("expected default branch main, got %q", def.Sync.Global.Branch)
	}
	if strings.Join(def.Sync.Global.Include, ",") != "memory,canvas,flows" {
		t.Fatalf("expected default include, got %v", def.Sync.Global.Include)
	}

	// A file without [sync.global] keeps defaults; saving it writes the section
	// so store.SaveGlobalSyncConfig and this store never disagree.
	if err := os.WriteFile(path, []byte("[appearance]\ntheme = \"dark\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	loaded, err := st.LoadOrInit()
	if err != nil {
		t.Fatalf("LoadOrInit: %v", err)
	}
	if loaded.Sync.Global.Branch != "main" || len(loaded.Sync.Global.Include) != 3 {
		t.Fatalf("expected [sync.global] defaults, got %+v", loaded.Sync.Global)
	}
	if _, err := st.Save(loaded); err != nil {
		t.Fatalf("Save: %v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "[sync.global]") {
		t.Fatalf("expected Save to emit [sync.global]:\n%s", raw)
	}
}

func TestDefaultAppearanceSettings(t *testing.T) {
	app := DefaultUserSettings().Appearance
	if app.Accent != "cobalt" {
		t.Fatalf("expected default accent cobalt, got %q", app.Accent)
	}
	if app.Dither != "off" {
		t.Fatalf("expected default dither off, got %q", app.Dither)
	}
	if app.DitherStrength != 0.35 {
		t.Fatalf("expected default dither strength 0.35, got %v", app.DitherStrength)
	}
	if app.ReduceTransparency {
		t.Fatalf("expected default reduce transparency false")
	}
	if app.ReduceMotion != "system" {
		t.Fatalf("expected default reduce motion system, got %q", app.ReduceMotion)
	}
	if !app.Ligatures {
		t.Fatalf("expected default ligatures true")
	}
	if app.Density != "default" {
		t.Fatalf("expected default density default, got %q", app.Density)
	}
}

func TestNormalizeAppearanceEnumsToDefaults(t *testing.T) {
	in := DefaultUserSettings()
	in.Appearance.Theme = "neon"
	in.Appearance.Accent = "purple"
	in.Appearance.Dither = "noise"
	in.Appearance.ReduceMotion = "bogus"
	in.Appearance.Density = "huge"

	out := Normalize(in)
	if out.Appearance.Theme != "system" {
		t.Fatalf("expected theme canonicalized to system, got %q", out.Appearance.Theme)
	}
	if out.Appearance.Accent != "cobalt" {
		t.Fatalf("expected accent canonicalized to cobalt, got %q", out.Appearance.Accent)
	}
	if out.Appearance.Dither != "off" {
		t.Fatalf("expected dither canonicalized to off, got %q", out.Appearance.Dither)
	}
	if out.Appearance.ReduceMotion != "system" {
		t.Fatalf("expected reduce motion canonicalized to system, got %q", out.Appearance.ReduceMotion)
	}
	if out.Appearance.Density != "default" {
		t.Fatalf("expected density canonicalized to default, got %q", out.Appearance.Density)
	}
}

func TestNormalizeAppearanceAcceptsValidEnums(t *testing.T) {
	in := DefaultUserSettings()
	in.Appearance.Theme = "Dark"
	in.Appearance.Accent = "EMERALD"
	in.Appearance.Dither = "Halftone"
	in.Appearance.ReduceMotion = "Reduce"
	in.Appearance.Density = "Comfortable"

	out := Normalize(in)
	if out.Appearance.Theme != "dark" {
		t.Fatalf("expected theme dark, got %q", out.Appearance.Theme)
	}
	if out.Appearance.Accent != "emerald" {
		t.Fatalf("expected accent emerald, got %q", out.Appearance.Accent)
	}
	if out.Appearance.Dither != "halftone" {
		t.Fatalf("expected dither halftone, got %q", out.Appearance.Dither)
	}
	if out.Appearance.ReduceMotion != "reduce" {
		t.Fatalf("expected reduce motion reduce, got %q", out.Appearance.ReduceMotion)
	}
	if out.Appearance.Density != "comfortable" {
		t.Fatalf("expected density comfortable, got %q", out.Appearance.Density)
	}
}

func TestNormalizeAppearanceDitherStrength(t *testing.T) {
	cases := []struct {
		name string
		in   float64
		want float64
	}{
		{name: "below range clamps to zero", in: -0.5, want: 0},
		{name: "null means zero", in: 0, want: 0},
		{name: "midpoint preserved", in: 0.6, want: 0.6},
		{name: "one preserved", in: 1, want: 1},
		{name: "above range clamps to one", in: 2.5, want: 1},
		{name: "NaN falls back to default", in: math.NaN(), want: 0.35},
		{name: "positive infinity falls back to default", in: math.Inf(1), want: 0.35},
		{name: "negative infinity falls back to default", in: math.Inf(-1), want: 0.35},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := DefaultUserSettings()
			in.Appearance.DitherStrength = tc.in
			out := Normalize(in)
			if out.Appearance.DitherStrength != tc.want {
				t.Fatalf("expected dither strength %v, got %v", tc.want, out.Appearance.DitherStrength)
			}
		})
	}
}

func TestPartialAppearanceTOMLPreservesDefaults(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.toml")
	st := NewStore(func() (string, error) { return path, nil })

	if err := os.WriteFile(path, []byte("[appearance]\ntheme = \"light\"\ndither = \"bayer\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	loaded, err := st.LoadOrInit()
	if err != nil {
		t.Fatalf("LoadOrInit: %v", err)
	}
	app := loaded.Appearance
	if app.Theme != "light" {
		t.Fatalf("expected theme light, got %q", app.Theme)
	}
	if app.Dither != "bayer" {
		t.Fatalf("expected dither bayer, got %q", app.Dither)
	}
	if app.Accent != "cobalt" {
		t.Fatalf("expected accent default cobalt, got %q", app.Accent)
	}
	if app.DitherStrength != 0.35 {
		t.Fatalf("expected dither strength default 0.35, got %v", app.DitherStrength)
	}
	if !app.Ligatures {
		t.Fatalf("expected ligatures default true")
	}
	if app.ReduceTransparency {
		t.Fatalf("expected reduce transparency default false")
	}
	if app.ReduceMotion != "system" {
		t.Fatalf("expected reduce motion default system, got %q", app.ReduceMotion)
	}
	if app.Density != "default" {
		t.Fatalf("expected density default default, got %q", app.Density)
	}
}

func TestAppearanceRoundTripsAllFields(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.toml")
	st := NewStore(func() (string, error) { return path, nil })

	cfg, err := st.LoadOrInit()
	if err != nil {
		t.Fatalf("LoadOrInit: %v", err)
	}
	cfg.Appearance = AppearanceSettings{
		Theme:              "dark",
		Accent:             "rose",
		Dither:             "grain",
		DitherStrength:     0.72,
		ReduceTransparency: true,
		ReduceMotion:       "reduce",
		Ligatures:          false,
		Density:            "compact",
	}
	if _, err := st.Save(cfg); err != nil {
		t.Fatalf("Save: %v", err)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"[appearance]",
		`theme = "dark"`,
		`accent = "rose"`,
		`dither = "grain"`,
		"dither_strength = 0.72",
		"reduce_transparency = true",
		`reduce_motion = "reduce"`,
		"ligatures = false",
		`density = "compact"`,
	} {
		if !strings.Contains(string(raw), want) {
			t.Fatalf("expected %q in settings.toml:\n%s", want, raw)
		}
	}

	reloaded, err := st.LoadOrInit()
	if err != nil {
		t.Fatalf("LoadOrInit after save: %v", err)
	}
	if reloaded.Appearance != cfg.Appearance {
		t.Fatalf("expected appearance round-trip %+v, got %+v", cfg.Appearance, reloaded.Appearance)
	}
	if reloaded.Appearance.Ligatures {
		t.Fatalf("expected ligatures false to survive round-trip")
	}
	if !reloaded.Appearance.ReduceTransparency {
		t.Fatalf("expected reduce transparency true to survive round-trip")
	}
}

func TestDefaultChatEngineSettings(t *testing.T) {
	ce := DefaultUserSettings().ChatEngine
	if ce.BaseDir != "" {
		t.Fatalf("expected default chat engine base_dir empty, got %q", ce.BaseDir)
	}
	if ce.BinaryPath != "" {
		t.Fatalf("expected default chat engine binary_path empty, got %q", ce.BinaryPath)
	}
}

func TestNormalizeChatEngineSettings(t *testing.T) {
	cases := []struct {
		name       string
		baseDir    string
		binaryPath string
		wantBase   string
		wantBin    string
	}{
		{name: "empty paths stay empty"},
		{
			name:       "paths trimmed",
			baseDir:    "  /home/user/.t3  ",
			binaryPath: "\t/usr/local/bin/t3\n",
			wantBase:   "/home/user/.t3",
			wantBin:    "/usr/local/bin/t3",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := DefaultUserSettings()
			in.ChatEngine = ChatEngineSettings{
				BaseDir:    tc.baseDir,
				BinaryPath: tc.binaryPath,
			}
			out := Normalize(in)
			if out.ChatEngine.BaseDir != tc.wantBase {
				t.Fatalf("expected base_dir %q, got %q", tc.wantBase, out.ChatEngine.BaseDir)
			}
			if out.ChatEngine.BinaryPath != tc.wantBin {
				t.Fatalf("expected binary_path %q, got %q", tc.wantBin, out.ChatEngine.BinaryPath)
			}
		})
	}
}

func TestChatEngineDefaultsWhenAbsent(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.toml")
	st := NewStore(func() (string, error) { return path, nil })

	// Existing settings.toml without [chat_engine] keeps chat engine defaults.
	if err := os.WriteFile(path, []byte("[appearance]\ntheme = \"dark\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	loaded, err := st.LoadOrInit()
	if err != nil {
		t.Fatalf("LoadOrInit: %v", err)
	}
	if loaded.ChatEngine.BaseDir != "" || loaded.ChatEngine.BinaryPath != "" {
		t.Fatalf("expected default chat engine settings, got %+v", loaded.ChatEngine)
	}
	if loaded.Appearance.Theme != "dark" {
		t.Fatalf("expected existing appearance theme preserved, got %q", loaded.Appearance.Theme)
	}
}

func TestChatEngineLegacyModeIgnoredOnDecode(t *testing.T) {
	for _, mode := range []string{"t3", "legacy"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "settings.toml")
			st := NewStore(func() (string, error) { return path, nil })

			tomlBody := "[chat_engine]\nmode = \"" + mode + "\"\nbase_dir = \"/data/t3\"\nbinary_path = \"/usr/local/bin/t3\"\n"
			if err := os.WriteFile(path, []byte(tomlBody), 0o644); err != nil {
				t.Fatal(err)
			}
			loaded, err := st.LoadOrInit()
			if err != nil {
				t.Fatalf("LoadOrInit with legacy mode=%q: %v", mode, err)
			}
			if loaded.ChatEngine.BaseDir != "/data/t3" || loaded.ChatEngine.BinaryPath != "/usr/local/bin/t3" {
				t.Fatalf("unexpected chat engine settings: %+v", loaded.ChatEngine)
			}
			if _, err := st.Save(loaded); err != nil {
				t.Fatalf("Save: %v", err)
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			_, chatEngineSection, found := strings.Cut(string(raw), "[chat_engine]")
			if !found {
				t.Fatalf("expected [chat_engine] section in saved TOML:\n%s", raw)
			}
			if strings.Contains(chatEngineSection, "mode =") {
				t.Fatalf("expected Save to omit removed mode field from [chat_engine]:\n%s", chatEngineSection)
			}
		})
	}
}

func TestChatEngineRoundTripsInTOML(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.toml")
	st := NewStore(func() (string, error) { return path, nil })

	cfg, err := st.LoadOrInit()
	if err != nil {
		t.Fatalf("LoadOrInit: %v", err)
	}
	cfg.Appearance.Theme = "dark"
	cfg.Workflow.DefaultMode = "autopilot"
	cfg.Sync.Global.Remote = "git@example.com:me/fabrik-sync.git"
	cfg.ChatEngine = ChatEngineSettings{
		BaseDir:    " /data/t3-home ",
		BinaryPath: " /opt/t3/bin/t3 ",
	}
	saved, err := st.Save(cfg)
	if err != nil {
		t.Fatalf("Save: %v", err)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"[chat_engine]",
		`base_dir = "/data/t3-home"`,
		`binary_path = "/opt/t3/bin/t3"`,
	} {
		if !strings.Contains(string(raw), want) {
			t.Fatalf("expected %q in settings.toml:\n%s", want, raw)
		}
	}

	reloaded, err := st.LoadOrInit()
	if err != nil {
		t.Fatalf("LoadOrInit after save: %v", err)
	}
	if reloaded.ChatEngine != saved.ChatEngine {
		t.Fatalf("expected chat engine round-trip %+v, got %+v", saved.ChatEngine, reloaded.ChatEngine)
	}
	if reloaded.Appearance.Theme != "dark" ||
		reloaded.Workflow.DefaultMode != "autopilot" ||
		reloaded.Sync.Global.Remote != cfg.Sync.Global.Remote {
		t.Fatalf("expected existing settings preserved across round-trip: %+v", reloaded)
	}
}

func TestChatGateWebDirReadsSectionAndSurvivesSave(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.toml")
	st := NewStore(func() (string, error) { return path, nil })
	body := "[chat_gate]\nweb_dir = \"  C:/t3/apps/web/dist  \"\n\n[appearance]\ntheme = \"dark\"\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := st.ChatGateWebDir()
	if err != nil || got != "C:/t3/apps/web/dist" {
		t.Fatalf("ChatGateWebDir = %q, %v", got, err)
	}
	cfg, err := st.LoadOrInit()
	if err != nil {
		t.Fatal(err)
	}
	cfg.Appearance.Theme = "light"
	if _, err := st.Save(cfg); err != nil {
		t.Fatal(err)
	}
	got2, err := st.ChatGateWebDir()
	if err != nil || got2 != "C:/t3/apps/web/dist" {
		t.Fatalf("ChatGateWebDir after Save = %q, %v", got2, err)
	}
	raw, _ := os.ReadFile(path)
	if !strings.Contains(string(raw), "[chat_gate]") {
		t.Fatalf("Save dropped [chat_gate]:\n%s", raw)
	}
}

func TestSetChatGateWebDirKeepsOtherSettings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.toml")
	st := NewStore(func() (string, error) { return path, nil })
	cfg, err := st.LoadOrInit()
	if err != nil {
		t.Fatal(err)
	}
	cfg.Appearance.Theme = "light"
	if _, err := st.Save(cfg); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{`C:\t3 fork\web`, `D:\web`} {
		if err := st.SetChatGateWebDir("  " + dir + " "); err != nil {
			t.Fatal(err)
		}
		if got, err := st.ChatGateWebDir(); err != nil || got != dir {
			t.Fatalf("ChatGateWebDir = %q, %v; want %q", got, err, dir)
		}
	}
	raw, _ := os.ReadFile(path)
	if n := strings.Count(string(raw), "[chat_gate]"); n != 1 {
		t.Fatalf("[chat_gate] appears %d times:\n%s", n, raw)
	}
	if again, err := st.LoadOrInit(); err != nil || again.Appearance.Theme != "light" {
		t.Fatalf("other settings lost: %+v, %v", again.Appearance, err)
	}
}
