package remoteserver

import (
	"fmt"
	"path/filepath"
)

// Capability is one thing a paired device may do on this machine.
type Capability string

const (
	CapView         Capability = "view"
	CapChat         Capability = "chat"
	CapRun          Capability = "run"
	CapEdit         Capability = "edit"
	CapGitWrite     Capability = "git_write"
	CapTerminal     Capability = "terminal"
	CapAddProjects  Capability = "add_projects"
	CapMachineSetup Capability = "machine_setup"
	CapPortForward  Capability = "port_forward"
)

// AllCapabilities lists every capability in canonical order.
var AllCapabilities = []Capability{
	CapView, CapChat, CapRun, CapEdit, CapGitWrite, CapTerminal, CapAddProjects, CapMachineSetup, CapPortForward,
}

// presetCaps maps each preset id to its capabilities. Every preset covers all projects.
var presetCaps = map[string][]Capability{
	"full": AllCapabilities,
	"work": {CapView, CapChat, CapRun, CapEdit, CapGitWrite, CapAddProjects},
	"view": {CapView},
}

// Permissions is what a device may do. Projects is consulted only when AllProjects is false.
type Permissions struct {
	Preset      string       `json:"preset"`
	AllProjects bool         `json:"all_projects"`
	Projects    []string     `json:"projects,omitempty"`
	Caps        []Capability `json:"caps"`
}

// PresetPermissions returns the permissions of the named preset: full, work or view.
func PresetPermissions(preset string) (Permissions, error) {
	caps, ok := presetCaps[preset]
	if !ok {
		return Permissions{}, fmt.Errorf("unknown permission preset %q", preset)
	}
	return Permissions{
		Preset:      preset,
		AllProjects: true,
		Caps:        append([]Capability(nil), caps...),
	}, nil
}

// Normalize dedupes and sorts the capabilities, always adds view, rejects unknown
// capabilities and relative project paths, cleans project paths, and sets Preset
// to the matching preset id or "custom".
func (p Permissions) Normalize() (Permissions, error) {
	want := map[Capability]bool{CapView: true}
	for _, c := range p.Caps {
		if !isKnownCapability(c) {
			return Permissions{}, fmt.Errorf("unknown capability %q", c)
		}
		want[c] = true
	}
	out := Permissions{AllProjects: p.AllProjects}
	for _, c := range AllCapabilities {
		if want[c] {
			out.Caps = append(out.Caps, c)
		}
	}
	for _, proj := range p.Projects {
		if !filepath.IsAbs(proj) {
			return Permissions{}, fmt.Errorf("project path must be absolute: %q", proj)
		}
		if !p.AllProjects {
			out.Projects = append(out.Projects, filepath.Clean(proj))
		}
	}
	out.Preset = detectPreset(out)
	return out, nil
}

// Has reports whether the capability is granted.
func (p Permissions) Has(c Capability) bool {
	for _, have := range p.Caps {
		if have == c {
			return true
		}
	}
	return false
}

// AllowsRepo reports whether repo is one of the granted projects or lies inside one.
// Comparison follows PathGuard: symlinks are resolved and matching is case-insensitive on Windows.
func (p Permissions) AllowsRepo(repo string) bool {
	if p.AllProjects {
		return true
	}
	resolvedRepo, err := resolveAbsolute(repo)
	if err != nil {
		return false
	}
	for _, proj := range p.Projects {
		root, err := resolveAbsolute(proj)
		if err != nil {
			continue
		}
		if within(root, resolvedRepo) {
			return true
		}
	}
	return false
}

func isKnownCapability(c Capability) bool {
	for _, known := range AllCapabilities {
		if known == c {
			return true
		}
	}
	return false
}

// detectPreset returns the preset whose capabilities match p, or "custom" when p
// restricts projects or matches no preset. Expects normalized capabilities.
func detectPreset(p Permissions) string {
	if !p.AllProjects || len(p.Projects) > 0 {
		return "custom"
	}
	for _, name := range []string{"full", "work", "view"} {
		if sameCaps(p.Caps, presetCaps[name]) {
			return name
		}
	}
	return "custom"
}

func sameCaps(a, b []Capability) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// PermissionsView is the answer to $server.Permissions: the device's effective permissions, the shared
// folders, and the terminal and port-forward ceilings. Terminal is true only when the server allows terminals
// and the device has the terminal capability, and terminal is then listed among Caps; PortForward follows the
// same rule for CapPortForward.
type PermissionsView struct {
	Permissions
	Roots       []string `json:"roots"`
	Terminal    bool     `json:"terminal"`
	PortForward bool     `json:"port_forward"`
	DeviceID    string   `json:"device_id"`
	DeviceName  string   `json:"device_name"`
}

// defaultPairPermissions is the work preset. It is granted to a code-paired device when the code names no
// preset, and to a pending entry written before permissions existed. The preset is a constant, so an error
// here is a programming error and panics.
func defaultPairPermissions() Permissions {
	p, err := PresetPermissions("work")
	if err != nil {
		panic("remoteserver: built-in work preset is missing: " + err.Error())
	}
	return p
}
