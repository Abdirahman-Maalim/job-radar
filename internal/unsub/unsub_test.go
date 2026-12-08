package unsub

import (
	"strings"
	"testing"
)

var (
	secret = []byte("0123456789abcdef0123456789abcdef")
	userID = "6f1c2d3e-4a5b-4c6d-8e9f-0a1b2c3d4e5f"
)

func TestSignAndVerify(t *testing.T) {
	tok := Sign(secret, userID)
	got, ok := Verify(secret, tok)
	if !ok || got != userID {
		t.Fatalf("Verify(%q) = %q, %v", tok, got, ok)
	}
}

func TestVerifyRejectsForgeries(t *testing.T) {
	tok := Sign(secret, userID)
	other := "00000000-0000-4000-8000-000000000000"
	_, sig, _ := strings.Cut(tok, ".")
	cases := map[string]struct {
		secret []byte
		token  string
	}{
		"another user's ID with this signature": {secret, other + "." + sig},
		"signed with a different key":           {[]byte("another-secret-another-secret-xx"), tok},
		"signature altered":                     {secret, tok[:len(tok)-2] + "AA"},
		"no signature":                          {secret, userID},
		"not a UUID":                            {secret, "1 OR 1=1." + sig},
		"empty":                                 {secret, ""},
	}
	for name, c := range cases {
		if _, ok := Verify(c.secret, c.token); ok {
			t.Errorf("%s: forged token accepted", name)
		}
	}
}
