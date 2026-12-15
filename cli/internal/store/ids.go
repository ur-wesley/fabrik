package store

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
)

func NewHashID(prefix string) (string, error) {
	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return "", err
	}
	// 64-bit collision-resistant id: 8 random bytes encoded as 16 hex chars.
	sum := sha256.Sum256(nonce[:])
	return prefix + hex.EncodeToString(sum[:8]), nil
}
