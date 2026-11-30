package homeapi

import (
	"encoding/json"
	"fmt"
)

// registerBuiltins adds the production operations, one namespace per file.
func registerBuiltins(r *Registry) {
	registerDocs(r)
	registerSystem(r)
	registerProjects(r)
	registerQuickReach(r)
	registerSettings(r)
	registerIssues(r)
	registerMemory(r)
}

// decodeArgs unmarshals an op's JSON arguments into v. Missing or null
// arguments leave v untouched.
func decodeArgs(args json.RawMessage, v any) error {
	if len(args) == 0 || string(args) == "null" {
		return nil
	}
	if err := json.Unmarshal(args, v); err != nil {
		return fmt.Errorf("invalid arguments: %w", err)
	}
	return nil
}
