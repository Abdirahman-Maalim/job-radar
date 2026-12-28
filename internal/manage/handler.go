package manage

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Abdirahman-Maalim/job-radar/internal/emails"
	"github.com/Abdirahman-Maalim/job-radar/internal/httpx"
	"github.com/Abdirahman-Maalim/job-radar/internal/mail"
	"github.com/Abdirahman-Maalim/job-radar/internal/plan"
	"github.com/Abdirahman-Maalim/job-radar/internal/signup"
)

// Handler serves the self-service API. Every call except RequestLink needs
// "Authorization: Bearer <token>": the token never goes in a URL the server sees, so
// it can't end up in access logs or proxies.
type Handler struct {
	Pool    *pgxpool.Pool
	Secret  []byte
	Mailer  signup.Mailer
	BaseURL string
	// Shown in emails; may be empty in tests.
	SiteName string
	Logger   *slog.Logger
	Now      func() time.Time // tests; nil means time.Now
	// Where the paid plan is sold; empty when billing is off.
	BillingCountries []string
}

// Preferences is what GET returns and PUT accepts (PUT also needs "consent": true).
type Preferences struct {
	Email          string                `json:"email"`
	Name           string                `json:"name"`
	Status         string                `json:"status"`
	ServiceTypes   []string              `json:"service_types"`
	LanguagePairs  []signup.LanguagePair `json:"language_pairs"`
	WorkTypes      []string              `json:"work_types"`
	WorkModes      []string              `json:"work_modes"`
	Country        string                `json:"country"`
	City           string                `json:"city"`
	WorkCountries  []string              `json:"work_countries"`
	AlertFrequency string                `json:"alert_frequency"`
	// Read-only: set by the payment provider, never by this request.
	Plan             string     `json:"plan"` // "free" or "paid"
	PaidUntil        *time.Time `json:"paid_until,omitempty"`
	MaxLanguagePairs int        `json:"max_language_pairs"`
	// True when the page should offer an upgrade: sold in their country, and no card
	// subscription that already renews.
	UpgradeAvailable bool `json:"upgrade_available"`
}

// RenewingSQL is true while a user has a card subscription that will charge again. A card
// payment can arrive before Paystack's message with the subscription's code, so a paid one
// without a code counts too. M-Pesa payments are 'prepaid' and never renew.
const RenewingSQL = `SELECT EXISTS (SELECT 1 FROM subscriptions WHERE user_id = $1
	AND provider = 'paystack' AND (provider_sub_code IS NOT NULL OR paid_until > now())
	AND status IN ('active', 'attention') AND NOT cancel_at_period_end)`

// maxLinksPerDay is how many settings and delete links one address gets in a day, however
// many different computers ask.
const maxLinksPerDay = 5

// countLinkSQL is the part of an UPDATE that counts a link; belowLimitSQL the condition for it.
// The count starts again once no link was sent for 24 hours.
const (
	countLinkSQL = `manage_link_sent_at = now(), manage_links_sent =
		CASE WHEN manage_link_sent_at > now() - interval '24 hours' THEN manage_links_sent + 1 ELSE 1 END`
	belowLimitSQL = `(manage_link_sent_at IS NULL OR manage_link_sent_at <= now() - interval '24 hours' OR manage_links_sent < $2)`
)

var errNoAccess = map[string]string{"error": "this link is invalid or has expired"}

func (h *Handler) now() time.Time {
	if h.Now != nil {
		return h.Now()
	}
	return time.Now()
}

// RequestLink handles POST /api/manage/link {"email": "..."}. The answer is the same
// whether or not the address is subscribed, and it comes before any email is sent, so
// the form can't be used to find out who is subscribed.
func (h *Handler) RequestLink(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email string `json:"email"`
	}
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))
	var userID string
	err := h.Pool.QueryRow(r.Context(), `
		UPDATE users SET `+countLinkSQL+`
		WHERE email = $1 AND status IN ('active', 'unsubscribed')
		  AND (manage_link_sent_at IS NULL OR manage_link_sent_at < now() - interval '5 minutes')
		  AND `+belowLimitSQL+`
		RETURNING id`, email, maxLinksPerDay).Scan(&userID)
	switch {
	case err == nil:
		h.sendLink(email, userID)
	case !errors.Is(err, pgx.ErrNoRows):
		h.Logger.Error("manage link failed", "err", err)
	}
	httpx.WriteJSON(w, http.StatusAccepted, map[string]string{"status": "check_your_email"})
}

func (h *Handler) sendLink(email, userID string) {
	link := h.BaseURL + "/manage#token=" + Sign(h.Secret, userID, h.now().Add(RequestLinkTTL))
	msg := mail.Message{To: email, Subject: "Your job alert settings", Body: "Open this link to change your job alerts or delete your account. It works for 24 hours:\n\n" +
		link + "\n\nIf you didn't ask for this, ignore this email. Nothing has changed.\n"}
	html, err := emails.ManageLink(emails.LinkData{Site: emails.Site{Name: h.SiteName, BaseURL: h.BaseURL}, Link: link})
	if err != nil {
		h.Logger.Error("manage link email: html failed", "err", err) // the text version still goes
	}
	msg.HTML = html
	h.send(userID, msg)
}

// send emails in the background, so the response time doesn't tell whether anything was sent.
func (h *Handler) send(userID string, msg mail.Message) {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := h.Mailer.Send(ctx, msg); err != nil {
			h.Logger.Error("manage link email failed", "user_id", userID, "err", err)
		}
	}()
}

// user returns the user ID from a valid Bearer token, or writes 401.
func (h *Handler) user(w http.ResponseWriter, r *http.Request) (string, bool) {
	tok, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok {
		httpx.WriteJSON(w, http.StatusUnauthorized, errNoAccess)
		return "", false
	}
	id, ok := Verify(h.Secret, strings.TrimSpace(tok), h.now())
	if !ok {
		httpx.WriteJSON(w, http.StatusUnauthorized, errNoAccess)
		return "", false
	}
	return id, true
}

// Get handles GET /api/preferences.
func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	id, ok := h.user(w, r)
	if !ok {
		return
	}
	p, err := h.load(r.Context(), id)
	if errors.Is(err, pgx.ErrNoRows) { // deleted since the link was sent
		httpx.WriteJSON(w, http.StatusUnauthorized, errNoAccess)
		return
	}
	if err != nil {
		h.Logger.Error("load preferences failed", "user_id", id, "err", err)
		httpx.WriteJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	httpx.WriteJSON(w, http.StatusOK, p)
}

func (h *Handler) load(ctx context.Context, id string) (Preferences, error) {
	var p Preferences
	err := h.Pool.QueryRow(ctx, `
		SELECT u.email, u.name, u.status, p.service_types, p.work_types, p.work_modes,
		       coalesce(p.country, ''), coalesce(p.city, ''), p.work_countries, p.alert_frequency
		FROM users u JOIN user_preferences p ON p.user_id = u.id
		WHERE u.id = $1 AND u.status IN ('active', 'unsubscribed')`, id).Scan(
		&p.Email, &p.Name, &p.Status, &p.ServiceTypes, &p.WorkTypes, &p.WorkModes,
		&p.Country, &p.City, &p.WorkCountries, &p.AlertFrequency)
	if err != nil {
		return p, err
	}
	rows, err := h.Pool.Query(ctx, `
		SELECT source_lang, target_lang FROM user_language_pairs WHERE user_id = $1 ORDER BY 1, 2`, id)
	if err != nil {
		return p, err
	}
	if p.LanguagePairs, err = pgx.CollectRows(rows, pgx.RowToStructByPos[signup.LanguagePair]); err != nil {
		return p, err
	}
	st, err := plan.Of(ctx, h.Pool, id)
	if err != nil {
		return p, err
	}
	p.Plan, p.MaxLanguagePairs = st.Name(), st.MaxLanguagePairs()
	if st.Paid {
		p.PaidUntil = st.PaidUntil
	}
	if slices.Contains(h.BillingCountries, p.Country) {
		var renewing bool
		if err := h.Pool.QueryRow(ctx, RenewingSQL, id).Scan(&renewing); err != nil {
			return p, err
		}
		p.UpgradeAvailable = !renewing
	}
	return p, nil
}

// Update handles PUT /api/preferences with the same body as sign-up. The email address
// can't be changed here (that would need its own confirmation), so it is ignored.
func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	id, ok := h.user(w, r)
	if !ok {
		return
	}
	var req signup.Request
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	current, err := h.load(r.Context(), id)
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.WriteJSON(w, http.StatusUnauthorized, errNoAccess)
		return
	}
	if err != nil {
		h.Logger.Error("load preferences failed", "user_id", id, "err", err)
		httpx.WriteJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	req.Email = current.Email
	in, errs := signup.Validate(req)
	if len(errs) == 0 && len(in.LanguagePairs) > current.MaxLanguagePairs {
		msg := signup.FreePairsMessage
		if current.Plan == "paid" { // today validation stops paid users first; this keeps it right if limits change
			msg = fmt.Sprintf("your plan includes up to %d language pairs", current.MaxLanguagePairs)
		}
		errs = map[string]string{"language_pairs": msg}
	}
	if len(errs) > 0 {
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]any{"errors": errs})
		return
	}
	err = pgx.BeginFunc(r.Context(), h.Pool, func(tx pgx.Tx) error {
		return signup.ReplacePreferences(r.Context(), tx, id, in)
	})
	if err != nil {
		h.Logger.Error("update preferences failed", "user_id", id, "err", err)
		httpx.WriteJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "updated"})
}

// Alerts handles PUT /api/alerts {"on": true|false}: stop the emails without deleting
// anything, or start them again. The signed link was emailed to this address, so
// holding it is proof enough to turn alerts back on; no new confirmation is needed.
// Stopped accounts are deleted after 30 days, like any unsubscribe.
func (h *Handler) Alerts(w http.ResponseWriter, r *http.Request) {
	id, ok := h.user(w, r)
	if !ok {
		return
	}
	var req struct {
		On *bool `json:"on"`
	}
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	if req.On == nil {
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]any{"errors": map[string]string{"on": "must be true or false"}})
		return
	}
	from, to := "active", "unsubscribed"
	if *req.On {
		from, to = to, from
	}
	tag, err := h.Pool.Exec(r.Context(), `
		UPDATE users SET status = $2, updated_at = now()
		WHERE id = $1 AND status IN ($2, $3)`, id, to, from)
	if err != nil {
		h.Logger.Error("alerts switch failed", "user_id", id, "err", err)
		httpx.WriteJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	if tag.RowsAffected() == 0 { // deleted since the link was sent
		httpx.WriteJSON(w, http.StatusUnauthorized, errNoAccess)
		return
	}
	if !*req.On {
		h.Logger.Info("alerts stopped", "user_id", id) // read after restoring a backup (deploy/README.md)
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": to})
}

// DeleteLink handles POST /api/account/delete-link: it emails a link that deletes the account.
// A settings link comes with every alert email, and people forward those, so it isn't enough
// to delete anything: that takes someone who can read the inbox now.
func (h *Handler) DeleteLink(w http.ResponseWriter, r *http.Request) {
	id, ok := h.user(w, r)
	if !ok || !h.mayDelete(w, r, id) {
		return
	}
	var email string
	err := h.Pool.QueryRow(r.Context(), `
		UPDATE users SET `+countLinkSQL+`
		WHERE id = $1 AND status IN ('active', 'unsubscribed') AND `+belowLimitSQL+`
		RETURNING email`, id, maxLinksPerDay).Scan(&email)
	if errors.Is(err, pgx.ErrNoRows) {
		httpx.WriteJSON(w, http.StatusTooManyRequests, map[string]string{
			"error": "we already sent several links today; use the newest one, or try again tomorrow"})
		return
	}
	if err != nil {
		h.Logger.Error("delete link failed", "user_id", id, "err", err)
		httpx.WriteJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	link := h.BaseURL + "/delete#token=" + SignDelete(h.Secret, id, h.now().Add(DeleteLinkTTL))
	msg := mail.Message{To: email, Subject: "Delete your account?", Body: "Someone, probably you, asked to delete your account. To delete it, open this link within an hour:\n\n" +
		link + "\n\nIf it wasn't you, ignore this email and nothing is deleted. Someone may have an email of yours with a settings link: those stop working after 7 days.\n"}
	html, err := emails.DeleteLink(emails.LinkData{Site: emails.Site{Name: h.SiteName, BaseURL: h.BaseURL}, Link: link})
	if err != nil {
		h.Logger.Error("delete link email: html failed", "err", err) // the text version still goes
	}
	msg.HTML = html
	h.send(id, msg)
	httpx.WriteJSON(w, http.StatusAccepted, map[string]string{"status": "check_your_email"})
}

// mayDelete is false, with the answer written, while a card subscription renews: it keeps
// charging on Paystack's side, so it must be cancelled first (from the manage page). The paid
// time left is lost with the account.
func (h *Handler) mayDelete(w http.ResponseWriter, r *http.Request, id string) bool {
	var renewing bool
	if err := h.Pool.QueryRow(r.Context(), RenewingSQL, id).Scan(&renewing); err != nil {
		h.Logger.Error("delete account failed", "user_id", id, "err", err)
		httpx.WriteJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return false
	}
	if renewing {
		httpx.WriteJSON(w, http.StatusConflict, map[string]string{
			"error": "cancel your subscription first, so your card isn't charged again; then delete your account"})
		return false
	}
	return true
}

// Delete handles DELETE /api/account with the token from DeleteLink's email: everything about
// the user is removed at once (preferences, language pairs, links and matches go with it, by
// ON DELETE CASCADE). Backups keep it until they expire; the log line says whom to delete
// again after a restore.
func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	tok, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	id, ok := VerifyDelete(h.Secret, strings.TrimSpace(tok), h.now())
	if !ok {
		httpx.WriteJSON(w, http.StatusUnauthorized, errNoAccess)
		return
	}
	if !h.mayDelete(w, r, id) {
		return
	}
	tag, err := h.Pool.Exec(r.Context(), `DELETE FROM users WHERE id = $1`, id)
	if err != nil {
		h.Logger.Error("delete account failed", "user_id", id, "err", err)
		httpx.WriteJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	if tag.RowsAffected() == 1 {
		h.Logger.Info("account deleted", "user_id", id)
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}
