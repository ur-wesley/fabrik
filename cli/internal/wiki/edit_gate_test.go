package wiki

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// seqSynth returns scripted answers in order (the last repeats) and records requests.
type seqSynth struct {
	scriptedOutlineSynth
	answers []string
	reqs    []PageSynthesisRequest
}

func (s *seqSynth) SynthesizePage(_ context.Context, req PageSynthesisRequest) (string, error) {
	s.reqs = append(s.reqs, req)
	i := len(s.reqs) - 1
	if i >= len(s.answers) {
		i = len(s.answers) - 1
	}
	return s.answers[i], nil
}

func editTestPage(word string) string {
	var b strings.Builder
	b.WriteString("# Title\n\n")
	for i := 0; i < 70; i++ {
		b.WriteString(strings.Repeat(word+" ", 10) + "\n\n")
	}
	b.WriteString("`a.go:1` `a.go:2` `a.go:3`\n")
	return b.String()
}

func TestPreservedLineRatio(t *testing.T) {
	assert.Equal(t, 1.0, preservedLineRatio("a\nb\n\nc", "c\nb\na"))
	assert.Equal(t, 0.0, preservedLineRatio("a\nb", "x\ny"))
	assert.Equal(t, 0.5, preservedLineRatio("a\nb\nc\nd", "a\nb\nz"))
	assert.Equal(t, 1.0, preservedLineRatio("", "x"))
}

func TestEditGatedPageRejectsRewrite(t *testing.T) {
	root := t.TempDir()
	writeNumberedFile(t, root, "a.go", 5)
	synth := &seqSynth{answers: []string{editTestPage("beta")}}
	req := PageSynthesisRequest{Page: PageSpec{Title: "Title"}, CurrentBody: editTestPage("alpha"),
		Changes: []FileChange{{Path: "a.go", ChangedLines: 3}}}
	var feedback string
	body, reason := editGatedPage(context.Background(), synth, req, root, func(f string) { feedback = f })
	assert.Empty(t, body)
	assert.Contains(t, reason, "rejected after retry")
	assert.Contains(t, feedback, "keep unchanged sections")
	require.Len(t, synth.reqs, 2)
	assert.Contains(t, synth.reqs[1].RetryFeedback, "keep unchanged sections")
}

func TestEditGatedPageLargeChangeSkipsPreservation(t *testing.T) {
	root := t.TempDir()
	writeNumberedFile(t, root, "a.go", 5)
	synth := &seqSynth{answers: []string{editTestPage("beta")}}
	req := PageSynthesisRequest{Page: PageSpec{Title: "Title"}, CurrentBody: editTestPage("alpha"),
		Changes: []FileChange{{Path: "a.go", ChangedLines: 250}}}
	body, reason := editGatedPage(context.Background(), synth, req, root, func(string) {})
	assert.Empty(t, reason)
	assert.NotEmpty(t, body)
	assert.Len(t, synth.reqs, 1)
}

func TestEditGatedPageAcceptsFaithfulEdit(t *testing.T) {
	root := t.TempDir()
	writeNumberedFile(t, root, "a.go", 5)
	old := editTestPage("alpha")
	edited := strings.Replace(old, "# Title\n", "# Title\n\nAn added sentence about the change.\n", 1)
	synth := &seqSynth{answers: []string{"Reading.\n" + edited}}
	req := PageSynthesisRequest{Page: PageSpec{Title: "Title"}, CurrentBody: old,
		Changes: []FileChange{{Path: "a.go", ChangedLines: 3}}}
	body, reason := editGatedPage(context.Background(), synth, req, root, func(string) {})
	assert.Empty(t, reason)
	assert.Contains(t, body, "An added sentence")
	assert.True(t, strings.HasPrefix(body, "# Title"))
}

func TestEditGatedPageLargeChangeBoundary(t *testing.T) {
	for _, tc := range []struct {
		lines  int
		accept bool
	}{{200, false}, {201, true}} {
		root := t.TempDir()
		writeNumberedFile(t, root, "a.go", 5)
		synth := &seqSynth{answers: []string{editTestPage("beta"), editTestPage("beta")}}
		req := PageSynthesisRequest{Page: PageSpec{Title: "Title"}, CurrentBody: editTestPage("alpha"),
			Changes: []FileChange{{Path: "a.go", ChangedLines: tc.lines}}}
		_, reason := editGatedPage(context.Background(), synth, req, root, func(string) {})
		assert.Equal(t, tc.accept, reason == "", "changed lines %d: %s", tc.lines, reason)
	}
}
