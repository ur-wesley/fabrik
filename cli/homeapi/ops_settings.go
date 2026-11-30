package homeapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

type setArgs struct {
	Value any    `json:"value"`
	Path  string `json:"path"`
}

func registerSettings(r *Registry) {
	r.Register(Op{
		Namespace: "settings", Name: "get", Signature: "get(): object",
		Doc: "current canvas settings; API keys are masked", Risk: RiskRead,
		Run: func(ctx context.Context, args json.RawMessage) (any, *OpCall, error) {
			cfg, err := canvasstore.GetCanvasConfig(ctx)
			if err != nil {
				return nil, nil, err
			}
			return maskProviderSecrets(cfg.ToPublic()), nil, nil
		},
	})

	r.Register(Op{
		Namespace: "settings", Name: "set",
		Signature: "set(args: {path: string; value: unknown}): void",
		Doc:       "set one settings value by dotted path, e.g. acp.default_provider (staged; secrets refused)",
		Risk:      RiskChange,
		Validate:  validateSetArgs,
		Summarize: func(raw json.RawMessage) string {
			var a setArgs
			if decodeArgs(raw, &a) != nil {
				return "Settings › set"
			}
			v, err := json.Marshal(a.Value)
			if err != nil {
				return fmt.Sprintf("Settings › %s", a.Path)
			}
			return fmt.Sprintf("Settings › %s = %s", strings.TrimSpace(a.Path), v)
		},
		Run: func(ctx context.Context, args json.RawMessage) (any, *OpCall, error) {
			var a setArgs
			if err := decodeArgs(args, &a); err != nil {
				return nil, nil, err
			}
			if err := validateSetArgs(args); err != nil {
				return nil, nil, err
			}
			path := strings.TrimSpace(a.Path)
			segments := strings.Split(path, ".")

			cfg, err := canvasstore.GetCanvasConfig(ctx)
			if err != nil {
				return nil, nil, err
			}
			tree, err := toTree(cfg)
			if err != nil {
				return nil, nil, err
			}
			if serr := setTreePath(tree, segments, a.Value); serr != nil {
				return nil, nil, serr
			}
			var next canvasstore.CanvasConfig
			if serr := fromTree(tree, &next); serr != nil {
				return nil, nil, serr
			}
			// Unknown leaf keys are silently dropped by the typed config, so
			// confirm the value survived the round trip.
			check, err := toTree(next)
			if err != nil {
				return nil, nil, err
			}
			if !treePathExists(check, segments) {
				return nil, nil, fmt.Errorf("unknown settings path %q", path)
			}
			if _, err := canvasstore.SaveCanvasConfig(ctx, canvasstore.SaveCanvasConfigInput{Config: next}); err != nil {
				return nil, nil, err
			}
			return map[string]any{"path": path, "value": a.Value}, nil, nil
		},
	})
}

//nolint:gosec // G101: display placeholder for masked secrets, not a credential.
const secretMask = "••••"

// maskProviderSecrets hides values that may hold credentials in a public
// config: every provider env value (keys are kept) and any extra arg that
// mentions a key, token or secret. It works on a copy of the provider map.
func maskProviderSecrets(pub canvasstore.CanvasConfigPublic) canvasstore.CanvasConfigPublic {
	if pub.Decision.Models != nil {
		models := make(map[string]canvasstore.DecisionModelConfigPublic, len(pub.Decision.Models))
		for id, m := range pub.Decision.Models {
			m.APIKeyPreview = ""
			models[id] = m
		}
		pub.Decision.Models = models
	}
	if pub.ACP.Providers == nil {
		return pub
	}
	providers := make(map[string]canvasstore.ACPProviderConfig, len(pub.ACP.Providers))
	for id, p := range pub.ACP.Providers {
		if p.Env != nil {
			env := make(map[string]string, len(p.Env))
			for k := range p.Env {
				env[k] = secretMask
			}
			p.Env = env
		}
		if p.ExtraArgs != nil {
			p.ExtraArgs = maskExtraArgs(p.ExtraArgs)
		}
		providers[id] = p
	}
	pub.ACP.Providers = providers
	return pub
}

// maskExtraArgs hides every arg that mentions a secret word. A secret-looking
// flag given without "=" (for example --api-key sk-...) also hides the arg
// that follows it, because that arg is the value.
func maskExtraArgs(in []string) []string {
	out := make([]string, 0, len(in))
	for i := 0; i < len(in); i++ {
		a := in[i]
		if !mentionsSecretWord(a) {
			out = append(out, a)
			continue
		}
		out = append(out, secretMask)
		if strings.HasPrefix(a, "-") && !strings.Contains(a, "=") && i+1 < len(in) {
			i++
			out = append(out, secretMask)
		}
	}
	return out
}

func mentionsSecretWord(s string) bool {
	l := strings.ToLower(s)
	return strings.Contains(l, "key") || strings.Contains(l, "token") || strings.Contains(l, "secret")
}

// validateSetArgs rejects empty paths, empty segments, and any path or value
// key that names a secret (api_key, secret, token).
func validateSetArgs(raw json.RawMessage) error {
	var a setArgs
	if err := decodeArgs(raw, &a); err != nil {
		return err
	}
	path := strings.TrimSpace(a.Path)
	if path == "" {
		return errors.New("settings path is required")
	}
	segments := strings.Split(path, ".")
	for _, seg := range segments {
		if strings.TrimSpace(seg) == "" {
			return fmt.Errorf("settings path %q has an empty segment", path)
		}
		if isSecretKey(seg) {
			return fmt.Errorf("settings path %q names a secret; change it in the settings screen", path)
		}
	}
	if _, isObject := a.Value.(map[string]any); isObject && refusesObjectReplace(segments) {
		return errors.New("set individual keys (e.g. acp.providers.<id>.env.<KEY>) instead of replacing the whole object")
	}
	if err := checkNoSecretKeys(a.Value); err != nil {
		return err
	}
	return checkNoMaskedValue(a.Value)
}

// refusesObjectReplace reports paths whose whole object must not be replaced
// in one set: provider maps, provider env maps and provider extra args.
func refusesObjectReplace(segments []string) bool {
	last := segments[len(segments)-1]
	if last == "env" || last == "extra_args" {
		return true
	}
	return len(segments) <= 3 && segments[0] == "acp" && len(segments) >= 2 && segments[1] == "providers"
}

var errMaskedValue = errors.New(
	"value contains a masked placeholder from settings.get; set the real value or leave it out",
)

// checkNoMaskedValue refuses any string, at any depth, that holds the mask
// returned by settings.get, so a read-modify-write cannot store "••••".
func checkNoMaskedValue(v any) error {
	switch t := v.(type) {
	case string:
		if strings.Contains(t, secretMask) {
			return errMaskedValue
		}
	case map[string]any:
		for _, child := range t {
			if err := checkNoMaskedValue(child); err != nil {
				return err
			}
		}
	case []any:
		for _, child := range t {
			if err := checkNoMaskedValue(child); err != nil {
				return err
			}
		}
	}
	return nil
}

func isSecretKey(key string) bool {
	k := strings.ToLower(key)
	return strings.Contains(k, "api_key") || strings.Contains(k, "secret") || strings.Contains(k, "token")
}

// checkNoSecretKeys walks a JSON value and refuses object keys that name secrets.
func checkNoSecretKeys(v any) error {
	switch t := v.(type) {
	case map[string]any:
		for k, child := range t {
			if isSecretKey(k) {
				return fmt.Errorf("value contains secret key %q; change it in the settings screen", k)
			}
			if err := checkNoSecretKeys(child); err != nil {
				return err
			}
		}
	case []any:
		for _, child := range t {
			if err := checkNoSecretKeys(child); err != nil {
				return err
			}
		}
	}
	return nil
}

// toTree converts v to a generic JSON object tree.
func toTree(v any) (map[string]any, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	var tree map[string]any
	if err := dec.Decode(&tree); err != nil {
		return nil, err
	}
	return tree, nil
}

func fromTree(tree map[string]any, v any) error {
	b, err := json.Marshal(tree)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

// setTreePath sets the leaf at segments. Every parent segment must already
// exist as an object.
func setTreePath(tree map[string]any, segments []string, value any) error {
	cur := tree
	for i, seg := range segments {
		if i == len(segments)-1 {
			cur[seg] = value
			return nil
		}
		next, ok := cur[seg]
		if !ok {
			return fmt.Errorf("unknown settings path %q", strings.Join(segments, "."))
		}
		child, ok := next.(map[string]any)
		if !ok {
			return fmt.Errorf("settings path %q: %q is not an object", strings.Join(segments, "."), seg)
		}
		cur = child
	}
	return nil
}

func treePathExists(tree map[string]any, segments []string) bool {
	cur := tree
	for i, seg := range segments {
		v, ok := cur[seg]
		if !ok {
			return false
		}
		if i == len(segments)-1 {
			return true
		}
		child, ok := v.(map[string]any)
		if !ok {
			return false
		}
		cur = child
	}
	return false
}
