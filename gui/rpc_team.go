package main

import (
	"context"
	"strings"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/gui/internal/events"
)

// TeamUpdatedEvent is emitted after every mutating TeamService call so the
// Team screen, Chats picker, and Settings panes refresh live.
const TeamUpdatedEvent = "fabrik-team-updated"

// TeamUpdatedPayload carries which team collection changed.
type TeamUpdatedPayload struct {
	Kind string `json:"kind"`
}

// AgentWorkload merges ACPDiscovery online/offline availability with active
// and queued QueueJob counts for one agent profile.
type AgentWorkload struct {
	AgentID    string `json:"agent_id"`
	Slug       string `json:"slug"`
	Online     bool   `json:"online"`
	Workload   string `json:"workload"`
	ActiveJobs int    `json:"active_jobs"`
	QueuedJobs int    `json:"queued_jobs"`
}

// TeamService exposes first-class teammate Agents, Squads, and Skills over Wails RPC.
type TeamService struct {
	ctx  context.Context
	emit events.Emitter
}

func (s *TeamService) bgCtx() context.Context {
	if s != nil && s.ctx != nil {
		return s.ctx
	}
	return context.Background()
}

func (s *TeamService) changed(kind string) {
	if s == nil || s.emit == nil {
		return
	}
	s.emit.Emit(TeamUpdatedEvent, TeamUpdatedPayload{Kind: kind})
}

// ---------------------------------------------------------------------------
// Agents
// ---------------------------------------------------------------------------

// ListAgents returns agent profiles (excluding archived by default).
func (s *TeamService) ListAgents(includeArchived bool) ([]canvasapi.TeamAgent, error) {
	return sliceResult(canvasapi.ListTeamAgents(s.bgCtx(), includeArchived))
}

// GetAgent fetches an agent by id, falling back to slug lookup.
func (s *TeamService) GetAgent(idOrSlug string) (*canvasapi.TeamAgent, error) {
	return derefResult(canvasapi.GetTeamAgent(s.bgCtx(), idOrSlug))
}

// CreateAgent creates an agent profile.
func (s *TeamService) CreateAgent(in canvasapi.TeamAgentInput) (*canvasapi.TeamAgent, error) {
	out, err := derefResult(canvasapi.CreateTeamAgent(s.bgCtx(), in))
	if err == nil {
		s.changed("agents")
	}
	return out, err
}

// UpdateAgent updates an agent profile.
func (s *TeamService) UpdateAgent(id string, in canvasapi.TeamAgentInput) (*canvasapi.TeamAgent, error) {
	out, err := derefResult(canvasapi.UpdateTeamAgent(s.bgCtx(), id, in))
	if err == nil {
		s.changed("agents")
	}
	return out, err
}

// DuplicateAgent copies an agent profile under newSlug, applying newName when set.
func (s *TeamService) DuplicateAgent(id, newName, newSlug string) (*canvasapi.TeamAgent, error) {
	out, err := canvasapi.DuplicateTeamAgent(s.bgCtx(), id, newSlug)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(newName) != "" && strings.TrimSpace(newName) != out.Name {
		updated, uerr := canvasapi.UpdateTeamAgent(s.bgCtx(), out.ID, canvasapi.TeamAgentInput{Name: strings.TrimSpace(newName)})
		if uerr != nil {
			return &out, uerr
		}
		out = updated
	}
	s.changed("agents")
	return &out, nil
}

// ArchiveAgent marks an agent archived (fails when it leads an active squad).
func (s *TeamService) ArchiveAgent(id string) (*canvasapi.TeamAgent, error) {
	out, err := derefResult(canvasapi.ArchiveTeamAgent(s.bgCtx(), id))
	if err == nil {
		s.changed("agents")
	}
	return out, err
}

// RestoreAgent clears the archived flag.
func (s *TeamService) RestoreAgent(id string) (*canvasapi.TeamAgent, error) {
	out, err := derefResult(canvasapi.RestoreTeamAgent(s.bgCtx(), id))
	if err == nil {
		s.changed("agents")
	}
	return out, err
}

// ListAgentWorkloads merges ACPDiscovery availability with queued/running job counts.
func (s *TeamService) ListAgentWorkloads() ([]AgentWorkload, error) {
	ctx := s.bgCtx()
	agents, err := canvasapi.ListTeamAgents(ctx, true)
	if err != nil {
		return nil, err
	}
	online := map[string]bool{}
	for _, d := range canvasapi.DiscoverACPContext(ctx) {
		prov := strings.ToLower(strings.TrimSpace(d.Provider))
		if prov != "" && d.Installed && d.Enabled {
			online[prov] = true
		}
	}
	running := map[string]int{}
	queued := map[string]int{}
	if jobs, jerr := canvasapi.ListTeamQueueSnapshot(ctx); jerr == nil {
		for _, j := range jobs {
			key := strings.ToLower(strings.TrimSpace(j.Agent))
			if key == "" {
				continue
			}
			if j.Status == canvasapi.QueueStatusRunning {
				running[key]++
			} else if j.Status == canvasapi.QueueStatusQueued {
				queued[key]++
			}
		}
	}
	out := make([]AgentWorkload, 0, len(agents))
	for _, a := range agents {
		w := AgentWorkload{
			AgentID: a.ID,
			Slug:    a.Slug,
			Online:  online[strings.ToLower(strings.TrimSpace(a.Provider))],
		}
		keys := []string{
			strings.ToLower(strings.TrimSpace(a.Slug)),
			strings.ToLower(strings.TrimSpace(a.BuiltinTemplate)),
		}
		for _, k := range keys {
			if k == "" {
				continue
			}
			w.ActiveJobs += running[k]
			w.QueuedJobs += queued[k]
		}
		switch {
		case w.ActiveJobs > 0:
			w.Workload = "working"
		case w.QueuedJobs > 0:
			w.Workload = "queued"
		default:
			w.Workload = "idle"
		}
		out = append(out, w)
	}
	return out, nil
}

// DraftAgentWithAI builds an unsaved agent profile draft from a description.
func (s *TeamService) DraftAgentWithAI(description string) (*canvasapi.TeamAgent, error) {
	return derefResult(canvasapi.DraftTeamAgent(s.bgCtx(), description))
}

// ---------------------------------------------------------------------------
// Squads
// ---------------------------------------------------------------------------

// ListSquads returns squads (excluding archived by default).
func (s *TeamService) ListSquads(includeArchived bool) ([]canvasapi.TeamSquad, error) {
	return sliceResult(canvasapi.ListTeamSquads(s.bgCtx(), includeArchived))
}

// GetSquad fetches a squad by id, falling back to slug lookup.
func (s *TeamService) GetSquad(idOrSlug string) (*canvasapi.TeamSquad, error) {
	return derefResult(canvasapi.GetTeamSquad(s.bgCtx(), idOrSlug))
}

// CreateSquad creates a squad.
func (s *TeamService) CreateSquad(in canvasapi.TeamSquadInput) (*canvasapi.TeamSquad, error) {
	out, err := derefResult(canvasapi.CreateTeamSquad(s.bgCtx(), in))
	if err == nil {
		s.changed("squads")
	}
	return out, err
}

// UpdateSquad replaces mutable squad fields (leader via SetSquadLeader).
func (s *TeamService) UpdateSquad(id string, in canvasapi.TeamSquadInput) (*canvasapi.TeamSquad, error) {
	out, err := derefResult(canvasapi.UpdateTeamSquad(s.bgCtx(), id, in))
	if err == nil {
		s.changed("squads")
	}
	return out, err
}

// SetSquadLeader reassigns the squad lead (auto-adds the new leader as member).
func (s *TeamService) SetSquadLeader(squadID, leaderID string) (*canvasapi.TeamSquad, error) {
	out, err := derefResult(canvasapi.SetTeamSquadLeader(s.bgCtx(), squadID, leaderID))
	if err == nil {
		s.changed("squads")
	}
	return out, err
}

// ArchiveSquad marks a squad archived (open work transfers to the former lead).
func (s *TeamService) ArchiveSquad(squadID string) (*canvasapi.TeamSquad, error) {
	out, err := derefResult(canvasapi.ArchiveTeamSquad(s.bgCtx(), squadID))
	if err == nil {
		s.changed("squads")
	}
	return out, err
}

// AddSquadMember adds a member row to a squad.
func (s *TeamService) AddSquadMember(squadID, memberType, memberID, role string) (*canvasapi.TeamSquadMember, error) {
	out, err := derefResult(canvasapi.AddTeamSquadMember(s.bgCtx(), squadID, memberType, memberID, role))
	if err == nil {
		s.changed("squads")
	}
	return out, err
}

// RemoveSquadMember removes a member (rejects removing the current leader).
func (s *TeamService) RemoveSquadMember(squadID, memberType, memberID string) error {
	if err := canvasapi.RemoveTeamSquadMember(s.bgCtx(), squadID, memberType, memberID); err != nil {
		return err
	}
	s.changed("squads")
	return nil
}

// ListSquadMembers returns members of a squad.
func (s *TeamService) ListSquadMembers(squadID string) ([]canvasapi.TeamSquadMember, error) {
	return sliceResult(canvasapi.ListTeamSquadMembers(s.bgCtx(), squadID))
}

// PreviewSquadBriefs renders the exact Leader + Member briefs for a squad.
func (s *TeamService) PreviewSquadBriefs(squadID string) (*canvasapi.TeamSquadBriefPreview, error) {
	return derefResult(canvasapi.PreviewTeamSquadBriefs(s.bgCtx(), squadID))
}

// ListSquadActivity returns squad activity rows with optional repo/issue filter and limit.
func (s *TeamService) ListSquadActivity(squadID, repoPath, issueID string, limit int) ([]canvasapi.TeamSquadActivity, error) {
	rows, err := canvasapi.ListTeamSquadActivity(s.bgCtx(), squadID)
	if err != nil {
		return nil, err
	}
	rp := strings.TrimSpace(repoPath)
	iid := strings.TrimSpace(issueID)
	filtered := make([]canvasapi.TeamSquadActivity, 0, len(rows))
	for _, r := range rows {
		if rp != "" && strings.TrimSpace(r.RepoPath) != rp {
			continue
		}
		if iid != "" && strings.TrimSpace(r.IssueID) != iid {
			continue
		}
		filtered = append(filtered, r)
	}
	if limit > 0 && len(filtered) > limit {
		filtered = filtered[len(filtered)-limit:]
	}
	return filtered, nil
}

// ---------------------------------------------------------------------------
// Skills
// ---------------------------------------------------------------------------

// ListSkills returns all skills ordered by slug.
func (s *TeamService) ListSkills() ([]canvasapi.TeamSkill, error) {
	return sliceResult(canvasapi.ListTeamSkills(s.bgCtx()))
}

// GetSkill fetches a skill by id, falling back to slug lookup.
func (s *TeamService) GetSkill(idOrSlug string) (*canvasapi.TeamSkill, error) {
	return derefResult(canvasapi.GetTeamSkill(s.bgCtx(), idOrSlug))
}

// CreateSkill creates a skill.
func (s *TeamService) CreateSkill(in canvasapi.TeamSkillInput) (*canvasapi.TeamSkill, error) {
	out, err := derefResult(canvasapi.CreateTeamSkill(s.bgCtx(), in))
	if err == nil {
		s.changed("skills")
	}
	return out, err
}

// UpdateSkill replaces mutable skill fields (slug immutable).
func (s *TeamService) UpdateSkill(id string, in canvasapi.TeamSkillInput) (*canvasapi.TeamSkill, error) {
	out, err := derefResult(canvasapi.UpdateTeamSkill(s.bgCtx(), id, in))
	if err == nil {
		s.changed("skills")
	}
	return out, err
}

// DeleteSkill removes a skill and its files/bindings.
func (s *TeamService) DeleteSkill(id string) error {
	if err := canvasapi.DeleteTeamSkill(s.bgCtx(), id); err != nil {
		return err
	}
	s.changed("skills")
	return nil
}

// ListSkillFiles returns supporting files for a skill.
func (s *TeamService) ListSkillFiles(skillID string) ([]canvasapi.TeamSkillFile, error) {
	return sliceResult(canvasapi.ListTeamSkillFiles(s.bgCtx(), skillID))
}

// UpsertSkillFile validates caps and inserts/replaces one supporting file.
func (s *TeamService) UpsertSkillFile(skillID, relPath, content string) (*canvasapi.TeamSkillFile, error) {
	out, err := derefResult(canvasapi.UpsertTeamSkillFile(s.bgCtx(), skillID, relPath, content))
	if err == nil {
		s.changed("skills")
	}
	return out, err
}

// DeleteSkillFile removes one supporting file.
func (s *TeamService) DeleteSkillFile(skillID, relPath string) error {
	if err := canvasapi.DeleteTeamSkillFile(s.bgCtx(), skillID, relPath); err != nil {
		return err
	}
	s.changed("skills")
	return nil
}

// SetAgentSkillEnabled binds/unbinds a skill to an agent.
func (s *TeamService) SetAgentSkillEnabled(agentID, skillID string, enabled bool) error {
	if err := canvasapi.SetTeamAgentSkill(s.bgCtx(), agentID, skillID, enabled); err != nil {
		return err
	}
	s.changed("agents")
	return nil
}

// ListAgentSkills returns skill bindings for an agent.
func (s *TeamService) ListAgentSkills(agentID string) ([]canvasapi.TeamSkillBinding, error) {
	return sliceResult(canvasapi.ListTeamAgentSkills(s.bgCtx(), agentID))
}

// ListSkillAgents returns agent bindings for a skill.
func (s *TeamService) ListSkillAgents(skillID string) ([]canvasapi.TeamSkillBinding, error) {
	return sliceResult(canvasapi.ListTeamSkillAgents(s.bgCtx(), skillID))
}

// ImportLocalSkillDir imports a directory containing SKILL.md + supporting files.
func (s *TeamService) ImportLocalSkillDir(dir string) (*canvasapi.TeamSkill, error) {
	slug := slugFromPath(dir)
	out, err := derefResult(canvasapi.ImportTeamSkillDir(s.bgCtx(), dir, slug))
	if err == nil {
		s.changed("skills")
	}
	return out, err
}

// ImportSkillURL fetches SKILL.md content from a URL and stores it as a skill.
func (s *TeamService) ImportSkillURL(url string) (*canvasapi.TeamSkill, error) {
	slug := slugFromURL(url)
	out, err := derefResult(canvasapi.ImportTeamSkillURL(s.bgCtx(), url, slug))
	if err == nil {
		s.changed("skills")
	}
	return out, err
}

// RefreshSkillFromSource re-reads a local dir or URL source.
func (s *TeamService) RefreshSkillFromSource(skillID string) (*canvasapi.TeamSkill, error) {
	out, err := derefResult(canvasapi.RefreshTeamSkill(s.bgCtx(), skillID))
	if err == nil {
		s.changed("skills")
	}
	return out, err
}

// ScanLocalRuntimeSkills lists skill dirs under well-known runtime roots without importing.
func (s *TeamService) ScanLocalRuntimeSkills() ([]string, error) {
	out := canvasapi.ScanTeamLocalRuntimeSkills()
	if out == nil {
		out = []string{}
	}
	return out, nil
}

// slugFromPath derives a skill slug from a directory path.
func slugFromPath(dirPath string) string {
	cleaned := strings.ReplaceAll(strings.TrimSpace(dirPath), "\\", "/")
	cleaned = strings.Trim(cleaned, "/")
	parts := strings.Split(cleaned, "/")
	base := strings.ToLower(strings.TrimSpace(parts[len(parts)-1]))
	var kept []rune
	for _, r := range base {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			kept = append(kept, r)
		case r == '-' || r == '_' || r == ' ' || r == '.':
			kept = append(kept, '-')
		}
	}
	slug := strings.Trim(string(kept), "-")
	for strings.Contains(slug, "--") {
		slug = strings.ReplaceAll(slug, "--", "-")
	}
	if slug == "" {
		slug = "imported-skill"
	}
	return slug
}

// slugFromURL derives a skill slug from a URL's last path segment.
func slugFromURL(rawURL string) string {
	trimmed := strings.Trim(strings.TrimSpace(rawURL), "/")
	parts := strings.Split(trimmed, "/")
	last := parts[len(parts)-1]
	if idx := strings.Index(last, "?"); idx >= 0 {
		last = last[:idx]
	}
	if strings.EqualFold(last, "SKILL.md") && len(parts) > 1 {
		last = parts[len(parts)-2]
	}
	last = strings.ToLower(strings.TrimSpace(last))
	var kept []rune
	for _, r := range last {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			kept = append(kept, r)
		case r == '-' || r == '_' || r == ' ' || r == '.':
			kept = append(kept, '-')
		}
	}
	slug := strings.Trim(string(kept), "-")
	for strings.Contains(slug, "--") {
		slug = strings.ReplaceAll(slug, "--", "-")
	}
	if slug == "" {
		slug = "imported-skill"
	}
	return slug
}

// ---------------------------------------------------------------------------
// Quick Actions
// ---------------------------------------------------------------------------

// ListQuickActions returns quick actions.
func (s *TeamService) ListQuickActions(includeArchived bool) ([]canvasapi.QuickAction, error) {
	return sliceResult(canvasapi.ListQuickActions(s.bgCtx(), includeArchived))
}

// CreateQuickAction creates a quick action.
func (s *TeamService) CreateQuickAction(in canvasapi.QuickActionInput) (*canvasapi.QuickAction, error) {
	out, err := derefResult(canvasapi.CreateQuickAction(s.bgCtx(), in))
	if err == nil {
		s.changed("quick_actions")
	}
	return out, err
}

// UpdateQuickAction updates a quick action.
func (s *TeamService) UpdateQuickAction(id string, in canvasapi.QuickActionInput) (*canvasapi.QuickAction, error) {
	out, err := derefResult(canvasapi.UpdateQuickAction(s.bgCtx(), id, in))
	if err == nil {
		s.changed("quick_actions")
	}
	return out, err
}

// ArchiveQuickAction archives a quick action.
func (s *TeamService) ArchiveQuickAction(id string) (*canvasapi.QuickAction, error) {
	out, err := derefResult(canvasapi.ArchiveQuickAction(s.bgCtx(), id))
	if err == nil {
		s.changed("quick_actions")
	}
	return out, err
}

// RestoreQuickAction restores a quick action.
func (s *TeamService) RestoreQuickAction(id string) (*canvasapi.QuickAction, error) {
	out, err := derefResult(canvasapi.RestoreQuickAction(s.bgCtx(), id))
	if err == nil {
		s.changed("quick_actions")
	}
	return out, err
}

// RunQuickAction runs a quick action against an issue.
func (s *TeamService) RunQuickAction(actionID, repoPath, issueID string, dryRun bool) (*CanvasQueueJob, error) {
	out, err := canvasapi.RunIssueQuickAction(s.bgCtx(), actionID, repoPath, issueID, dryRun)
	if err != nil {
		return nil, err
	}
	s.changed("quick_actions")
	return &out, nil
}
