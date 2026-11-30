package flow

import "context"

type LoopIssue struct {
	ID    string
	Title string
}

type LoopStore interface {
	Snapshot(ctx context.Context) (unfinished int, done int, ready []LoopIssue, err error)
	ClaimNext(ctx context.Context, by string) (LoopIssue, error)
	Close() error
}

// LoopIssueSummary/LoopStore are injected through Deps.OpenStore so packages do
// not rely on package-level init() globals.

