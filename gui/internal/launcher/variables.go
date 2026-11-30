package launcher

import (
	"os"
	"strings"
)

// ResolveVariables merges built-in, global, stack/scope, and override variables.
// Precedence: overrides > scopeVars > globalVars > builtIns (HOME, TEMP, REPO_PATH).
func ResolveVariables(
	globalVars []VariableEntry,
	scopeVars []VariableEntry,
	overrides map[string]string,
	repoPath string,
) (map[string]string, []string) {
	vars := make(map[string]string)
	var secrets []string
	seenSecrets := make(map[string]struct{})

	if home, err := os.UserHomeDir(); err == nil && home != "" {
		vars["HOME"] = home
	}
	if tmp := os.TempDir(); tmp != "" {
		vars["TEMP"] = tmp
		vars["TMP"] = tmp
	}
	if trimmedRepo := strings.TrimSpace(repoPath); trimmedRepo != "" {
		vars["REPO_PATH"] = trimmedRepo
	}

	applyEntries := func(entries []VariableEntry) {
		for _, entry := range entries {
			if !entry.Enabled {
				continue
			}
			key := strings.TrimSpace(entry.Key)
			if key == "" {
				continue
			}
			vars[key] = entry.Value
			if entry.IsSecret && entry.Value != "" {
				if _, ok := seenSecrets[entry.Value]; !ok {
					seenSecrets[entry.Value] = struct{}{}
					secrets = append(secrets, entry.Value)
				}
			}
		}
	}

	applyEntries(globalVars)
	applyEntries(scopeVars)

	for k, v := range overrides {
		if trimmed := strings.TrimSpace(k); trimmed != "" {
			vars[trimmed] = v
		}
	}
	return vars, secrets
}

// SubstituteVariables replaces ${VAR} placeholders using vars.
func SubstituteVariables(input string, vars map[string]string) string {
	if input == "" || len(vars) == 0 {
		return input
	}
	out := input
	for k, v := range vars {
		if k == "" {
			continue
		}
		out = strings.ReplaceAll(out, "${"+k+"}", v)
	}
	return out
}

// SubstituteArgs applies SubstituteVariables to every argument.
func SubstituteArgs(args []string, vars map[string]string) []string {
	if len(args) == 0 {
		return nil
	}
	out := make([]string, len(args))
	for i, arg := range args {
		out[i] = SubstituteVariables(arg, vars)
	}
	return out
}

// RedactSecrets masks known secret values in log lines and diagnostic output.
func RedactSecrets(text string, secretValues []string) string {
	if text == "" || len(secretValues) == 0 {
		return text
	}
	out := text
	for _, secret := range secretValues {
		if secret == "" {
			continue
		}
		out = strings.ReplaceAll(out, secret, "***")
	}
	return out
}
