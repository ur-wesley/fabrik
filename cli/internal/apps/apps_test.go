package apps

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAllApps(t *testing.T) {
	assert.Contains(t, All, Cursor)
	assert.Contains(t, All, Pi)
	assert.Contains(t, All, Antigravity)
	assert.Contains(t, All, Gemini)
	assert.Contains(t, All, OpenCode)
	assert.Contains(t, All, DeepSeek)
	assert.Len(t, All, 6)
	assert.Equal(t, []string{Cursor, Pi, Antigravity, Gemini, OpenCode, DeepSeek}, All)
}

func TestNormalizeEmptyGivesAll(t *testing.T) {
	res, err := Normalize(nil)
	require.NoError(t, err)
	assert.Equal(t, All, res)

	res2, err := Normalize([]string{})
	require.NoError(t, err)
	assert.Equal(t, All, res2)
}

func TestNormalizeValid(t *testing.T) {
	res, err := Normalize([]string{"cursor", "pi"})
	require.NoError(t, err)
	assert.Equal(t, []string{"cursor", "pi"}, res)

	// Comma separated
	res2, err := Normalize([]string{"cursor,antigravity", "opencode"})
	require.NoError(t, err)
	assert.Equal(t, []string{"cursor", "antigravity", "opencode"}, res2)

	// With spaces & casing
	res3, err := Normalize([]string{"  Cursor , Pi  "})
	require.NoError(t, err)
	assert.Equal(t, []string{"cursor", "pi"}, res3)

	// gemini normalizes
	resGemini, err := Normalize([]string{"gemini"})
	require.NoError(t, err)
	assert.Equal(t, []string{"gemini"}, resGemini)

	// "all" keyword
	res4, err := Normalize([]string{"all"})
	require.NoError(t, err)
	assert.Equal(t, All, res4)

	// deepseek normalizes
	resDeepSeek, err := Normalize([]string{"deepseek"})
	require.NoError(t, err)
	assert.Equal(t, []string{"deepseek"}, resDeepSeek)
}

func TestNormalizeInvalid(t *testing.T) {
	_, err := Normalize([]string{"cursor", "unknown_app"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unknown app: unknown_app")
}

func TestContains(t *testing.T) {
	list := []string{"cursor", "antigravity"}
	assert.True(t, Contains(list, "cursor"))
	assert.True(t, Contains(list, "antigravity"))
	assert.True(t, Contains(list, "Antigravity"))
	assert.False(t, Contains(list, "pi"))
	assert.False(t, Contains(list, "opencode"))
}

func TestFormatList(t *testing.T) {
	assert.Equal(t, "Cursor, Antigravity", FormatList([]string{"cursor", "antigravity"}))
	assert.Equal(t, "Gemini", DisplayName("gemini"))
	assert.Equal(t, "DeepSeek Harness", DisplayName("deepseek"))
	assert.True(t, IsValid("gemini"))
	assert.True(t, IsValid("deepseek"))
}
