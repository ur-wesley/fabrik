package remoteserver

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"reflect"
	"sync"
	"time"
)

// ResultFilter bounds the result of a ScopeFiltered method before it is sent. raw is the method's JSON result.
// allow reports whether a repo may be seen by the calling device: it is inside the shared folders and among the
// device's projects. The filter returns the result to send. An error rejects the call, and the unfiltered
// result is never sent.
type ResultFilter func(raw json.RawMessage, allow func(repo string) bool) (json.RawMessage, error)

// EventScoper attributes one event to the project it belongs to. repo is the event's absolute repo path. global
// marks an event that carries no project data and goes to every device. An unattributable event has neither repo
// nor global: only full-access devices receive it. A non-nil err drops the event for every device.
type EventScoper func(name string, data json.RawMessage) (repo string, global bool, err error)

// terminalEventPrefix names the terminal events. They need the terminal capability to reach a device.
const terminalEventPrefix = "terminal-"

// providerAuthEventPrefix names the provider-auth events. They carry a live OAuth URL, device code and the pasted
// token of a machine-wide login, so they need the machine-setup capability to reach a device.
const providerAuthEventPrefix = "provider-auth-"

const (
	// repoMemoTTL bounds how long a memoized repoAllowed answer is reused. The shared-folder check resolves
	// symlinks, so the answer must be recomputed regularly.
	repoMemoTTL = 2 * time.Second
	// repoMemoCap bounds the memo. It is cleared when it is full.
	repoMemoCap = 256
)

// memoEntry is one memoized repoAllowed answer and when it was computed.
type memoEntry struct {
	ok bool
	at time.Time
}

// repoMemo is one connection's memo of repoAllowed answers, and the permissions those answers were computed under.
type repoMemo struct {
	mu      sync.Mutex
	perms   Permissions
	allowed map[string]memoEntry
}

// samePermissions reports whether two effective permission sets are equal.
func samePermissions(a, b Permissions) bool {
	return reflect.DeepEqual(a, b)
}

// eventScope caches one event's attribution. Every subscriber and every replay of the event shares it, so the
// scoper runs once per event, not once per connected device.
type eventScope struct {
	scopeOnce sync.Once
	repo      string
	global    bool
	err       error
}

// applyResultFilter runs filter over raw and checks that the filter produced valid JSON.
func applyResultFilter(filter ResultFilter, raw json.RawMessage, allow func(string) bool) (json.RawMessage, error) {
	out, err := filter(raw, allow)
	if err != nil {
		return nil, err
	}
	if !json.Valid(out) {
		return nil, errors.New("filter produced invalid JSON")
	}
	return out, nil
}

// repoAllowed is the rule for a repo reached through a filtered result or an event. The repo must be absolute,
// inside a shared folder and among the device's projects. An empty repo is never allowed.
func repoAllowed(guard *PathGuard, perms Permissions, repo string) bool {
	if repo == "" || !filepath.IsAbs(repo) || guard == nil {
		return false
	}
	if guard.CheckAbsPath(repo) != nil {
		return false
	}
	return perms.AllowsRepo(repo)
}

// isFullAccess reports whether perms covers every project and every capability. Only such a device receives
// events that cannot be attributed to a project.
func isFullAccess(perms Permissions) bool {
	if !perms.AllProjects {
		return false
	}
	for _, c := range AllCapabilities {
		if !perms.Has(c) {
			return false
		}
	}
	return true
}
