package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/cli/homeapi"
	"github.com/ur-wesley/fabrik/gui/internal/remoteserver"
)

// remoteResultFilters bounds the result of every ScopeFiltered remote method. Each filter decodes the method's
// result, keeps only the items whose repo the device may see, and re-encodes it. TestEveryRemoteMethodClassified
// requires one filter per ScopeFiltered method.
//
//nolint:gochecknoglobals // policy table read by the remote server and its tests.
var remoteResultFilters = map[string]remoteserver.ResultFilter{
	"CanvasService.ListProjects":        filterCanvasProjects,
	"CanvasService.MostRecentProject":   filterMostRecentProject,
	"WorkspaceService.GetRecentRepos":   filterRecentRepos,
	"HomeService.ListChangeSets":        filterChangeSets,
	"TerminalService.ActiveCounts":      filterActiveCounts,
	"TerminalService.List":              filterTerminalSessions,
	"WorkspaceService.WikiActiveBuilds": filterWikiBuilds,
	"ChatService.ListActiveSessions":    filterActiveChatSessions,
	"WorkflowService.ListActiveRuns":    filterWorkflowRuns,
	"TeamService.ListSquadActivity":     filterTeamSquadActivity,
}

// remoteGlobalEvents lists engine events that carry no project data and go to every paired device.
//
//nolint:gochecknoglobals // policy table read by remoteEventScope.
var remoteGlobalEvents = map[string]bool{
	// home-changed carries only namespace names, a refresh hint with no project in it.
	"home-changed": true,
	// provider-auth-output/state carry PTY output and state for a machine-wide login/logout
	// session with no project in it; conn.deliverable gates them on CapMachineSetup.
	"provider-auth-output": true,
	"provider-auth-state":  true,
	// rtk-status-changed is the machine-wide RTK install status, which CheckRTK already exposes to every view device.
	"rtk-status-changed": true,
	// remote-ports-changed is the machine-wide listening-port list; conn.deliverable already gates it on
	// CapPortForward plus the PortForward ceiling.
	remoteserver.RemotePortsChangedEvent: true,
	// fabrik-team-updated carries only a collection kind (agents/squads/skills) with no project in it.
	"fabrik-team-updated": true,
	// t3-engine-status is the machine-wide local t3 engine status snapshot, which T3EngineStatus
	// already exposes to every view device.
	"t3-engine-status": true,
}

// remoteHostLocalPrefixes name events that belong to the host's own desktop: launcher, Quick Reach, share, GUI
// and environment state, the local port-forward list, and desktop shell events. No remote device receives them,
// full access included (R15).
//
//nolint:gochecknoglobals // policy table read by remoteEventScope.
var remoteHostLocalPrefixes = []string{"desktop:", "launcher:", "quickreach:", "share:", "gui:", "env:", "deeplink:", "ports:"}

// remoteHostLocalNames are host-local events that no prefix covers.
//
//nolint:gochecknoglobals // policy table read by remoteEventScope.
var remoteHostLocalNames = map[string]bool{
	"fabrik-notification-clicked": true,
}

// remoteEventKey is one payload key that names the resource an event belongs to.
type remoteEventKey struct {
	key  string
	kind remoteserver.ResourceKind
}

// remoteEventKeys is the attribution order. The first key present in a payload decides the event's repo.
// Terminal session ids are the exception: see remoteEventKind.
//
//nolint:gochecknoglobals // policy table read by remoteEventScope.
var remoteEventKeys = []remoteEventKey{
	{"repo_path", remoteserver.ResPath},
	{"repoPath", remoteserver.ResPath},
	{"repo", remoteserver.ResPath},
	{"board_id", remoteserver.ResBoard},
	{"boardId", remoteserver.ResBoard},
	{"session_id", remoteserver.ResChatSession},
	{"project_id", remoteserver.ResProject},
	{"run_id", remoteserver.ResWorkflowRun},
	{"workflow_id", remoteserver.ResWorkflow},
	{"job_id", remoteserver.ResQueueJob},
}

// remoteEventScope attributes each event to the repo it belongs to, through r.
//
// A host-local event (remoteHostLocalPrefixes, remoteHostLocalNames) is an error, so it is dropped for every device.
// Otherwise the candidates are collected from the top level and from each object-valued field, one level down. A
// candidate is the first key of remoteEventKeys present in that object. Candidates that name no repo (a
// project-less resource) are ignored. If the candidates name one repo, that is the event's repo. If they name two
// or more different repos, the event is an error and is dropped for every device (R17). With no candidate, the event
// is unattributable, unless it is global.
func remoteEventScope(r accessResolver) remoteserver.EventScoper {
	return func(name string, data json.RawMessage) (string, bool, error) {
		switch {
		case remoteHostLocalNames[name], hasAnyPrefix(name, remoteHostLocalPrefixes):
			return "", false, fmt.Errorf("event %s is host-local and never sent to remote devices", name)
		case remoteGlobalEvents[name]:
			return "", true, nil
		}

		var top map[string]json.RawMessage
		if err := json.Unmarshal(data, &top); err != nil {
			return "", false, fmt.Errorf("event %s payload is not an object: %w", name, err)
		}
		repos := map[string]bool{}
		topRepo, topFound, err := attributeFields(r, name, top)
		if err != nil {
			return "", false, err
		}
		if topFound && topRepo != "" {
			repos[topRepo] = true
		}
		// A nested candidate whose id no longer resolves (a stale id) is ignored when the top level already
		// attributed the event. Without a top-level attribution, a nested error still fails closed.
		for _, field := range sortedFieldNames(top) {
			var inner map[string]json.RawMessage
			if json.Unmarshal(top[field], &inner) != nil {
				continue
			}
			repo, found, err := attributeFields(r, name, inner)
			if err != nil {
				if topRepo != "" {
					continue
				}
				return "", false, err
			}
			if found && repo != "" {
				repos[repo] = true
			}
		}
		switch len(repos) {
		case 0:
			return "", false, nil
		case 1:
			for repo := range repos {
				return repo, false, nil
			}
		}
		return "", false, fmt.Errorf("event %s names conflicting repos", name)
	}
}

// attributeFields resolves the first key of remoteEventKeys that fields holds a non-empty value for. found is false
// when no such key exists. A project-less resource (ErrGlobalResource) is found but has no repo, so the event is
// unattributable.
func attributeFields(r accessResolver, name string, fields map[string]json.RawMessage) (repo string, found bool, err error) {
	for _, k := range remoteEventKeys {
		raw, ok := fields[k.key]
		if !ok {
			continue
		}
		var id string
		if err := json.Unmarshal(raw, &id); err != nil {
			return "", true, fmt.Errorf("event %s: %s is not a string: %w", name, k.key, err)
		}
		if id == "" {
			continue
		}
		kind := k.kind
		if k.key == "session_id" && strings.HasPrefix(name, "terminal-") {
			kind = remoteserver.ResTerminalSession
		}
		repo, err := r.RepoFor(kind, id)
		switch {
		case errors.Is(err, remoteserver.ErrGlobalResource):
			return "", true, nil
		case err != nil:
			return "", true, fmt.Errorf("event %s: %s %s: %w", name, k.key, id, err)
		}
		return repo, true, nil
	}
	return "", false, nil
}

// sortedFieldNames returns the keys of fields in sorted order, so the one-level-down scan is deterministic.
func sortedFieldNames(fields map[string]json.RawMessage) []string {
	names := make([]string, 0, len(fields))
	for k := range fields {
		names = append(names, k)
	}
	sort.Strings(names)
	return names
}

func hasAnyPrefix(name string, prefixes []string) bool {
	for _, p := range prefixes {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
}

// repoAllowedBy reports whether repo, cleaned, is an absolute path that allow accepts. An empty or relative repo is
// never allowed.
func repoAllowedBy(repo string, allow func(string) bool) bool {
	clean, err := cleanRepoPath(repo)
	return err == nil && allow(clean)
}

// filterList decodes a JSON array of T and keeps the items whose repo allow accepts. An undecodable result is an
// error, which rejects the call.
func filterList[T any](raw json.RawMessage, repoOf func(T) string, allow func(string) bool) (json.RawMessage, error) {
	var items []T
	if err := decodeFilterResult(raw, &items); err != nil {
		return nil, err
	}
	kept := make([]T, 0, len(items))
	for _, it := range items {
		if repoAllowedBy(repoOf(it), allow) {
			kept = append(kept, it)
		}
	}
	return json.Marshal(kept)
}

// decodeFilterResult decodes a method result strictly. A field the filter does not know means the result's shape
// changed, so the filter rejects it instead of guessing. Trailing data is also rejected.
func decodeFilterResult(raw json.RawMessage, v any) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return errors.New("unexpected data after the result")
	}
	return nil
}

func derefRepo(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func filterCanvasProjects(raw json.RawMessage, allow func(string) bool) (json.RawMessage, error) {
	return filterList(raw, func(p CanvasProject) string { return derefRepo(p.RepoPath) }, allow)
}

// filterMostRecentProject returns the project, or null when the device may not see its repo.
func filterMostRecentProject(raw json.RawMessage, allow func(string) bool) (json.RawMessage, error) {
	var p *CanvasProject
	if err := decodeFilterResult(raw, &p); err != nil {
		return nil, err
	}
	if p == nil || !repoAllowedBy(derefRepo(p.RepoPath), allow) {
		return json.RawMessage("null"), nil
	}
	return json.Marshal(p)
}

func filterRecentRepos(raw json.RawMessage, allow func(string) bool) (json.RawMessage, error) {
	return filterList(raw, func(r RecentRepo) string { return r.Path }, allow)
}

// filterChangeSets always returns an empty list. Change sets carry no repo path yet, so no device may see one
// (ruling R13). The payload is still decoded, so a malformed result rejects the call.
func filterChangeSets(raw json.RawMessage, _ func(string) bool) (json.RawMessage, error) {
	var sets []homeapi.ChangeSet
	if err := decodeFilterResult(raw, &sets); err != nil {
		return nil, err
	}
	return json.RawMessage("[]"), nil
}

// filterActiveCounts keeps the counts whose repo key the device may see.
func filterActiveCounts(raw json.RawMessage, allow func(string) bool) (json.RawMessage, error) {
	var counts map[string]int
	if err := decodeFilterResult(raw, &counts); err != nil {
		return nil, err
	}
	kept := make(map[string]int, len(counts))
	for repo, n := range counts {
		if repoAllowedBy(repo, allow) {
			kept[repo] = n
		}
	}
	return json.Marshal(kept)
}

// filterTerminalSessions keeps the terminal sessions whose repo the device may see.
func filterTerminalSessions(raw json.RawMessage, allow func(string) bool) (json.RawMessage, error) {
	return filterList(raw, func(s TerminalSessionInfo) string { return s.RepoPath }, allow)
}

// filterActiveChatSessions keeps the chats with an active turn whose repo the device may see.
func filterActiveChatSessions(raw json.RawMessage, allow func(string) bool) (json.RawMessage, error) {
	return filterList(raw, func(c ActiveChatSession) string { return c.RepoPath }, allow)
}

// filterWikiBuilds keeps the running wiki builds whose repo the device may see.
func filterWikiBuilds(raw json.RawMessage, allow func(string) bool) (json.RawMessage, error) {
	return filterList(raw, func(b canvasapi.WikiBuildSnapshot) string { return b.RepoPath }, allow)
}

// filterWorkflowRuns keeps the flow runs whose repo the device may see.
func filterWorkflowRuns(raw json.RawMessage, allow func(string) bool) (json.RawMessage, error) {
	return filterList(raw, func(r canvasapi.CanvasWorkflowRun) string { return r.RepoPath }, allow)
}

// filterTeamSquadActivity keeps the squad activity rows whose repo the device may see. A row recorded outside a
// project has no repo, so it is dropped with the rest: the squad registry itself is machine-wide.
func filterTeamSquadActivity(raw json.RawMessage, allow func(string) bool) (json.RawMessage, error) {
	return filterList(raw, func(a canvasapi.TeamSquadActivity) string { return a.RepoPath }, allow)
}
