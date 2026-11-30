package canvasapi

import "github.com/ur-wesley/fabrik/cli/internal/canvasstore"

// GetAllGUIState returns all persisted GUI state entries from canvas.db.
func GetAllGUIState() (map[string]string, error) {
	return canvasstore.GetAllGUIState(background())
}

// GetGUIState returns one GUI state value from canvas.db.
func GetGUIState(key string) (string, bool, error) {
	return canvasstore.GetGUIState(background(), key)
}

// SetGUIStateBatch persists multiple GUI state entries atomically.
func SetGUIStateBatch(entries map[string]string) error {
	return canvasstore.SetGUIStateBatch(background(), entries)
}

// SetGUIState persists one GUI state entry.
func SetGUIState(key, value string) error {
	return canvasstore.SetGUIState(background(), key, value)
}

// DeleteGUIStateKeys removes the listed GUI state entries from canvas.db.
func DeleteGUIStateKeys(keys []string) error {
	return canvasstore.DeleteGUIStateKeys(background(), keys)
}
