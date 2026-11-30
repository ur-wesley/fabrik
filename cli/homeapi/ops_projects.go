package homeapi

import (
	"context"
	"encoding/json"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

type projectView struct {
	ID       string  `json:"id"`
	Title    string  `json:"title"`
	RepoPath *string `json:"repo_path"`
}

func registerProjects(r *Registry) {
	r.Register(Op{
		Namespace: "projects", Name: "list", Signature: "list(): {id: string; title: string; repo_path: string | null}[]",
		Doc: "list canvas projects", Risk: RiskRead,
		Run: func(ctx context.Context, args json.RawMessage) (any, *OpCall, error) {
			projects, err := canvasstore.ListProjects(ctx)
			if err != nil {
				return nil, nil, err
			}
			out := make([]projectView, 0, len(projects))
			for _, p := range projects {
				out = append(out, projectView{ID: p.ID, Title: p.Title, RepoPath: p.RepoPath})
			}
			return out, nil, nil
		},
	})
}
