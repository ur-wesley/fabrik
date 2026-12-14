// Inline HTML pages published by the chat_render_html tool. The GUI reads them
// back by id so a page survives a reopened, compacted or replayed thread.
package canvasapi

import "github.com/ur-wesley/fabrik/cli/internal/canvasstore"

// ChatHTMLRender is one inline page a chat turn published. Identical JSON shape
// to the store struct so Wails bindings stay stable.
type ChatHTMLRender = canvasstore.ChatHTMLRender

// ReadChatHTMLRender returns one page strictly scoped to its session, so a
// render id can never read another thread's page.
func ReadChatHTMLRender(sessionID, id string) (ChatHTMLRender, error) {
	return canvasstore.GetChatHTMLRender(background(), sessionID, id)
}
