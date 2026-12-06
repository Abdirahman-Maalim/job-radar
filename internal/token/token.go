// Package token creates single-use secrets for email links.
package token

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
)

const rawLen = 43 // 32 random bytes in unpadded base64url

// New returns a random token for the email link and the hash to store in the database.
func New() (raw string, hash []byte, err error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", nil, err
	}
	raw = base64.RawURLEncoding.EncodeToString(b)
	return raw, Hash(raw), nil
}

// Hash is what we store. SHA-256 is enough here because the token has 256 bits of randomness;
// slow hashes like bcrypt are for low-entropy, human-chosen passwords.
func Hash(raw string) []byte {
	h := sha256.Sum256([]byte(raw))
	return h[:]
}

// Valid rejects anything that can't be one of our tokens, before touching the database.
func Valid(raw string) bool {
	if len(raw) != rawLen {
		return false
	}
	_, err := base64.RawURLEncoding.DecodeString(raw)
	return err == nil
}
