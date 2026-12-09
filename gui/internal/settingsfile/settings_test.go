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
