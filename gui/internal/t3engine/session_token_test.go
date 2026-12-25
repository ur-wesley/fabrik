package t3engine

import (
	"encoding/base64"
	"testing"
	"time"
)

func TestTokenPayloadPartSupportsTwoPartTokens(t *testing.T) {
	payload := base64.RawURLEncoding.EncodeToString([]byte(`{"exp":1798076627901,"scopes":["orchestration:read"]}`))
	twoPart := payload + ".signature"
	if got := tokenPayloadPart(twoPart); got != payload {
		t.Fatalf("two-part payload = %q, want %q", got, payload)
	}
	if exp := tokenJWTExpiry(twoPart); !exp.Equal(time.UnixMilli(1798076627901).UTC()) {
		t.Fatalf("two-part expiry = %v", exp)
	}
	threePart := "header." + payload + ".signature"
	if got := tokenPayloadPart(threePart); got != payload {
		t.Fatalf("three-part payload = %q", got)
	}
	if got := tokenJWTExpiry("not-a-token"); !got.IsZero() {
		t.Fatalf("invalid token expiry = %v, want zero", got)
	}
	seconds := base64.RawURLEncoding.EncodeToString([]byte(`{"exp":1798076627}`))
	if exp := tokenJWTExpiry(seconds + ".sig"); !exp.Equal(time.Unix(1798076627, 0).UTC()) {
		t.Fatalf("seconds expiry = %v", exp)
	}
}
