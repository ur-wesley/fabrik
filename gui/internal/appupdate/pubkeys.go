package appupdate

import (
	"crypto/ed25519"
	_ "embed" // go:embed for update-pubkeys.txt
	"encoding/base64"
	"fmt"
	"strings"
)

// embeddedPubkeys lists the ed25519 public keys trusted to sign GUI update
// manifests. The file format is documented in update-pubkeys.txt.
//
//go:embed update-pubkeys.txt
var embeddedPubkeys string

// embeddedKeys returns the keys compiled into the binary. An empty result means
// self-update is unsupported in this build (never a panic).
func embeddedKeys() ([]ed25519.PublicKey, error) {
	return parsePubkeys(embeddedPubkeys)
}

// parsePubkeys reads one base64 raw ed25519 public key per line. Blank lines and
// lines starting with "#" are skipped. Malformed keys are an error, not ignored,
// so a broken key file can never silently weaken verification.
func parsePubkeys(text string) ([]ed25519.PublicKey, error) {
	var keys []ed25519.PublicKey
	for i, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		b, err := base64.StdEncoding.DecodeString(line)
		if err != nil {
			return nil, fmt.Errorf("pubkeys line %d: invalid base64: %w", i+1, err)
		}
		if len(b) != ed25519.PublicKeySize {
			return nil, fmt.Errorf("pubkeys line %d: want %d raw bytes, got %d", i+1, ed25519.PublicKeySize, len(b))
		}
		keys = append(keys, ed25519.PublicKey(b))
	}
	return keys, nil
}
