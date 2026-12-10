package canvasacp

import (
	"fmt"
	"strings"
)

// accessModeReadOnly mirrors canvasstore.AccessModeReadOnly without importing
// the store.
const accessModeReadOnly = "read-only"

// normalizeExecAccessMode canonicalizes a session access mode for an AccessArgs
// lookup ("ReadOnly", "readonly" and "read-only" are the same mode).
func normalizeExecAccessMode(mode string) string {
	m := strings.ToLower(strings.TrimSpace(mode))
	if m == "readonly" || m == "read_only" {
		return accessModeReadOnly
	}
	return m
}

// execAccessArgs returns the argv an exec turn appends for the session access
// mode. An exec app cannot be told about Fabrik's access policy any other way,
// so a read-only session on an instance without a "read-only" mapping fails
// closed instead of running the app with its full tool set.
func execAccessArgs(cfg ProviderInstanceConfig, mode string) ([]string, error) {
	key := normalizeExecAccessMode(mode)
	for k, args := range cfg.AccessArgs {
		if normalizeExecAccessMode(k) == key {
			return append([]string(nil), args...), nil
		}
	}
	if key == accessModeReadOnly {
		return nil, fmt.Errorf(
			"fabrik: exec instance %q has no access_args for read-only sessions; "+
				"add access_args.read-only (e.g. a flag that limits the app to read tools) "+
				"or run this agent with write access",
			instanceLabel(cfg.ID),
		)
	}
	return nil, nil
}

// CopyAccessArgs deep-copies an AccessArgs map (nil stays nil).
func CopyAccessArgs(in map[string][]string) map[string][]string {
	if in == nil {
		return nil
	}
	out := make(map[string][]string, len(in))
	for k, v := range in {
		out[k] = append([]string(nil), v...)
	}
	return out
}
