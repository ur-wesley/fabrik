// Team facades expose Agent/Skill/ContextReceipt helpers for GUI/CLI without
// importing canvasstore directly.
package canvasapi

import (
	"context"
	"fmt"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/scheduler"
	"github.com/ur-wesley/fabrik/cli/internal/store"
)

// TeamAgent aliases.
type (
	TeamAgent           = canvasstore.AgentProfile
	TeamAgentInput      = canvasstore.AgentInput
	TeamSkill           = canvasstore.Skill
	TeamSkillInput      = canvasstore.SkillInput
	TeamSkillFile       = canvasstore.SkillFile
	TeamSkillBinding    = canvasstore.AgentSkillBinding
	TeamContextReceipt  = canvasstore.RunContextReceipt
	TeamSquad           = canvasstore.Squad
	TeamSquadInput      = canvasstore.SquadInput
	TeamSquadMember     = canvasstore.SquadMember
	TeamSquadActivity   = canvasstore.SquadActivity
	TeamSquadActivityIn = canvasstore.SquadActivityInput
	// TeamSquadBriefPreview is the squad briefing preview (leader + member briefs).
	TeamSquadBriefPreview = scheduler.SquadBriefPreview
)

// ListTeamAgents returns agents (excluding archived by default).
func ListTeamAgents(ctx context.Context, includeArchived bool) ([]TeamAgent, error) {
	return canvasstore.ListAgents(ctx, includeArchived)
}

// GetTeamAgent fetches an agent by id, falling back to slug lookup.
func GetTeamAgent(ctx context.Context, idOrSlug string) (TeamAgent, error) {
	idOrSlug = strings.TrimSpace(idOrSlug)
	if a, err := canvasstore.GetAgent(ctx, idOrSlug); err == nil {
		return a, nil
	}
	return canvasstore.GetAgentBySlug(ctx, idOrSlug)
}

// CreateTeamAgent creates an agent profile.
func CreateTeamAgent(ctx context.Context, in TeamAgentInput) (TeamAgent, error) {
	return canvasstore.CreateAgent(ctx, in)
}

// UpdateTeamAgent updates an agent profile.
func UpdateTeamAgent(ctx context.Context, id string, in TeamAgentInput) (TeamAgent, error) {
	return canvasstore.UpdateAgent(ctx, id, in)
}

// ArchiveTeamAgent archives an agent profile.
func ArchiveTeamAgent(ctx context.Context, id string) (TeamAgent, error) {
	return canvasstore.ArchiveAgent(ctx, id)
}

// RestoreTeamAgent restores an archived agent profile.
func RestoreTeamAgent(ctx context.Context, id string) (TeamAgent, error) {
	return canvasstore.RestoreAgent(ctx, id)
}

// DuplicateTeamAgent copies an agent profile under a new slug.
func DuplicateTeamAgent(ctx context.Context, id, newSlug string) (TeamAgent, error) {
	return canvasstore.DuplicateAgent(ctx, id, newSlug)
}

// ListTeamSkills returns all skills.
func ListTeamSkills(ctx context.Context) ([]TeamSkill, error) {
	return canvasstore.ListSkills(ctx)
}

// GetTeamSkill fetches a skill by id, falling back to slug lookup.
func GetTeamSkill(ctx context.Context, idOrSlug string) (TeamSkill, error) {
	idOrSlug = strings.TrimSpace(idOrSlug)
	if s, err := canvasstore.GetSkill(ctx, idOrSlug); err == nil {
		return s, nil
	}
	return canvasstore.GetSkillBySlug(ctx, idOrSlug)
}

// CreateTeamSkill creates a skill.
func CreateTeamSkill(ctx context.Context, in TeamSkillInput) (TeamSkill, error) {
	return canvasstore.CreateSkill(ctx, in)
}

// UpdateTeamSkill replaces mutable skill fields (slug immutable).
func UpdateTeamSkill(ctx context.Context, id string, in TeamSkillInput) (TeamSkill, error) {
	return canvasstore.UpdateSkill(ctx, id, in)
}

// DeleteTeamSkill removes a skill and its files/bindings.
func DeleteTeamSkill(ctx context.Context, id string) error {
	return canvasstore.DeleteSkill(ctx, id)
}

// ListTeamSkillFiles returns supporting files for a skill.
func ListTeamSkillFiles(ctx context.Context, skillID string) ([]TeamSkillFile, error) {
	return canvasstore.ListSkillFiles(ctx, skillID)
}

// UpsertTeamSkillFile validates caps and inserts/replaces one supporting file.
func UpsertTeamSkillFile(ctx context.Context, skillID, relPath, content string) (TeamSkillFile, error) {
	return canvasstore.UpsertSkillFile(ctx, skillID, relPath, content)
}

// DeleteTeamSkillFile removes one supporting file.
func DeleteTeamSkillFile(ctx context.Context, skillID, relPath string) error {
	return canvasstore.DeleteSkillFile(ctx, skillID, relPath)
}

// ListTeamSkillAgents returns agent bindings for a skill.
func ListTeamSkillAgents(ctx context.Context, skillID string) ([]TeamSkillBinding, error) {
	return canvasstore.ListSkillAgents(ctx, skillID)
}

// ScanTeamLocalRuntimeSkills lists skill dirs under well-known runtime roots without importing.
func ScanTeamLocalRuntimeSkills() []string {
	return canvasstore.ScanLocalRuntimeSkills()
}

func ImportTeamSkillDir(ctx context.Context, dir, slug string) (TeamSkill, error) {
	return canvasstore.ImportLocalSkillDir(ctx, dir, slug)
}

func ImportTeamSkillURL(ctx context.Context, url, slug string) (TeamSkill, error) {
	return canvasstore.ImportSkillURL(ctx, url, slug)
}

func RefreshTeamSkill(ctx context.Context, idOrSlug string) (TeamSkill, error) {
	sk, err := GetTeamSkill(ctx, idOrSlug)
	if err != nil {
		return TeamSkill{}, err
	}
	return canvasstore.RefreshSkillFromSource(ctx, sk.ID)
}

// SetTeamAgentSkill toggles an agent<->skill binding.
func SetTeamAgentSkill(ctx context.Context, agentID, skillID string, enabled bool) error {
	return canvasstore.SetAgentSkillEnabled(ctx, agentID, skillID, enabled)
}

// ListTeamAgentSkills returns an agent's skill bindings.
func ListTeamAgentSkills(ctx context.Context, agentID string) ([]TeamSkillBinding, error) {
	return canvasstore.ListAgentSkills(ctx, agentID)
}

// SaveTeamContextReceipt persists a run context receipt.
func SaveTeamContextReceipt(ctx context.Context, r TeamContextReceipt) (TeamContextReceipt, error) {
	return canvasstore.SaveRunContextReceipt(ctx, r)
}

// GetTeamContextReceipt fetches a run context receipt.
func GetTeamContextReceipt(ctx context.Context, jobID string) (TeamContextReceipt, error) {
	return canvasstore.GetRunContextReceipt(ctx, jobID)
}

// EnsureDefaultTeam seeds built-in agents + delivery squad idempotently.
func EnsureDefaultTeam(ctx context.Context) error {
	return canvasstore.EnsureDefaultAgentsAndSquads(ctx)
}

// Squad CRUD + members + activity facades.

func ListTeamSquads(ctx context.Context, includeArchived bool) ([]TeamSquad, error) {
	return canvasstore.ListSquads(ctx, includeArchived)
}

func GetTeamSquad(ctx context.Context, idOrSlug string) (TeamSquad, error) {
	idOrSlug = strings.TrimSpace(idOrSlug)
	if s, err := canvasstore.GetSquad(ctx, idOrSlug); err == nil {
		return s, nil
	}
	return canvasstore.GetSquadBySlug(ctx, idOrSlug)
}

func CreateTeamSquad(ctx context.Context, in TeamSquadInput) (TeamSquad, error) {
	return canvasstore.CreateSquad(ctx, in)
}

func UpdateTeamSquad(ctx context.Context, id string, in TeamSquadInput) (TeamSquad, error) {
	return canvasstore.UpdateSquad(ctx, id, in)
}

func ArchiveTeamSquad(ctx context.Context, id string) (TeamSquad, error) {
	return canvasstore.ArchiveSquad(ctx, id)
}

func SetTeamSquadLeader(ctx context.Context, squadID, newLeaderID string) (TeamSquad, error) {
	return canvasstore.SetSquadLeader(ctx, squadID, newLeaderID)
}

func ListTeamSquadMembers(ctx context.Context, squadID string) ([]TeamSquadMember, error) {
	sq, err := GetTeamSquad(ctx, squadID)
	if err != nil {
		return nil, err
	}
	return canvasstore.ListSquadMembers(ctx, sq.ID)
}

func AddTeamSquadMember(ctx context.Context, squadID, memberType, memberID, role string) (TeamSquadMember, error) {
	sq, err := GetTeamSquad(ctx, squadID)
	if err != nil {
		return TeamSquadMember{}, err
	}
	return canvasstore.AddSquadMember(ctx, sq.ID, memberType, memberID, role)
}

func RemoveTeamSquadMember(ctx context.Context, squadID, memberType, memberID string) error {
	sq, err := GetTeamSquad(ctx, squadID)
	if err != nil {
		return err
	}
	return canvasstore.RemoveSquadMember(ctx, sq.ID, memberType, memberID)
}

func ListTeamSquadActivity(ctx context.Context, squadID string) ([]TeamSquadActivity, error) {
	sq, err := GetTeamSquad(ctx, squadID)
	if err != nil {
		return nil, err
	}
	return canvasstore.ListSquadActivity(ctx, sq.ID)
}

func RecordTeamSquadActivity(ctx context.Context, in TeamSquadActivityIn) (TeamSquadActivity, error) {
	return canvasstore.RecordSquadActivity(ctx, in)
}

// Squad briefing/router facades (scheduler-owned logic).

func PreviewTeamSquadBriefs(ctx context.Context, squadID string) (scheduler.SquadBriefPreview, error) {
	return scheduler.PreviewSquadBriefs(ctx, squadID)
}

func EvaluateTeamSquadRouting(ctx context.Context, in scheduler.SquadCommentRouteInput) (scheduler.SquadRouteDecision, error) {
	return scheduler.EvaluateSquadCommentRouting(ctx, in)
}

func EscalateTeamSquadRun(ctx context.Context, squadID, repoPath, issueID, failedAgentID, runID, errSummary string) (scheduler.SquadLeadWake, error) {
	return scheduler.EscalateSquadRunFailure(ctx, squadID, repoPath, issueID, failedAgentID, runID, errSummary)
}

func ValidateTeamCommentForRun(ctx context.Context, runID string) error {
	return scheduler.ValidateCommentAllowedForRun(ctx, runID)
}

func ResolveTeamProjectLead(repoRoot string) (store.LeadConfig, error) {
	return scheduler.ResolveProjectLead(repoRoot)
}

// DraftTeamAgent builds an unsaved agent profile draft from a plain-English
// description. It never writes to the store; the caller persists via
// CreateTeamAgent after the user reviews the draft.
func DraftTeamAgent(ctx context.Context, description string) (TeamAgent, error) {
	_ = ctx
	desc := strings.TrimSpace(description)
	if desc == "" {
		return TeamAgent{}, fmt.Errorf("fabrik: agent description is required")
	}
	words := strings.Fields(desc)
	slugWords := make([]string, 0, 4)
	for _, w := range words {
		clean := strings.ToLower(strings.Trim(w, ".,;:!?()[]{}\"'"))
		kept := make([]rune, 0, len(clean))
		for _, r := range clean {
			if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
				kept = append(kept, r)
			}
		}
		if len(kept) < 3 {
			continue
		}
		slugWords = append(slugWords, string(kept))
		if len(slugWords) == 4 {
			break
		}
	}
	slug := strings.Join(slugWords, "-")
	if len(slug) > 28 {
		slug = slug[:28]
		slug = strings.Trim(slug, "-")
	}
	if slug == "" {
		slug = "draft-agent"
	}
	name := desc
	if len(name) > 48 {
		name = strings.TrimSpace(name[:48])
	}
	if idx := strings.Index(name, "."); idx > 8 {
		name = strings.TrimSpace(name[:idx])
	}
	if name == "" {
		name = "Draft Agent"
	}
	return TeamAgent{
		Slug:                 slug,
		Name:                 name,
		Description:          desc,
		Instructions:         "Draft from request: " + desc + "\n\nRole: teammate specialist. Refine instructions, provider, and skills before assigning work.",
		Role:                 canvasstore.AgentRoleTeammate,
		Provider:             "opencode",
		ThinkingLevel:        "auto",
		AccessMode:           "full",
		MaxConcurrentRuns:    1,
		ConversationStarters: []string{},
		ExtraArgs:            []string{},
		DisabledLocalSkills:  []string{},
	}, nil
}

// ListTeamQueueSnapshot returns queued + running queue jobs across all
// projects/boards so Team workloads can be computed without a board context.
func ListTeamQueueSnapshot(ctx context.Context) ([]QueueJob, error) {
	projects, err := ListProjects()
	if err != nil {
		return nil, err
	}
	var out []QueueJob
	for _, p := range projects {
		boards, berr := ListBoards(p.ID)
		if berr != nil {
			continue
		}
		for _, b := range boards {
			jobs, jerr := ListQueueJobs(b.ID)
			if jerr != nil {
				continue
			}
			for _, j := range jobs {
				if j.Status == QueueStatusQueued || j.Status == QueueStatusRunning {
					out = append(out, j)
				}
			}
		}
	}
	if out == nil {
		out = []QueueJob{}
	}
	_ = ctx
	return out, nil
}
