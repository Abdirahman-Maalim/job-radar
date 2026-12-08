// Package unsub signs and verifies one-click unsubscribe links.
package unsub

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"log/slog"
	"net/http"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Abdirahman-Maalim/job-radar/internal/httpx"
)

// prefix separates these signatures from anything else signed with the same key.
const prefix = "job-radar unsubscribe v1:"

var uuidRe = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// Sign returns "<userID>.<signature>". It never expires: unsubscribing must always work.
func Sign(secret []byte, userID string) string {
	return userID + "." + base64.RawURLEncoding.EncodeToString(mac(secret, userID))
}

// Verify returns the user ID if token was signed with secret.
func Verify(secret []byte, token string) (string, bool) {
	id, sig, ok := strings.Cut(token, ".")
	if !ok || !uuidRe.MatchString(id) {
		return "", false
	}
	got, err := base64.RawURLEncoding.DecodeString(sig)
	if err != nil {
		return "", false
	}
	return id, hmac.Equal(got, mac(secret, id)) // constant-time comparison
}

func mac(secret []byte, userID string) []byte {
	h := hmac.New(sha256.New, secret)
	h.Write([]byte(prefix + userID))
	return h.Sum(nil)
}

type Handler struct {
	Pool   *pgxpool.Pool
	Secret []byte
	Logger *slog.Logger
}

// Unsubscribe handles POST /api/unsubscribe?token=... (RFC 8058 one-click).
// Mail providers POST "List-Unsubscribe=One-Click"; the body is ignored.
// The answer is the same whether or not the user exists, so links can't be used to probe accounts.
func (h *Handler) Unsubscribe(w http.ResponseWriter, r *http.Request) {
	userID, ok := Verify(h.Secret, r.URL.Query().Get("token"))
	if !ok {
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "this link is invalid"})
		return
	}
	if _, err := h.Pool.Exec(r.Context(), `
		UPDATE users SET status = 'unsubscribed', updated_at = now()
		WHERE id = $1 AND status = 'active'`, userID); err != nil {
		h.Logger.Error("unsubscribe failed", "err", err)
		httpx.WriteJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "unsubscribed"})
}
