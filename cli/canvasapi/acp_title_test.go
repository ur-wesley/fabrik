package canvasapi

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/ur-wesley/fabrik/cli/internal/canvasstore"
)

func TestDeriveChatTitle(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "empty",
			in:   "   \n\t  ",
			want: "",
		},
		{
			name: "simple prompt",
			in:   "Investigate why auth tokens expire early",
			want: "Investigate why auth tokens expire early",
		},
		{
			name: "multiline markdown prompt",
			in:   "# Fix login bug\n\n- Check cookie expiry\n- Verify refresh flow",
			want: "Fix login bug Check cookie expiry Verify refresh…",
		},
		{
			name: "strips leading mention when body follows",
			in:   "@planner Break down the chat relayout into tasks",
			want: "Break down the chat relayout into tasks",
		},
		{
			name: "keeps mention if nothing else",
			in:   "@planner",
			want: "@planner",
		},
		{
			name: "truncates long prompt at word boundary",
			in: "Refactor the entire authentication middleware to support OAuth2 PKCE" +
				" and refresh token rotation across all services",
			want: "Refactor the entire authentication middleware to…",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := deriveChatTitle(tc.in)
			if got != tc.want {
				t.Fatalf("deriveChatTitle(%q) = %q, want %q", tc.in, got, tc.want)
			}
			if utf8.RuneCountInString(got) > maxDerivedChatTitleRunes+1 {
				t.Fatalf("title too long: %d runes (%q)", utf8.RuneCountInString(got), got)
			}
		})
	}
}

func TestSanitizeTitle(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{name: "empty", in: "   \n ", want: ""},
		{name: "plain", in: "Auth Token Refresh Flow", want: "Auth Token Refresh Flow"},
		{name: "trims quotes", in: `"Auth Token Refresh Flow"`, want: "Auth Token Refresh Flow"},
		{name: "trims single quotes", in: `'Fix Login Bug'`, want: "Fix Login Bug"},
		{name: "trims backticks", in: "`Fix Login Bug`", want: "Fix Login Bug"},
		{name: "trims trailing period", in: "Fix Login Bug.", want: "Fix Login Bug"},
		{name: "first line only", in: "Fix Login Bug\nSecond line here", want: "Fix Login Bug"},
		{name: "collapses whitespace", in: "  Fix   Login    Bug  ", want: "Fix Login Bug"},
		{
			name: "caps long title",
			in:   "Refactor The Entire Authentication Middleware To Support OAuth2 PKCE And Refresh Token Rotation",
			want: "Refactor The Entire Authentication Middleware To",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := sanitizeTitle(tc.in)
			if got != tc.want {
				t.Fatalf("sanitizeTitle(%q) = %q, want %q", tc.in, got, tc.want)
			}
			if utf8.RuneCountInString(got) > maxAutoChatTitleRunes {
				t.Fatalf("title too long: %d runes (%q)", utf8.RuneCountInString(got), got)
			}
		})
	}
}

func TestTitlePromptFor(t *testing.T) {
	p := titlePromptFor("Fix login bug")
	for _, want := range []string{"3-6 words", "Title Case", "max 50", "single line", "Fix login bug"} {
		if !strings.Contains(p, want) {
			t.Fatalf("title prompt missing %q in %q", want, p)
		}
	}
	if strings.Contains(titlePromptFor("hi"), "Reply with only the title") == false {
		t.Fatal("expected reply-only instruction")
	}
}

func TestResolveTitleModel(t *testing.T) {
	cfg := canvasstore.DefaultCanvasConfig()
	// Default: enabled, empty title_model -> session model wins.
	if got, ok := resolveTitleModel(cfg, "opencode", "fake-default"); !ok || got != "fake-default" {
		t.Fatalf("expected session model, got %q ok=%v", got, ok)
	}
	// Explicit title_model wins when enabled.
	cfg.ACP.Providers["opencode"] = func() canvasstore.ACPProviderConfig {
		pc := cfg.ACP.Providers["opencode"]
		pc.TitleEnabled = true
		pc.TitleModel = "fake-reasoner"
		return pc
	}()
	if got, ok := resolveTitleModel(cfg, "opencode", "fake-default"); !ok || got != "fake-reasoner" {
		t.Fatalf("expected explicit title model, got %q ok=%v", got, ok)
	}
	// Disabled titles resolve to off.
	cfg.ACP.Providers["opencode"] = func() canvasstore.ACPProviderConfig {
		pc := cfg.ACP.Providers["opencode"]
		pc.TitleEnabled = false
		return pc
	}()
	if _, ok := resolveTitleModel(cfg, "opencode", "fake-default"); ok {
		t.Fatal("expected disabled titles to resolve off")
	}
	// Explicit but disabled model falls back to session model.
	cfg2 := canvasstore.DefaultCanvasConfig()
	pc := cfg2.ACP.Providers["opencode"]
	pc.TitleEnabled = true
	pc.TitleModel = "nope-missing"
	pc.ModelAccess = "allowlist"
	pc.EnabledModels = []string{"fake-default"}
	cfg2.ACP.Providers["opencode"] = pc
	if got, ok := resolveTitleModel(cfg2, "opencode", "fake-default"); !ok || got != "fake-default" {
		t.Fatalf("expected fallback to session model, got %q ok=%v", got, ok)
	}
}
