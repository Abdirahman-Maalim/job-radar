package billing

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Abdirahman-Maalim/job-radar/internal/config"
	"github.com/Abdirahman-Maalim/job-radar/internal/httpx"
	"github.com/Abdirahman-Maalim/job-radar/internal/manage"
)

// Handler serves checkout, the subscription manage link and Paystack's webhook.
type Handler struct {
	Pool     *pgxpool.Pool
	Paystack *Paystack
	Config   *config.BillingConfig
	Secret   []byte // signs manage links: checkout needs one, like the settings page
	BaseURL  string
	Logger   *slog.Logger
	Now      func() time.Time // tests; nil means time.Now
}

func (h *Handler) now() time.Time {
	if h.Now != nil {
		return h.Now()
	}
	return time.Now()
}

// MobileMoneyCountries pay with mobile money, in shillings; everyone else pays by card, in dollars.
var MobileMoneyCountries = []string{"KE"}

var (
	errNoAccess = map[string]string{"error": "this link is invalid or has expired"}
	errInternal = map[string]string{"error": "internal error"}
)

func (h *Handler) user(w http.ResponseWriter, r *http.Request) (string, bool) {
	tok, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if ok {
		if id, ok := manage.Verify(h.Secret, strings.TrimSpace(tok), h.now()); ok {
			return id, true
		}
	}
	httpx.WriteJSON(w, http.StatusUnauthorized, errNoAccess)
	return "", false
}

// Checkout handles POST /api/billing/checkout {"interval": "month"|"year",
// "method": "card"|"mobile_money"} and answers {"url": <Paystack checkout>}.
func (h *Handler) Checkout(w http.ResponseWriter, r *http.Request) {
	id, ok := h.user(w, r)
	if !ok {
		return
	}
	var req struct {
		Interval string `json:"interval"`
		Method   string `json:"method"`
	}
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	if (req.Interval != "month" && req.Interval != "year") || (req.Method != "card" && req.Method != "mobile_money") {
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]string{
			"error": `interval must be "month" or "year" and method "card" or "mobile_money"`})
		return
	}
	ctx := r.Context()
	var email, country string
	var renewing bool
	err := h.Pool.QueryRow(ctx, `
		SELECT u.email, p.country FROM users u JOIN user_preferences p ON p.user_id = u.id
		WHERE u.id = $1 AND u.status = 'active'`, id).Scan(&email, &country)
	if err == nil {
		err = h.Pool.QueryRow(ctx, manage.RenewingSQL, id).Scan(&renewing)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.WriteJSON(w, http.StatusUnauthorized, errNoAccess)
		return
	}
	if err != nil {
		h.Logger.Error("checkout: load user failed", "user_id", id, "err", err)
		httpx.WriteJSON(w, http.StatusInternalServerError, errInternal)
		return
	}
	if !slices.Contains(h.Config.Countries, country) {
		httpx.WriteJSON(w, http.StatusForbidden, map[string]string{"error": "the paid plan isn't available in your country yet"})
		return
	}
	// The site offers one way to pay per country, and this enforces it.
	switch mobile := slices.Contains(MobileMoneyCountries, country); {
	case req.Method == "mobile_money" && !mobile:
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "M-Pesa is available in Kenya only; please pay by card"})
		return
	case req.Method == "card" && mobile:
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "in Kenya, please pay with M-Pesa"})
		return
	}
	// A card subscription renews by itself; paying again would charge twice.
	if renewing {
		httpx.WriteJSON(w, http.StatusConflict, map[string]string{"error": "you already have a subscription that renews automatically"})
		return
	}
	meta, _ := json.Marshal(Metadata{UserID: id, Interval: req.Interval, Method: req.Method})
	in := InitRequest{
		Email:       email,
		Amount:      strconv.FormatInt(h.Config.PricesKES[req.Interval]*100, 10),
		Currency:    "KES",
		Reference:   newReference(),
		CallbackURL: h.BaseURL + "/billing/done",
		Channels:    []string{req.Method},
		Metadata:    string(meta),
	}
	if req.Method == "card" {
		cents := h.Config.PricesUSD[req.Interval] * 100
		in.Amount, in.Currency, in.Plan = strconv.FormatInt(cents, 10), "USD", h.Config.Plans[req.Interval]
		if err := h.Paystack.CheckPlan(ctx, in.Plan, in.Currency, cents); err != nil {
			h.Logger.Error("checkout: paystack failed", "user_id", id, "err", err)
			httpx.WriteJSON(w, http.StatusBadGateway, map[string]string{"error": "payment provider unavailable, please try again"})
			return
		}
	}
	link, err := h.Paystack.Initialize(ctx, in)
	if err != nil {
		h.Logger.Error("checkout: paystack failed", "user_id", id, "err", err)
		httpx.WriteJSON(w, http.StatusBadGateway, map[string]string{"error": "payment provider unavailable, please try again"})
		return
	}
	h.Logger.Info("checkout started", "user_id", id, "interval", req.Interval, "method", req.Method)
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"url": link})
}

func newReference() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return "jr-" + hex.EncodeToString(b) // Paystack allows only letters, digits, "-", "." and "="
}

// Manage handles POST /api/billing/manage: a link to Paystack's page for updating the
// card or cancelling the renewing subscription.
func (h *Handler) Manage(w http.ResponseWriter, r *http.Request) {
	id, ok := h.user(w, r)
	if !ok {
		return
	}
	var code string
	err := h.Pool.QueryRow(r.Context(), `
		SELECT provider_sub_code FROM subscriptions
		WHERE user_id = $1 AND provider = 'paystack' AND provider_sub_code IS NOT NULL
		  AND status NOT IN ('complete', 'cancelled')
		ORDER BY updated_at DESC LIMIT 1`, id).Scan(&code)
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.WriteJSON(w, http.StatusNotFound, map[string]string{"error": "no card subscription to manage"})
		return
	}
	if err != nil {
		h.Logger.Error("manage subscription: load failed", "user_id", id, "err", err)
		httpx.WriteJSON(w, http.StatusInternalServerError, errInternal)
		return
	}
	link, err := h.Paystack.ManageLink(r.Context(), code)
	if err != nil {
		h.Logger.Error("manage subscription: paystack failed", "user_id", id, "err", err)
		httpx.WriteJSON(w, http.StatusBadGateway, map[string]string{"error": "payment provider unavailable, please try again"})
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"url": link})
}

// ValidSignature checks Paystack's x-paystack-signature: the hex HMAC-SHA512 of the
// raw body, keyed with the secret key. Comparison is constant-time.
func ValidSignature(secretKey string, body []byte, signature string) bool {
	got, err := hex.DecodeString(strings.TrimSpace(signature))
	if err != nil || len(got) != sha512.Size {
		return false
	}
	m := hmac.New(sha512.New, []byte(secretKey))
	m.Write(body)
	return hmac.Equal(got, m.Sum(nil))
}

// Webhook handles POST /api/webhooks/paystack. It answers 200 only once the event is
// applied (or deliberately ignored), so Paystack retries anything that failed.
func (h *Handler) Webhook(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body) // already capped by httpx.LimitBody
	if err != nil {
		httpx.WriteJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "request body too large"})
		return
	}
	if !ValidSignature(h.Paystack.SecretKey, body, r.Header.Get("X-Paystack-Signature")) {
		h.Logger.Warn("paystack webhook: bad signature")
		httpx.WriteJSON(w, http.StatusUnauthorized, map[string]string{"error": "bad signature"})
		return
	}
	var ev event
	if err := json.Unmarshal(body, &ev); err != nil {
		h.Logger.Warn("paystack webhook: unreadable event")
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON body"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	if err := h.apply(ctx, ev); err != nil {
		h.Logger.Error("paystack webhook failed", "event", ev.Event, "err", err)
		httpx.WriteJSON(w, http.StatusInternalServerError, errInternal)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
