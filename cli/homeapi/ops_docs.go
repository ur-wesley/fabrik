package homeapi

import (
	"context"
	"encoding/json"

	"github.com/ur-wesley/fabrik/cli/internal/tmpl"
)

// docDirs are the embedded template folders exposed by docs.list.
//
//nolint:gochecknoglobals // static allow-list, intentionally package-level and read-only.
var docDirs = []string{"hub", "fabrik", "agents", "skills"}

func registerDocs(r *Registry) {
	r.Register(Op{
		Namespace: "docs", Name: "list", Signature: "list(): string[]",
		Doc: "list built-in Fabrik docs and templates by path", Risk: RiskRead,
		Run: func(ctx context.Context, args json.RawMessage) (any, *OpCall, error) {
			out := []string{}
			for _, dir := range docDirs {
				out = append(out, tmpl.List(dir)...)
			}
			return out, nil, nil
		},
	})
	r.Register(Op{
		Namespace: "docs", Name: "read", Signature: "read(path: string): string",
		Doc: "read one built-in doc; path comes from docs.list", Risk: RiskRead,
		Run: func(ctx context.Context, args json.RawMessage) (any, *OpCall, error) {
			var path string
			if err := decodeArgs(args, &path); err != nil {
				return nil, nil, err
			}
			text, err := tmpl.Read(path)
			if err != nil {
				return nil, nil, err
			}
			return text, nil, nil
		},
	})
}
