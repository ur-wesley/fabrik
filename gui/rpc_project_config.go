package main

import (
	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/gui/internal/events"
)

// ProjectConfigChangedEvent fires after .fabrik/config.toml is saved.
const ProjectConfigChangedEvent = "project-config:changed"

// ProjectConfigChanged carries the repo whose .fabrik/config.toml changed.
type ProjectConfigChanged struct {
	Repo string `json:"repo"`
}

// ProjectConfigService reads and writes a repository's .fabrik/config.toml.
// It is remote-capable: both calls run locally and on a remote server.
type ProjectConfigService struct {
	emit events.Emitter
}

// Get loads .fabrik/config.toml for repo, falling back to defaults and legacy
// .fabrik/config.yaml values.
func (s *ProjectConfigService) Get(repo string) (*canvasapi.ProjectConfig, error) {
	cfg, err := canvasapi.LoadProjectConfig(repo)
	if err != nil {
		return nil, err
	}
	return &cfg, nil
}

// Save validates and writes .fabrik/config.toml for repo, then returns the
// normalized document that is now on disk.
func (s *ProjectConfigService) Save(repo string, cfg canvasapi.ProjectConfig) (*canvasapi.ProjectConfig, error) {
	if err := canvasapi.SaveProjectConfig(repo, cfg); err != nil {
		return nil, err
	}
	saved, err := canvasapi.LoadProjectConfig(repo)
	if err != nil {
		return nil, err
	}
	if s.emit != nil {
		s.emit.Emit(ProjectConfigChangedEvent, ProjectConfigChanged{Repo: repo})
	}
	return &saved, nil
}
