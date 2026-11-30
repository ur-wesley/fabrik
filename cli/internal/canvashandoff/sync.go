package canvashandoff

import (
	"context"
	"fmt"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
	"github.com/ur-wesley/fabrik/cli/internal/issuestore"
)

type IssueStatusEntry struct {
	ThoughtID string `json:"thought_id"`
	IssueID   string `json:"issue_id"`
	Status    string `json:"status"`
	Repo      string `json:"repo,omitempty"`
}

type SyncStatusResult struct {
	ByThought map[string]string         `json:"by_thought"`
	Entries   []IssueStatusEntry        `json:"entries"`
}

func SyncBoardIssueStatus(ctx context.Context, boardID string) (map[string]string, error) {
	res, err := SyncBoardIssueStatusDetail(ctx, boardID)
	if err != nil {
		return nil, err
	}
	return res.ByThought, nil
}

func SyncBoardIssueStatusDetail(ctx context.Context, boardID string) (SyncStatusResult, error) {
	boardID = strings.TrimSpace(boardID)
	if boardID == "" {
		return SyncStatusResult{}, fmt.Errorf("fabrik: board id is required")
	}
	thoughts, err := canvasstore.ListThoughts(ctx, boardID)
	if err != nil {
		return SyncStatusResult{}, err
	}
	byThought := map[string]string{}
	entries := []IssueStatusEntry{}
	stores := map[string]*issuestore.Store{}

	closeStores := func() {
		for _, st := range stores {
			_ = st.Close()
		}
	}
	defer closeStores()

	for _, th := range thoughts {
		if th.IssueID == nil || th.IssueRepo == nil {
			continue
		}
		issueID := strings.TrimSpace(*th.IssueID)
		repo := strings.TrimSpace(*th.IssueRepo)
		if issueID == "" || repo == "" {
			continue
		}
		st, ok := stores[repo]
		if !ok {
			var err error
			st, err = issuestore.Open(ctx, repo)
			if err != nil {
				return SyncStatusResult{}, fmt.Errorf("fabrik: open issue store %q: %w", repo, err)
			}
			stores[repo] = st
		}
		iss, err := st.Get(ctx, issueID)
		if err != nil {
			continue
		}
		byThought[th.ID] = iss.Status
		entries = append(entries, IssueStatusEntry{
			ThoughtID: th.ID, IssueID: issueID, Status: iss.Status, Repo: repo,
		})
	}
	if byThought == nil {
		byThought = map[string]string{}
	}
	if entries == nil {
		entries = []IssueStatusEntry{}
	}
	return SyncStatusResult{ByThought: byThought, Entries: entries}, nil
}