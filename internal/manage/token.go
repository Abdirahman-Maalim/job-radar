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
	// Each purpose has its own prefix, so a link made for one can't be used for another:
	// an unsubscribe link can't open the settings, and a settings link can't delete the account.
	managePrefix = "job-radar manage v2:"
	deletePrefix = "job-radar delete v1:"

	EmailLinkTTL   = 7 * 24 * time.Hour // the link in every alert email
	RequestLinkTTL = 24 * time.Hour     // a link sent because someone asked for one
	DeleteLinkTTL  = time.Hour          // the link that deletes the account
	maxTTL         = 8 * 24 * time.Hour
)

var uuidRe = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// Sign returns a settings token: "<userID>.<expiry unix seconds>.<signature>".
func Sign(secret []byte, userID string, expires time.Time) string {
	return sign(managePrefix, secret, userID, expires)
}

// Verify returns the user ID if token is a settings token signed with secret and has not expired.
func Verify(secret []byte, token string, now time.Time) (string, bool) {
	return verify(managePrefix, secret, token, now)
}

// SignDelete returns a token that can only delete the account.
func SignDelete(secret []byte, userID string, expires time.Time) string {
	return sign(deletePrefix, secret, userID, expires)
}

// VerifyDelete is Verify for SignDelete's tokens.
func VerifyDelete(secret []byte, token string, now time.Time) (string, bool) {
	return verify(deletePrefix, secret, token, now)
}

func sign(prefix string, secret []byte, userID string, expires time.Time) string {
	exp := strconv.FormatInt(expires.Unix(), 10)
	return userID + "." + exp + "." + base64.RawURLEncoding.EncodeToString(mac(prefix, secret, userID+"."+exp))
}

func verify(prefix string, secret []byte, token string, now time.Time) (string, bool) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 || !uuidRe.MatchString(parts[0]) {
		return "", false
	}
	exp, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		return "", false
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || !hmac.Equal(sig, mac(prefix, secret, parts[0]+"."+parts[1])) { // constant time
		return "", false
	}
	// Expired, or valid for longer than any link we ever issue.
	if now.Unix() > exp || exp > now.Add(maxTTL).Unix() {
		return "", false
	}
	return parts[0], true
}

func mac(prefix string, secret []byte, msg string) []byte {
	h := hmac.New(sha256.New, secret)
	h.Write([]byte(prefix + msg))
	return h.Sum(nil)
}
