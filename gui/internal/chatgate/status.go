//go:build !server && !headless

package chatgate

import (
	"fmt"
	"strings"

	"github.com/ur-wesley/fabrik/gui/internal/t3engine"
)

// Status states reported by Diagnose.
const (
	StateReady           = "ready"
	StateNoWebBuild      = "no-web-build"
	StateT3NotInstalled  = "t3-not-installed"
	StateT3Stopped       = "t3-stopped"
	StateVersionMismatch = "version-mismatch"
	StateError           = "error"
)

// Status is the chat gate readiness snapshot.
type Status struct {
	State      string
	Message    string
	T3Version  string
	WebVersion string
}

// Diagnose computes the user-facing state without starting T3.
func Diagnose(engine Engine, webDir string) Status {
	s := Status{}
	if engine != nil {
		s.T3Version = strings.TrimSpace(engine.Status().Version)
	}
	ver, err := InspectWebDir(webDir)
	if err != nil {
		s.State = StateNoWebBuild
		s.Message = err.Error()
		return s
	}
	s.WebVersion = ver
	if engine == nil {
		s.State = StateError
		s.Message = "T3 engine is not configured"
		return s
	}
	st := engine.Status()
	switch st.State {
	case t3engine.StateNotInstalled:
		s.State = StateT3NotInstalled
		s.Message = "T3 is not installed. Install the T3 engine to use chat."
	case t3engine.StateStopped:
		s.State = StateT3Stopped
		s.Message = "T3 is not running."
	case t3engine.StateStarting:
		s.State = StateT3Stopped
		s.Message = "T3 is starting."
	case t3engine.StateError:
		s.State = StateError
		s.Message = strings.TrimSpace(st.LastError)
		if s.Message == "" {
			s.Message = "T3 failed to start."
		}
	case t3engine.StateRunning:
		s.State = StateReady
		if versionsDiffer(s.T3Version, s.WebVersion) {
			s.State = StateVersionMismatch
			s.Message = fmt.Sprintf("T3 server %s differs from the web build %s; chat still loads.", s.T3Version, s.WebVersion)
		}
	default:
		s.State = StateError
		s.Message = "T3 engine state is unknown."
	}
	return s
}

// versionsDiffer ignores pre-release and build suffixes; an unknown version
// never counts as different.
func versionsDiffer(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	core := func(v string) string {
		v = strings.TrimSpace(v)
		if i := strings.IndexAny(v, "-+"); i >= 0 {
			v = v[:i]
		}
		return strings.TrimPrefix(v, "v")
	}
	return core(a) != core(b)
}
