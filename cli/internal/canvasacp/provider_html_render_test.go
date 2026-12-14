package canvasacp

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestHTMLRenderIsPersistableKind pins the html_render event kind: it validates
// as an activity event, belongs to the allow-list, and its payload travels as
// html_render:{id,title,height} so the persisted activity feed can hydrate it.
func TestHTMLRenderIsPersistableKind(t *testing.T) {
	ev := PatchEvent{
		Kind:       EventKindHTMLRender,
		HTMLRender: &HTMLRenderRef{ID: "hr_0123456789ab", Title: "Issue counts", Height: 320},
		TS:         7,
	}
	require.NoError(t, ev.Validate())
	assert.True(t, validActivityKind(EventKindHTMLRender))
	assert.Contains(t, patchEventKinds, EventKindHTMLRender)
	assert.Equal(t, StatusInfo, NormalizeStatus(EventKindHTMLRender, ""))

	raw, err := json.Marshal(ev)
	require.NoError(t, err)
	var decoded map[string]any
	require.NoError(t, json.Unmarshal(raw, &decoded))
	payload, ok := decoded["html_render"].(map[string]any)
	require.True(t, ok, "event carries an html_render payload: %s", string(raw))
	assert.Equal(t, "hr_0123456789ab", payload["id"])
	assert.Equal(t, "Issue counts", payload["title"])
	assert.InDelta(t, 320, payload["height"], 0)

	var back PatchEvent
	require.NoError(t, json.Unmarshal(raw, &back))
	require.NotNil(t, back.HTMLRender)
	assert.Equal(t, ev.HTMLRender, back.HTMLRender)

	// A render event carries no reply, op or payload.
	require.NoError(t, PatchEvent{Kind: EventKindHTMLRender}.Validate())
}
