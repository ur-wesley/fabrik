package scheduler

import (
	"context"
	"os"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
)

func derefTrimmed(s *string) string {
	if s == nil {
		return ""
	}
	return strings.TrimSpace(*s)
}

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
	defer st.Close()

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
	if srcThoughtID != "" {
		if edges, eerr := canvasstore.ListEdges(ctx, boardID); eerr == nil {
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
		}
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

func placeBuildThought(ctx context.Context, boardID string, parentThoughtID *string, buildThoughtID string) {
	hint := canvasstore.PlacementHint{Direction: "right"}
	if parentThoughtID != nil {
		hint.AnchorThoughtID = strings.TrimSpace(*parentThoughtID)
	}
	_, _ = canvasstore.PlaceThought(ctx, boardID, buildThoughtID, hint)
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
		srcTh, err := canvasstore.GetThought(ctx, thoughtID)
		if err != nil || srcTh.BoardID != boardID {
			return
		}
		if issueID == "" && srcTh.IssueID != nil {
			issueID = strings.TrimSpace(*srcTh.IssueID)
		}
		if issueID == "" && repo != "" && !strings.EqualFold(in.Kind, canvasstore.QueueKindVerify) {
			titleHint := strings.TrimSpace(in.Title)
			if titleHint == "" {
				titleHint = srcTh.Title
			}
			issueID = createTrackedIssueForBuild(ctx, repo, titleHint, srcTh.Body, srcTh.Kind, in.Kind)
			if issueID != "" && (srcTh.IssueID == nil || strings.TrimSpace(*srcTh.IssueID) == "") {
				_, _ = canvasstore.LinkThoughtIssue(ctx, srcTh.ID, issueID, repo)
			}
		}
		if strings.TrimSpace(in.Title) == "" {
			in.Title = ResolveQueueJobTitle(ctx, ResolveTitleInput{
				BoardID: boardID, RepoPath: repo, ThoughtID: srcTh.ID, IssueID: issueID, Kind: in.Kind,
			})
		}
		if issueID != "" && (srcTh.IssueID == nil || strings.TrimSpace(*srcTh.IssueID) == "") {
			_, _ = canvasstore.LinkThoughtIssue(ctx, srcTh.ID, issueID, repo)
		}
		in.ThoughtID = srcTh.ID
		in.IssueID = issueID
		return
	}

	if issueID != "" {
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
			return
		}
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
	if err == nil {
		if issueID != "" {
			_, _ = canvasstore.LinkThoughtIssue(ctx, buildTh.ID, issueID, repo)
		}
		placeBuildThought(ctx, boardID, nil, buildTh.ID)
		in.ThoughtID = buildTh.ID
	}
	in.IssueID = issueID
}
