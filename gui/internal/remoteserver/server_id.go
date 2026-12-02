package remoteserver

import (
	"os"
	"path/filepath"
	"strings"
)

// ReadServerID returns the server ID stored in dir, or "" when there is none. It never creates one.
func ReadServerID(dir string) string {
	raw, err := os.ReadFile(filepath.Join(dir, serverIDFileName))
	if err != nil {
		return ""
	}
	if id := strings.TrimSpace(string(raw)); isServerID(id) {
		return id
	}
	return ""
}
