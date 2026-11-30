package main

import (
	"context"
	"strings"

	"github.com/ur-wesley/fabrik/cli/canvasapi"
	"github.com/ur-wesley/fabrik/cli/homeapi"
	"github.com/ur-wesley/fabrik/gui/internal/events"
)

// homeToolEndKind is the ACP tool_end event kind (canvasacp.EventKindToolEnd, internal to the cli module).
const homeToolEndKind = "tool_end"

// HomeChangedEvent tells the Home screen which namespaces may have changed.
// "*" means unknown scope (a fabrik_exec tool finished during chat).
type HomeChangedEvent struct {
	Namespaces []string `json:"namespaces"`
}

// HomeService exposes Home change-set review (list, apply, discard, undo) over Wails RPC.
type HomeService struct {
	emit events.Emitter
}

func (s *HomeService) ListChangeSets(status string) ([]homeapi.ChangeSet, error) {
	out, err := homeapi.ListChangeSets(status)
	return nonNilSlice(out), err
}

func (s *HomeService) ApplyChangeSet(id string) (*homeapi.ChangeSet, error) {
	cs, err := homeapi.ApplyChangeSet(context.Background(), homeapi.Default(), id)
	if err != nil {
		return nil, err
	}
	s.afterChange(cs)
	return &cs, nil
}

func (s *HomeService) UndoChangeSet(id string) (*homeapi.ChangeSet, error) {
	cs, err := homeapi.UndoChangeSet(context.Background(), homeapi.Default(), id)
	if err != nil {
		return nil, err
	}
	s.afterChange(cs)
	return &cs, nil
}

func (s *HomeService) DiscardChangeSet(id string) (*homeapi.ChangeSet, error) {
	cs, err := homeapi.DiscardChangeSet(id)
	if err != nil {
		return nil, err
	}
	s.afterChange(cs)
	return &cs, nil
}

// afterChange emits the refresh hint and, when settings changed, reloads live ACP providers.
func (s *HomeService) afterChange(cs homeapi.ChangeSet) {
	namespaces := homeNamespaces(cs)
	for _, ns := range namespaces {
		if ns == "settings" {
			if cfg, err := canvasapi.GetCanvasConfigFull(); err == nil {
				canvasapi.RefreshACPFromConfig(cfg)
			}
			break
		}
	}
	s.emit.Emit(HomeEventChanged, HomeChangedEvent{Namespaces: namespaces})
}

// homeNamespaces returns the distinct op namespaces (text before the first ".") in order of appearance.
func homeNamespaces(cs homeapi.ChangeSet) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, c := range cs.Changes {
		ns, _, _ := strings.Cut(c.Op, ".")
		if ns == "" || seen[ns] {
			continue
		}
		seen[ns] = true
		out = append(out, ns)
	}
	return out
}

// isHomeExecTool reports whether an ACP tool name is the fabrik_exec script tool (with any MCP prefix).
func isHomeExecTool(name string) bool {
	return strings.HasSuffix(strings.ToLower(strings.TrimSpace(name)), "fabrik_exec")
}
