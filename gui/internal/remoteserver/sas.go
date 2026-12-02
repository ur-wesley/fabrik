package remoteserver

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
)

// SAS is the short authentication string both the server and the requesting client show during pair
// approval, so the user can check they match. It is the first four bytes of
// HMAC-SHA256(key = clientNonce || serverNonce, msg = fingerprint), read as a big-endian uint32, modulo
// 1 000 000, zero-padded to six digits and split as "NNN NNN".
func SAS(clientNonce, serverNonce []byte, fingerprint string) string {
	key := make([]byte, 0, len(clientNonce)+len(serverNonce))
	key = append(key, clientNonce...)
	key = append(key, serverNonce...)
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(fingerprint))
	n := binary.BigEndian.Uint32(mac.Sum(nil)[:4]) % 1000000
	digits := fmt.Sprintf("%06d", n)
	return digits[:3] + " " + digits[3:]
}
