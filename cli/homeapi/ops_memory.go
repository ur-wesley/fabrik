package homeapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/memory"
)

type memorySearchArgs struct {
	Query string `json:"query"`
	Limit int    `json:"limit"`
}

type memorySaveArgs struct {
	Title   string `json:"title"`
	Content string `json:"content"`
}

func registerMemory(r *Registry) {
	r.Register(Op{
		Namespace: "memory", Name: "search",
		Signature: "search(args: {query: string; limit?: number}): Observation[]",
		Doc:       "search saved memory observations", Risk: RiskRead,
		Run: func(ctx context.Context, args json.RawMessage) (any, *OpCall, error) {
			var a memorySearchArgs
			if err := decodeArgs(args, &a); err != nil {
				return nil, nil, err
			}
			if strings.TrimSpace(a.Query) == "" {
				return nil, nil, errors.New("query is required")
			}
			obs, err := memory.Search(ctx, memory.SearchOptions{Query: a.Query, Limit: a.Limit})
			if err != nil {
				return nil, nil, err
			}
			if obs == nil {
				obs = []memory.Observation{}
			}
			return obs, nil, nil
		},
	})

	r.Register(Op{
		Namespace: "memory", Name: "save",
		Signature: "save(args: {title: string; content: string}): Observation",
		Doc:       "save a memory observation", Risk: RiskAdditive,
		Validate: func(raw json.RawMessage) error {
			var a memorySaveArgs
			if err := decodeArgs(raw, &a); err != nil {
				return err
			}
			if strings.TrimSpace(a.Title) == "" || strings.TrimSpace(a.Content) == "" {
				return errors.New("title and content are required")
			}
			return nil
		},
		Summarize: func(raw json.RawMessage) string {
			var a memorySaveArgs
			if decodeArgs(raw, &a) != nil {
				return "Memory › save"
			}
			return fmt.Sprintf("Memory › save %q", a.Title)
		},
		Run: func(ctx context.Context, args json.RawMessage) (any, *OpCall, error) {
			var a memorySaveArgs
			if err := decodeArgs(args, &a); err != nil {
				return nil, nil, err
			}
			if strings.TrimSpace(a.Title) == "" || strings.TrimSpace(a.Content) == "" {
				return nil, nil, errors.New("title and content are required")
			}
			o, err := memory.Save(ctx, memory.SaveOptions{Title: a.Title, Body: a.Content})
			if err != nil {
				return nil, nil, err
			}
			undo, err := newOpCall("memory.delete", map[string]string{"id": o.ID})
			if err != nil {
				return nil, nil, err
			}
			return o, undo, nil
		},
	})

	r.Register(Op{
		Namespace: "memory", Name: "delete", Signature: "delete(args: {id: string}): void",
		Doc: "delete a memory observation (staged for review)", Risk: RiskDestructive,
		Summarize: func(raw json.RawMessage) string {
			var a struct {
				ID string `json:"id"`
			}
			if decodeArgs(raw, &a) != nil {
				return "Memory › delete"
			}
			return "Memory › delete " + a.ID
		},
		Run: func(ctx context.Context, args json.RawMessage) (any, *OpCall, error) {
			var a struct {
				ID string `json:"id"`
			}
			if err := decodeArgs(args, &a); err != nil {
				return nil, nil, err
			}
			if strings.TrimSpace(a.ID) == "" {
				return nil, nil, errors.New("id is required")
			}
			return nil, nil, memory.Delete(ctx, a.ID)
		},
	})
}
