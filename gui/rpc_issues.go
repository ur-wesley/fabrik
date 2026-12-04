package main

import (
	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/gui/internal/issues"
)

// IssueService exposes Fabrik issue management over Wails RPC.
type IssueService struct {
	client *issues.Client
}

func (s *IssueService) List(repo string) ([]Issue, error) {
	return s.client.List(repo)
}

func (s *IssueService) Ready(repo string) ([]string, error) {
	return s.client.Ready(repo)
}

func (s *IssueService) Show(repo, id string) (*IssueDetail, error) {
	return s.client.Show(repo, id)
}

func (s *IssueService) Create(repo, title, body, acceptance, kind string, priority int) (*Issue, error) {
	iss, err := s.client.Create(repo, issues.CreateInput{
		Title:      title,
		Body:       body,
		Acceptance: acceptance,
		Kind:       kind,
		Priority:   priority,
	})
	if err == nil && iss != nil {
		canvasapi.CanvasPublishFabrikEvent(canvasapi.FabrikTriggerEvent{
			Name:      "issue.created",
			RepoPath:  repo,
			IssueID:   iss.ID,
			IssueKind: iss.Kind,
			Priority:  iss.Priority,
		})
	}
	return iss, err
}

func (s *IssueService) CreateTicket(repo string, in issues.CreateInput) (*Issue, error) {
	iss, err := s.client.Create(repo, in)
	if err == nil && iss != nil {
		canvasapi.CanvasPublishFabrikEvent(canvasapi.FabrikTriggerEvent{
			Name:      "issue.created",
			RepoPath:  repo,
			IssueID:   iss.ID,
			IssueKind: iss.Kind,
			Priority:  iss.Priority,
		})
	}
	return iss, err
}

func (s *IssueService) Transition(repo, id, status, note, by string, force bool) (*Issue, error) {
	return s.client.Transition(repo, id, status, note, by, force)
}

func (s *IssueService) Update(repo, id string, in issues.UpdateInput) (*Issue, error) {
	return s.client.Update(repo, id, in)
}

func (s *IssueService) Claim(repo, id, by string, force bool) error {
	err := s.client.Claim(repo, id, by, force)
	if err == nil {
		canvasapi.CanvasPublishFabrikEvent(canvasapi.FabrikTriggerEvent{
			Name:     "issue.claimed",
			RepoPath: repo,
			IssueID:  id,
		})
	}
	return err
}

func (s *IssueService) Unclaim(repo, id, by string, force bool) error {
	return s.client.Unclaim(repo, id, by, force)
}

func (s *IssueService) Close(repo, id, reason, by string, force bool) error {
	err := s.client.Close(repo, id, reason, by, force)
	if err == nil {
		canvasapi.CanvasPublishFabrikEvent(canvasapi.FabrikTriggerEvent{
			Name:     "issue.closed",
			RepoPath: repo,
			IssueID:  id,
		})
	}
	return err
}

func (s *IssueService) AddDependency(repo, blocked, blocker, kind string) error {
	return s.client.AddDependency(repo, blocked, blocker, kind)
}

func (s *IssueService) AddComment(repo, id, body string) error {
	return s.client.AddComment(repo, id, body)
}
