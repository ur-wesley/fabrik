package homeapi

import (
	"context"
	"encoding/json"

	"github.com/ur-wesley/fabrik/cli/internal/version"
	"github.com/ur-wesley/fabrik/cli/quickreach"
)

func registerSystem(r *Registry) {
	r.Register(Op{
		Namespace: "system", Name: "info", Signature: "info(): {version: string; home_dir: string; quick_reach_db: string}",
		Doc: "Fabrik version and local store locations", Risk: RiskRead,
		Run: func(ctx context.Context, args json.RawMessage) (any, *OpCall, error) {
			home, err := HomeDir()
			if err != nil {
				return nil, nil, err
			}
			qrDB, err := quickreach.DefaultDBPath()
			if err != nil {
				return nil, nil, err
			}
			return map[string]any{
				"version":        version.Get(),
				"home_dir":       home,
				"quick_reach_db": qrDB,
			}, nil, nil
		},
	})
}
