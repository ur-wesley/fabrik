package canvasapi

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

type openCodeProviderPolicy struct {
	disabled map[string]bool
	enabled  map[string]bool
}

func (p openCodeProviderPolicy) isAllowed(ids ...string) bool {
	if len(ids) == 0 {
		return false
	}
	for _, id := range ids {
		k := strings.ToLower(strings.TrimSpace(id))
		if k != "" && p.disabled[k] {
			return false
		}
	}
	if len(p.enabled) > 0 {
		for _, id := range ids {
			k := strings.ToLower(strings.TrimSpace(id))
			if k != "" && p.enabled[k] {
				return true
			}
		}
		return false
	}
	return true
}

func opencodeConfigFilePaths() []string {
	if p := strings.TrimSpace(os.Getenv("FABRIK_OPENCODE_CONFIG_FILE")); p != "" {
		return []string{p}
	}
	var dirs []string
	if home, err := os.UserHomeDir(); err == nil && strings.TrimSpace(home) != "" {
		dirs = append(dirs, filepath.Join(home, ".config", "opencode"))
	}
	if xdg := strings.TrimSpace(os.Getenv("XDG_CONFIG_HOME")); xdg != "" {
		dirs = append(dirs, filepath.Join(xdg, "opencode"))
	}
	if runtime.GOOS == "windows" {
		if appData := strings.TrimSpace(os.Getenv("APPDATA")); appData != "" {
			dirs = append(dirs, filepath.Join(appData, "opencode"))
		}
	}

	var paths []string
	seen := map[string]bool{}
	add := func(p string) {
		p = strings.TrimSpace(p)
		if p == "" {
			return
		}
		clean := filepath.Clean(p)
		key := clean
		if runtime.GOOS == "windows" {
			key = strings.ToLower(clean)
		}
		if seen[key] {
			return
		}
		seen[key] = true
		paths = append(paths, clean)
	}
	for _, d := range dirs {
		add(filepath.Join(d, "opencode.json"))
		add(filepath.Join(d, "opencode.jsonc"))
	}
	if envCfg := strings.TrimSpace(os.Getenv("OPENCODE_CONFIG")); envCfg != "" {
		add(envCfg)
	}
	return paths
}

func stripJSONC(src []byte) []byte {
	return stripTrailingCommas(stripJSONComments(src))
}

// stripJSONComments removes // and /* */ comments outside string literals.
func stripJSONComments(src []byte) []byte {
	var noComments bytes.Buffer
	noComments.Grow(len(src))
	inStr := false
	escaped := false
	for i := 0; i < len(src); i++ {
		b := src[i]
		if inStr {
			noComments.WriteByte(b)
			if escaped {
				escaped = false
			} else if b == '\\' {
				escaped = true
			} else if b == '"' {
				inStr = false
			}
			continue
		}
		if b == '"' {
			inStr = true
			noComments.WriteByte(b)
			continue
		}
		if b == '/' && i+1 < len(src) {
			if src[i+1] == '/' {
				i += 2
				for i < len(src) && src[i] != '\n' {
					i++
				}
				if i < len(src) && src[i] == '\n' {
					noComments.WriteByte('\n')
				}
				continue
			}
			if src[i+1] == '*' {
				i += 2
				for i+1 < len(src) && (src[i] != '*' || src[i+1] != '/') {
					i++
				}
				i++
				continue
			}
		}
		noComments.WriteByte(b)
	}
	return noComments.Bytes()
}

// stripTrailingCommas removes commas directly before } or ] outside strings.
func stripTrailingCommas(cleaned []byte) []byte {
	var out bytes.Buffer
	out.Grow(len(cleaned))
	inStr := false
	escaped := false
	for i := 0; i < len(cleaned); i++ {
		b := cleaned[i]
		if inStr {
			out.WriteByte(b)
			if escaped {
				escaped = false
			} else if b == '\\' {
				escaped = true
			} else if b == '"' {
				inStr = false
			}
			continue
		}
		if b == '"' {
			inStr = true
			out.WriteByte(b)
			continue
		}
		if b == ',' {
			j := i + 1
			for j < len(cleaned) && (cleaned[j] == ' ' || cleaned[j] == '\t' || cleaned[j] == '\r' || cleaned[j] == '\n') {
				j++
			}
			if j < len(cleaned) && (cleaned[j] == '}' || cleaned[j] == ']') {
				continue
			}
		}
		out.WriteByte(b)
	}
	return out.Bytes()
}

func stringSetFromSlice(items []string) map[string]bool {
	out := map[string]bool{}
	for _, item := range items {
		k := strings.ToLower(strings.TrimSpace(item))
		if k != "" {
			out[k] = true
		}
	}
	return out
}

func readOpenCodeProviderPolicy() openCodeProviderPolicy {
	policy := openCodeProviderPolicy{}
	for _, p := range opencodeConfigFilePaths() {
		//nolint:gosec // G304: path comes from our own config dir listing, not user input.
		raw, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		var cfg struct {
			DisabledProviders *[]string `json:"disabled_providers"`
			EnabledProviders  *[]string `json:"enabled_providers"`
		}
		if err := json.Unmarshal(stripJSONC(raw), &cfg); err != nil {
			continue
		}
		if cfg.DisabledProviders != nil {
			policy.disabled = stringSetFromSlice(*cfg.DisabledProviders)
		}
		if cfg.EnabledProviders != nil {
			policy.enabled = stringSetFromSlice(*cfg.EnabledProviders)
		}
	}
	return policy
}
