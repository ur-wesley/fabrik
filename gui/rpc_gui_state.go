package main

import (
	"context"
	"path/filepath"
	"strings"
	"time"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/gui/internal/events"
	"github.com/ur-wesley/fabrik/gui/internal/launcher"
	"github.com/ur-wesley/fabrik/gui/internal/settingsfile"
)

const (
	// GuiEventSettingsChanged notifies the frontend when settings.toml is modified externally.
	GuiEventSettingsChanged = "gui:settings-changed"
	guiStateMigratedKey     = "meta.migrated_v1"
)

// GuiBootstrapPayload hydrates user preferences (settings.toml) and SQLite gui_state at startup.
type GuiBootstrapPayload struct {
	StateEntries map[string]string         `json:"state_entries"`
	SettingsPath string                    `json:"settings_path"`
	DataDir      string                    `json:"data_dir"`
	Settings     settingsfile.UserSettings `json:"settings"`
	Initialized  bool                      `json:"initialized"`
}

// LegacyImportPayload carries one-time migrated localStorage state from older builds.
type LegacyImportPayload struct {
	Settings     *settingsfile.UserSettings `json:"settings,omitempty"`
	StateEntries map[string]string          `json:"state_entries"`
}

// GuiStateService exposes durable settings.toml preferences and SQLite gui_state over Wails RPC.
type GuiStateService struct {
	settings *settingsfile.Store
	emit     events.Emitter
}

func newGuiStateService(emit events.Emitter) *GuiStateService {
	return &GuiStateService{
		settings: settingsfile.NewStore(nil),
		emit:     emit,
	}
}

func (s *GuiStateService) StartWatcher(ctx context.Context) {
	if s == nil || s.settings == nil || ctx == nil {
		return
	}
	go s.settings.Watch(ctx, 1500*time.Millisecond, func(updated settingsfile.UserSettings) {
		if s.emit != nil {
			s.emit.Emit(GuiEventSettingsChanged, updated)
		}
	})
}

func (s *GuiStateService) Bootstrap() (*GuiBootstrapPayload, error) {
	existed := s.settings.Exists()
	cfg, err := s.settings.LoadOrInit()
	if err != nil {
		return nil, err
	}
	settingsPath, pathErr := s.settings.Path()
	if pathErr != nil {
		settingsPath = ""
	}
	dataDir, dirErr := canvasapi.GlobalDir()
	if dirErr != nil {
		dataDir = ""
	}
	if dataDir == "" && settingsPath != "" {
		dataDir = filepath.Dir(settingsPath)
	}
	entries, err := canvasapi.GetAllGUIState()
	if err != nil {
		return nil, err
	}
	if entries == nil {
		entries = map[string]string{}
	}
	initialized := existed || entries[guiStateMigratedKey] != "" || len(entries) > 0
	return &GuiBootstrapPayload{
		Settings:     cfg,
		SettingsPath: settingsPath,
		DataDir:      dataDir,
		StateEntries: entries,
		Initialized:  initialized,
	}, nil
}

func (s *GuiStateService) GetSettings() (*settingsfile.UserSettings, error) {
	cfg, err := s.settings.LoadOrInit()
	if err != nil {
		return nil, err
	}
	return &cfg, nil
}

func (s *GuiStateService) SaveSettings(in settingsfile.UserSettings) (*settingsfile.UserSettings, error) {
	saved, err := s.settings.Save(in)
	if err != nil {
		return nil, err
	}
	return &saved, nil
}

func (s *GuiStateService) OpenSettingsFile() error {
	cfg, err := s.settings.LoadOrInit()
	if err != nil {
		return err
	}
	p, err := s.settings.Path()
	if err != nil {
		return err
	}
	return launcher.OpenInEditor(p, 0, 0, cfg.Editor.Preset, cfg.Editor.CustomCommand)
}

func (s *GuiStateService) RevealDataDir() error {
	dir, err := canvasapi.GlobalDir()
	if err != nil {
		return err
	}
	return launcher.OpenDirectory(dir)
}

func (s *GuiStateService) SetStateEntries(entries map[string]string) error {
	if len(entries) == 0 {
		return nil
	}
	return canvasapi.SetGUIStateBatch(entries)
}

func (s *GuiStateService) DeleteStateKeys(keys []string) error {
	if len(keys) == 0 {
		return nil
	}
	return canvasapi.DeleteGUIStateKeys(keys)
}

func (s *GuiStateService) ImportLegacyLocalStorage(payload LegacyImportPayload) (*GuiBootstrapPayload, error) {
	if _, already, err := canvasapi.GetGUIState(guiStateMigratedKey); err == nil && already {
		return s.Bootstrap()
	}
	if payload.Settings != nil {
		if _, err := s.settings.Save(*payload.Settings); err != nil {
			return nil, err
		}
	}
	batch := make(map[string]string, len(payload.StateEntries)+1)
	for k, v := range payload.StateEntries {
		clean := strings.TrimSpace(k)
		if clean == "" {
			continue
		}
		batch[clean] = v
	}
	batch[guiStateMigratedKey] = "1"
	if err := canvasapi.SetGUIStateBatch(batch); err != nil {
		return nil, err
	}
	return s.Bootstrap()
}
