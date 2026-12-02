package main

import "github.com/ur-wesley/fabrik/gui/internal/terminal"

// TerminalService exposes PTY terminal lifecycle and I/O over Wails RPC.
type TerminalService struct {
	mgr *terminal.Manager
}

func (s *TerminalService) DetectShells() ([]TerminalShellProfile, error) {
	return s.mgr.DetectShells()
}

func (s *TerminalService) Create(req TerminalCreateRequest) (*TerminalSessionInfo, error) {
	return s.mgr.Create(req)
}

func (s *TerminalService) List(repoPath string) ([]TerminalSessionInfo, error) {
	return s.mgr.List(repoPath)
}

func (s *TerminalService) Write(sessionID, data string) error {
	return s.mgr.Write(sessionID, data)
}

func (s *TerminalService) Resize(sessionID string, cols, rows int) error {
	return s.mgr.Resize(sessionID, cols, rows)
}

func (s *TerminalService) Buffer(sessionID string) (string, error) {
	return s.mgr.Buffer(sessionID)
}

// BufferSnapshot returns the replay buffer and the sequence number of its last chunk.
func (s *TerminalService) BufferSnapshot(sessionID string) (TerminalBufferSnapshot, error) {
	snap, err := s.mgr.BufferSnapshot(sessionID)
	return TerminalBufferSnapshot(snap), err
}

func (s *TerminalService) SendSignal(sessionID, signal string) error {
	return s.mgr.SendSignal(sessionID, signal)
}

func (s *TerminalService) Close(sessionID string) error {
	return s.mgr.Close(sessionID)
}

func (s *TerminalService) CloseRepo(repoPath string) error {
	return s.mgr.CloseRepo(repoPath)
}

func (s *TerminalService) ActiveCounts() map[string]int {
	return s.mgr.ActiveCounts()
}
