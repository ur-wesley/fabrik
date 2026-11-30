package main

import "github.com/ur-wesley/fabrik/gui/internal/memory"

// MemoryService exposes Fabrik memory queries and mutations over Wails RPC.
type MemoryService struct {
	client *memory.Client
}

func (s *MemoryService) GetContext(repo string) (*MemContext, error) {
	return s.client.Context(repo)
}

func (s *MemoryService) List(repo string, limit, offset int, project, kind string) (*MemListPage, error) {
	return s.client.List(repo, limit, offset, project, kind)
}

func (s *MemoryService) Search(repo, query, project string, limit, offset int, kind string) ([]Observation, error) {
	return s.client.Search(repo, memory.SearchOptions{
		Query:   query,
		Project: project,
		Limit:   limit,
		Offset:  offset,
		Kind:    kind,
	})
}

func (s *MemoryService) GetObservation(repo, id string) (*Observation, error) {
	return s.client.Get(repo, id)
}

func (s *MemoryService) Detail(repo, id string) (*Observation, error) {
	return s.client.Get(repo, id)
}

func (s *MemoryService) Save(repo, title, body, kind, topicKey, symbolID string) (*Observation, error) {
	return s.client.Save(repo, memory.SaveInput{
		Title:    title,
		Body:     body,
		Kind:     kind,
		TopicKey: topicKey,
		SymbolID: symbolID,
	})
}

func (s *MemoryService) Update(repo, id, title, body, kind, topicKey, symbolID string) (*Observation, error) {
	return s.client.Update(repo, memory.UpdateInput{
		ID:       id,
		Title:    title,
		Body:     body,
		Kind:     kind,
		TopicKey: topicKey,
		SymbolID: symbolID,
	})
}

func (s *MemoryService) Delete(repo, id string) error {
	return s.client.Delete(repo, id)
}

func (s *MemoryService) Timeline(repo, id string, limit int, project string) (*MemTimeline, error) {
	return s.client.Timeline(repo, id, limit, project)
}

func (s *MemoryService) Stats(repo string) (*MemStats, error) {
	return s.client.Stats(repo)
}

func (s *MemoryService) Check(repo string) (*MemCheck, error) {
	return s.client.Check(repo)
}

func (s *MemoryService) Diagnostics(repo string) (*MemDiagnostics, error) {
	return s.client.Diagnostics(repo)
}
