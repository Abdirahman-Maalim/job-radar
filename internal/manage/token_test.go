package manage

import (
	"strings"
	"testing"
	"time"

	"github.com/Abdirahman-Maalim/job-radar/internal/unsub"
)

var (
	secret = []byte("0123456789abcdef0123456789abcdef")
	userID = "6f1c2d3e-4a5b-4c6d-8e9f-0a1b2c3d4e5f"
	now    = time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
)

func TestSignAndVerify(t *testing.T) {
	tok := Sign(secret, userID, now.Add(EmailLinkTTL))
	if id, ok := Verify(secret, tok, now); !ok || id != userID {
		t.Fatalf("a fresh token did not verify: %q %v", id, ok)
	}
	if _, ok := Verify(secret, tok, now.Add(EmailLinkTTL+time.Second)); ok {
		t.Fatal("an expired token verified")
	}
}

func TestVerifyRejects(t *testing.T) {
	good := Sign(secret, userID, now.Add(time.Hour))
	parts := strings.Split(good, ".")
	other := "00000000-0000-4000-8000-000000000000"
	cases := map[string]string{
		"empty":                 "",
		"wrong secret":          Sign([]byte("another-secret-another-secret-12"), userID, now.Add(time.Hour)),
		"other user, same sig":  other + "." + parts[1] + "." + parts[2],
		"later expiry, old sig": userID + ".9999999999." + parts[2],
		"too far in the future": Sign(secret, userID, now.Add(90*24*time.Hour)),
		// An unsubscribe link must never open someone's settings.
		"unsubscribe token": unsub.Sign(secret, userID),
		"delete token":      SignDelete(secret, userID, now.Add(time.Hour)),
		"not a uuid":        "abc." + parts[1] + "." + parts[2],
		"bad base64":        userID + "." + parts[1] + ".!!!",
		"extra part":        good + ".x",
	}
	for name, tok := range cases {
		if _, ok := Verify(secret, tok, now); ok {
			t.Errorf("%s: verified", name)
		}
	}
}

func TestOnlyADeleteTokenDeletes(t *testing.T) {
	if id, ok := VerifyDelete(secret, SignDelete(secret, userID, now.Add(DeleteLinkTTL)), now); !ok || id != userID {
		t.Fatal("a fresh delete token did not verify")
	}
	if _, ok := VerifyDelete(secret, SignDelete(secret, userID, now), now.Add(time.Second)); ok {
		t.Error("an expired delete token verified")
	}
	if _, ok := VerifyDelete(secret, Sign(secret, userID, now.Add(time.Hour)), now); ok {
		t.Error("a settings token must not delete an account")
	}
}
