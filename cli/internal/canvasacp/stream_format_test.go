package canvasacp

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestRenderHTMLInputSummaryIsTitle(t *testing.T) {
	summary := inputSummaryForDetail(mustInputMap(t,
		`{"title":"X","html":"<style>body{color:red}</style>","height":300}`))
	assert.Equal(t, "X", summary)
}

func TestRenderHTMLInputSummaryWithoutTitle(t *testing.T) {
	summary := inputSummaryForDetail(mustInputMap(t,
		`{"html":"<style>body{color:red}</style>","height":300}`))
	assert.NotContains(t, summary, "<style>")
	assert.NotEmpty(t, summary)
}
