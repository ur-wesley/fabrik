package canvasacp

import "strings"

// AdapterOptions overrides binary path, args, and env for a CLI ACP backend.
type AdapterOptions struct {
	Env               map[string]string
	ThinkingEnabled   *bool
	Binary            string
	ThinkingLevel     string
	ExtraArgs         []string
	TimeoutSeconds    int
	AutoCompactWindow int
}

// ResolveThinking decides whether thinking events/flags are enabled and which
// level applies. Session level overrides opts when non-empty; "off" disables
// cleanly. When the session is empty (inherit), opts.ThinkingEnabled == false
// yields (false, "off") even if opts.ThinkingLevel says otherwise.
func ResolveThinking(sessionLevel string, opts AdapterOptions) (enabled bool, level string) {
	if s := canonicalThinkingLevel(sessionLevel); s != "" {
		if s == "off" {
			return false, "off"
		}
		return true, s
	}
	if opts.ThinkingEnabled != nil && !*opts.ThinkingEnabled {
		return false, "off"
	}
	if s := canonicalThinkingLevel(opts.ThinkingLevel); s != "" {
		if s == "off" {
			return false, "off"
		}
		return true, s
	}
	return true, "auto"
}

func canonicalThinkingLevel(s string) string {
	k := strings.ToLower(strings.TrimSpace(s))
	switch k {
	case "":
		return ""
	case "auto", "default":
		return "auto"
	case "off", "none", "disabled":
		return "off"
	case "minimal", "low", "medium", "high", "max":
		return k
	case "xhigh", "extra-high", "extra_high", "extra high":
		return "xhigh"
	default:
		return ""
	}
}

func (o AdapterOptions) binaryName(defaultName string) string {
	if s := o.Binary; s != "" {
		return s
	}
	return defaultName
}

func (o AdapterOptions) envSlice() []string {
	if len(o.Env) == 0 {
		return nil
	}
	out := make([]string, 0, len(o.Env))
	for k, v := range o.Env {
		out = append(out, k+"="+v)
	}
	return out
}
