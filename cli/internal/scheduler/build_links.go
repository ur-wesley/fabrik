package scheduler

import (
	"context"
	"os"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
)

func resolveBoardRepoPath(ctx context.Context, boardID, fallbackRepo string) string {
	if repo := strings.TrimSpace(fallbackRepo); repo != "" {
		return repo
	}
	board, err := canvasstore.GetBoard(ctx, boardID)
	if err != nil {
		return ""
	}
	proj, err := canvasstore.GetProject(ctx, board.ProjectID)
	if err != nil || proj.RepoPath == nil {
		return ""
	}
	return strings.TrimSpace(*proj.RepoPath)
}

func formatBuildNodeTitle(parentTitle, jobTitle, kind string) string {
	base := strings.TrimSpace(jobTitle)
	if base == "" {
		base = strings.TrimSpace(parentTitle)
	}
	if base != "" {
		return base
	}
	if strings.EqualFold(strings.TrimSpace(kind), canvasstore.QueueKindVerify) {
		return "Verify"
	}
	return "Build"
}

func issueKindForThought(thoughtKind string) string {
	switch strings.ToLower(strings.TrimSpace(thoughtKind)) {
	case canvasstore.ThoughtKindRoot, canvasstore.ThoughtKindFeature, canvasstore.ThoughtKindSpec:
		return "feature"
	default:
		return "task"
	}
}

func createTrackedIssueForBuild(ctx context.Context, repoPath, title, body, thoughtKind, jobKind string) string {
	if strings.EqualFold(strings.TrimSpace(jobKind), canvasstore.QueueKindVerify) {
		return ""
	}
	repo := strings.TrimSpace(repoPath)
	if repo == "" {
		return ""
	}
	info, err := os.Stat(repo)
	if err != nil || !info.IsDir() {
		return ""
	}
	st, err := issuestore.Open(ctx, repo)
	if err != nil {
		return ""
	}
	defer closeQuiet(st)

	issueTitle := strings.TrimSpace(title)
	if issueTitle == "" {
		issueTitle = formatBuildNodeTitle("", "", jobKind)
	}
	issueBody := strings.TrimSpace(body)
	if issueBody == "" {
		issueBody = "Tracked for " + strings.ToLower(strings.TrimSpace(jobKind)) + " queue execution."
	}
	created, err := st.Create(ctx, issuestore.CreateInput{
		Title: issueTitle,
		Kind:  issueKindForThought(thoughtKind),
		Body:  issueBody,
	})
	if err != nil {
		return ""
	}
	return created.ID
}

func findReusableBuildThought(
	ctx context.Context,
	boardID string,
	srcThoughtID string,
	issueID string,
) (canvasstore.Thought, bool) {
	thoughts, err := canvasstore.ListThoughts(ctx, boardID)
	if err != nil {
		return canvasstore.Thought{}, false
	}
	byID := make(map[string]canvasstore.Thought, len(thoughts))
	for _, th := range thoughts {
		byID[th.ID] = th
	}
	if target, ok := findLinkedBuildThought(ctx, boardID, byID, srcThoughtID); ok {
		return target, true
	}
	if issueID != "" {
		for _, th := range thoughts {
			if !strings.EqualFold(th.Kind, canvasstore.ThoughtKindBuild) || th.IssueID == nil {
				continue
			}
			if strings.TrimSpace(*th.IssueID) == issueID {
				return th, true
			}
		}
	}
	return canvasstore.Thought{}, false
}

// findLinkedBuildThought returns the build thought linked from a source thought.
func findLinkedBuildThought(ctx context.Context, boardID string,
	byID map[string]canvasstore.Thought, srcThoughtID string) (canvasstore.Thought, bool) {
	if srcThoughtID == "" {
		return canvasstore.Thought{}, false
	}
	edges, err := canvasstore.ListEdges(ctx, boardID)
	if err != nil {
		return canvasstore.Thought{}, false
	}
	for _, edge := range edges {
		if edge.FromID != srcThoughtID {
			continue
		}
		if edge.Kind != canvasstore.EdgeKindLeadsTo && edge.Kind != canvasstore.EdgeKindImplements {
			continue
		}
		if target, ok := byID[edge.ToID]; ok && strings.EqualFold(target.Kind, canvasstore.ThoughtKindBuild) {
			return target, true
		}
	}
	return canvasstore.Thought{}, false
}

func placeBuildThought(ctx context.Context, boardID string, parentThoughtID *string, buildThoughtID string) {
	hint := canvasstore.PlacementHint{Direction: "right"}
	if parentThoughtID != nil {
		hint.AnchorThoughtID = strings.TrimSpace(*parentThoughtID)
	}
	if _, err := canvasstore.PlaceThought(ctx, boardID, buildThoughtID, hint); err != nil {
		return
	}
}

func ensureThoughtByIssue(ctx context.Context, boardID, repoPath, issueID string) (canvasstore.Thought, bool) {
	thoughts, err := canvasstore.ListThoughts(ctx, boardID)
	if err == nil {
		for _, th := range thoughts {
			if th.IssueID != nil && strings.TrimSpace(*th.IssueID) == issueID {
				return th, true
			}
		}
	}
	if repoPath == "" {
		return canvasstore.Thought{}, false
	}
	th, err := OpenIssueAsRoot(ctx, boardID, repoPath, issueID)
	if err != nil {
		return canvasstore.Thought{}, false
	}
	return th, true
}

// ensureQueueBuildLinks tracks sequential build/verify jobs directly on their
// source Canvas thought (without spawning duplicate build child nodes) and
// smart-links a Fabrik issue on build jobs using the thought's kind and body.
func ensureQueueBuildLinks(ctx context.Context, boardID string, in *canvasstore.QueueJobInput) {
	if in == nil {
		return
	}
	repo := resolveBoardRepoPath(ctx, boardID, in.RepoPath)
	if strings.TrimSpace(in.RepoPath) == "" && repo != "" {
		in.RepoPath = repo
	}

	thoughtID := strings.TrimSpace(in.ThoughtID)
	issueID := strings.TrimSpace(in.IssueID)

	if thoughtID != "" {
		linkBuildThoughtByID(ctx, boardID, repo, in, thoughtID, issueID)
		return
	}
	if issueID != "" {
		linkBuildThoughtByIssue(ctx, boardID, repo, in, issueID)
		return
	}

	resolvedTitle := strings.TrimSpace(in.Title)
	if resolvedTitle == "" {
		resolvedTitle = ResolveQueueJobTitle(ctx, ResolveTitleInput{
			BoardID: boardID, RepoPath: repo, IssueID: issueID, Kind: in.Kind,
		})
	}
	if issueID == "" && repo != "" {
		issueID = createTrackedIssueForBuild(ctx, repo, resolvedTitle, "", canvasstore.ThoughtKindBuild, in.Kind)
	}
	buildTh, err := canvasstore.CreateThought(ctx, boardID, canvasstore.ThoughtInput{
		Kind:  canvasstore.ThoughtKindBuild,
		Title: formatBuildNodeTitle("", resolvedTitle, in.Kind),
	})
	if err != nil {
		in.IssueID = issueID
		return
	}
	if issueID != "" {
		if _, lerr := canvasstore.LinkThoughtIssue(ctx, buildTh.ID, issueID, repo); lerr != nil {
			_ = lerr // Best-effort link; the new thought is tracked regardless.
		}
	}
	placeBuildThought(ctx, boardID, nil, buildTh.ID)
	in.ThoughtID = buildTh.ID
	in.IssueID = issueID
}

// linkBuildThoughtByID links a queue job to an explicit source thought.
func linkBuildThoughtByID(ctx context.Context, boardID, repo string, in *canvasstore.QueueJobInput,
	thoughtID, issueID string) {
	srcTh, err := canvasstore.GetThought(ctx, thoughtID)
	if err != nil || srcTh.BoardID != boardID {
		return
	}
	if issueID == "" && srcTh.IssueID != nil {
		issueID = strings.TrimSpace(*srcTh.IssueID)
	}
	if issueID == "" && repo != "" && !strings.EqualFold(in.Kind, canvasstore.QueueKindVerify) {
		issueID = createTrackedIssueForBuild(ctx, repo, buildTitleHint(in.Title, srcTh.Title),
			srcTh.Body, srcTh.Kind, in.Kind)
		if issueID != "" && (srcTh.IssueID == nil || strings.TrimSpace(*srcTh.IssueID) == "") {
			if _, lerr := canvasstore.LinkThoughtIssue(ctx, srcTh.ID, issueID, repo); lerr != nil {
				_ = lerr // Best-effort link; the job still tracks the issue ID below.
			}
		}
	}
	if strings.TrimSpace(in.Title) == "" {
		in.Title = ResolveQueueJobTitle(ctx, ResolveTitleInput{
			BoardID: boardID, RepoPath: repo, ThoughtID: srcTh.ID, IssueID: issueID, Kind: in.Kind,
		})
	}
	if issueID != "" && (srcTh.IssueID == nil || strings.TrimSpace(*srcTh.IssueID) == "") {
		if _, lerr := canvasstore.LinkThoughtIssue(ctx, srcTh.ID, issueID, repo); lerr != nil {
			_ = lerr // Best-effort backfill; in.IssueID below still tracks the issue.
		}
	}
	in.ThoughtID = srcTh.ID
	in.IssueID = issueID
}

// linkBuildThoughtByIssue reuses or creates a thought for an issue-linked job.
func linkBuildThoughtByIssue(ctx context.Context, boardID, repo string, in *canvasstore.QueueJobInput, issueID string) {
	if strings.TrimSpace(in.Title) == "" {
		in.Title = ResolveQueueJobTitle(ctx, ResolveTitleInput{
			BoardID: boardID, RepoPath: repo, IssueID: issueID, Kind: in.Kind,
		})
	}
	if existingBuild, found := findReusableBuildThought(ctx, boardID, "", issueID); found {
		in.ThoughtID = existingBuild.ID
		in.IssueID = issueID
		return
	}
	if srcTh, ok := ensureThoughtByIssue(ctx, boardID, repo, issueID); ok {
		in.ThoughtID = srcTh.ID
		in.IssueID = issueID
	}
}

// buildTitleHint prefers an explicit title, falling back to the thought title.
func buildTitleHint(explicit, thought string) string {
	if titleHint := strings.TrimSpace(explicit); titleHint != "" {
		return titleHint
	}
	return thought
}
