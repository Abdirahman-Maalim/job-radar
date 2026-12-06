package token

import (
	"bytes"
	"testing"
)

func TestNewIsRandomAndValid(t *testing.T) {
	a, ha, err := New()
	if err != nil {
		t.Fatal(err)
	}
	b, _, _ := New()
	if a == b {
		t.Fatal("two tokens must never be equal")
	}
	if !Valid(a) {
		t.Fatalf("token %q should be valid", a)
	}
	if !bytes.Equal(ha, Hash(a)) {
		t.Fatal("hash must be deterministic")
	}
	if bytes.Contains(ha, []byte(a)) {
		t.Fatal("hash must not contain the raw token")
	}
}

func TestValidRejectsJunk(t *testing.T) {
	for _, s := range []string{"", "short", "' OR 1=1 --", string(make([]byte, 43))} {
		if Valid(s) {
			t.Fatalf("%q should be invalid", s)
		}
	}
}
