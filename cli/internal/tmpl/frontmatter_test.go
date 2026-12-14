package tmpl

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// blockIndicators are YAML block scalar markers that must never leak out as a
// description value.
var blockIndicators = []string{">", ">-", ">+", "|", "|-", "|+"}

func isBlockIndicator(s string) bool {
	for _, ind := range blockIndicators {
		if s == ind {
			return true
		}
	}
	return false
}

func TestParseFrontmatter(t *testing.T) {
	cases := []struct {
		name     string
		body     string
		wantName string
		wantDesc string
		wantRest string
	}{
		{
			name:     "lf single line",
			body:     "---\nname: tdd\ndescription: Red green refactor.\n---\n\n# TDD\n",
			wantName: "tdd",
			wantDesc: "Red green refactor.",
			wantRest: "\n# TDD\n",
		},
		{
			name:     "crlf single line",
			body:     "---\r\nname: tdd\r\ndescription: Red green refactor.\r\n---\r\nBody",
			wantName: "tdd",
			wantDesc: "Red green refactor.",
			wantRest: "Body",
		},
		{
			name:     "standalone cr",
			body:     "---\rname: lone\rdescription: Lone CR\r---\rBody",
			wantName: "lone",
			wantDesc: "Lone CR",
			wantRest: "Body",
		},
		{
			name:     "quoted values",
			body:     "---\nname: 'quoted-name'\ndescription: \"Quoted description\"\n---\n",
			wantName: "quoted-name",
			wantDesc: "Quoted description",
		},
		{
			name:     "case insensitive keys",
			body:     "---\nName: mixed\nDESCRIPTION: upper\n---\n",
			wantName: "mixed",
			wantDesc: "upper",
		},
		{
			name:     "folded block",
			body:     "---\nname: folded\ndescription: >\n  Long description\n  part two.\n---\nBody",
			wantName: "folded",
			wantDesc: "Long description part two.",
			wantRest: "Body",
		},
		{
			name:     "folded strip block",
			body:     "---\ndescription: >-\n  Stripped\n  block\n---\n",
			wantName: "",
			wantDesc: "Stripped block",
		},
		{
			name:     "folded keep block",
			body:     "---\ndescription: >+\n  Kept\n  block\n---\n",
			wantName: "",
			wantDesc: "Kept block",
		},
		{
			name:     "literal block",
			body:     "---\nname: lit\ndescription: |\n  Line one\n  Line two\n---\n",
			wantName: "lit",
			wantDesc: "Line one\nLine two",
		},
		{
			name:     "literal strip block",
			body:     "---\ndescription: |-\n  Line one\n  Line two\n---\n",
			wantDesc: "Line one\nLine two",
		},
		{
			name:     "literal keep block",
			body:     "---\ndescription: |+\n  Line one\n  Line two\n---\n",
			wantDesc: "Line one\nLine two",
		},
		{
			name: "colons inside block continuation",
			body: "---\nname: cmd\ndescription: >\n  Runs commands.\n" +
				"  USE WHEN: /cmd\n  NOT FOR: other things\n---\nBody",
			wantName: "cmd",
			wantDesc: "Runs commands. USE WHEN: /cmd NOT FOR: other things",
			wantRest: "Body",
		},
		{
			name:     "multi paragraph folded",
			body:     "---\ndescription: >\n  First paragraph.\n\n  Second paragraph.\n---\n",
			wantDesc: "First paragraph. Second paragraph.",
		},
		{
			name:     "multi paragraph literal",
			body:     "---\ndescription: |\n  First paragraph.\n\n  Second paragraph.\n---\n",
			wantDesc: "First paragraph.\n\nSecond paragraph.",
		},
		{
			name:     "block then key",
			body:     "---\ndescription: >\n  Folded text\nname: after\n---\n",
			wantName: "after",
			wantDesc: "Folded text",
		},
		{
			name:     "block indicator without content",
			body:     "---\nname: empty\ndescription: >\n---\nBody",
			wantName: "empty",
			wantDesc: "",
			wantRest: "Body",
		},
		{
			name:     "missing closing delimiter",
			body:     "---\nname: open\ndescription: unterminated\n",
			wantName: "",
			wantDesc: "",
			wantRest: "---\nname: open\ndescription: unterminated\n",
		},
		{
			name:     "no frontmatter",
			body:     "# Title\n\nBody text.\n",
			wantName: "",
			wantDesc: "",
			wantRest: "# Title\n\nBody text.\n",
		},
		{
			name:     "empty body",
			body:     "",
			wantName: "",
			wantDesc: "",
			wantRest: "",
		},
		{
			name:     "empty frontmatter",
			body:     "---\n---\nBody",
			wantName: "",
			wantDesc: "",
			wantRest: "Body",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			name, desc, rest := ParseFrontmatter(tc.body, "fallback")
			assert.Equal(t, tc.wantName, name)
			assert.Equal(t, tc.wantDesc, desc)
			assert.Equal(t, tc.wantRest, rest)
			assert.False(t, isBlockIndicator(desc), "desc must not be a block indicator")
		})
	}
}

func TestSkillNames(t *testing.T) {
	names := SkillNames()
	require.NotEmpty(t, names)
	for _, n := range names {
		assert.NotEmpty(t, n)
		assert.False(t, strings.HasSuffix(n, ".md"), "name %q must be an extensionless stem", n)
	}
	assert.Contains(t, names, "tdd")
}

func TestEmbeddedSkillsHaveFullDescriptions(t *testing.T) {
	for _, stem := range SkillNames() {
		_, desc, _ := ParseFrontmatter(MustRead("skills/"+stem+".md"), stem)
		assert.NotEmpty(t, desc, "skill %s has no description", stem)
		assert.False(t, isBlockIndicator(desc), "skill %s description is a block indicator", stem)
	}
}

func FuzzParseFrontmatter(f *testing.F) {
	for _, seed := range []string{
		"---\nname: tdd\ndescription: Red green refactor.\n---\n\n# TDD\n",
		"---\r\nname: tdd\r\ndescription: Red green refactor.\r\n---\r\nBody",
		"---\nname: 'q'\ndescription: \"quoted\"\n---\n",
		"---\nname: folded\ndescription: >\n  Long description\n  part two.\n---\nBody",
		"---\ndescription: >-\n  Stripped\n  block\n---\n",
		"---\ndescription: >+\n  Kept\n  block\n---\n",
		"---\ndescription: |\n  Line one\n  Line two\n---\n",
		"---\ndescription: |-\n  Line one\n  Line two\n---\n",
		"---\ndescription: |+\n  Line one\n  Line two\n---\n",
		"---\nname: cmd\ndescription: >\n  USE WHEN: /foo\n  NOT FOR: bar\n---\nBody",
		"---\ndescription: >\n  First paragraph.\n\n  Second paragraph.\n---\n",
		"---\nname: open\ndescription: unterminated\n",
		"# No frontmatter\n\nBody text.\n",
		"",
		"---\n---\n",
		"---\n",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, body string) {
		name, desc, rest := ParseFrontmatter(body, "fallback")
		assert.False(t, isBlockIndicator(desc), "desc %q is a block indicator for body %q", desc, body)
		assert.False(t, isBlockIndicator(name), "name %q is a block indicator", name)
		norm := strings.ReplaceAll(strings.ReplaceAll(body, "\r\n", "\n"), "\r", "\n")
		if !strings.HasPrefix(norm, "---\n") {
			assert.Equal(t, "", name)
			assert.Equal(t, "", desc)
			assert.Equal(t, body, rest)
		}
	})
}
