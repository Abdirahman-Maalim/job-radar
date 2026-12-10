// Package manage lets subscribers see, change and delete their alerts without an account:
// each alert email carries a signed, expiring link, and anyone can ask for a fresh one.
package manage

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	// prefix keeps these signatures apart from unsubscribe links signed with the same key:
	// an unsubscribe link can never be used to read or change someone's settings.
	prefix = "job-radar manage v1:"

	EmailLinkTTL   = 30 * 24 * time.Hour // the link in every alert email
	RequestLinkTTL = 24 * time.Hour      // a link sent because someone asked for one
	maxTTL         = 31 * 24 * time.Hour
)

var uuidRe = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// Sign returns "<userID>.<expiry unix seconds>.<signature>".
func Sign(secret []byte, userID string, expires time.Time) string {
	exp := strconv.FormatInt(expires.Unix(), 10)
	return userID + "." + exp + "." + base64.RawURLEncoding.EncodeToString(mac(secret, userID+"."+exp))
}

// Verify returns the user ID if token was signed with secret and has not expired.
func Verify(secret []byte, token string, now time.Time) (string, bool) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 || !uuidRe.MatchString(parts[0]) {
		return "", false
	}
	exp, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		return "", false
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || !hmac.Equal(sig, mac(secret, parts[0]+"."+parts[1])) { // constant time
		return "", false
	}
	// Expired, or valid for longer than any link we ever issue.
	if now.Unix() > exp || exp > now.Add(maxTTL).Unix() {
		return "", false
	}
	return parts[0], true
}

func mac(secret []byte, msg string) []byte {
	h := hmac.New(sha256.New, secret)
	h.Write([]byte(prefix + msg))
	return h.Sum(nil)
}
