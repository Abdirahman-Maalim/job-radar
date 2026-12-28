package signup

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/Abdirahman-Maalim/job-radar/internal/classify"
	"github.com/Abdirahman-Maalim/job-radar/internal/emails"
	"github.com/Abdirahman-Maalim/job-radar/internal/httpx"
	"github.com/Abdirahman-Maalim/job-radar/internal/mail"
	"github.com/Abdirahman-Maalim/job-radar/internal/plan"
)

type Mailer interface {
	Send(ctx context.Context, msg mail.Message) error
}

type Handler struct {
	Store   *Store
	Mailer  Mailer
	BaseURL string
	// Shown in emails; may be empty in tests.
	SiteName string
	Logger   *slog.Logger
	// ManageToken signs a short-lived settings token for a user who just confirmed, so
	// the confirm page can offer the paid plan straight away. Opening the confirm link
	// proves they own the address, just as a manage link does. Nil: none is returned.
	ManageToken func(userID string) string
}

// FreePairsMessage explains the free plan's language-pair limit.
var FreePairsMessage = fmt.Sprintf("the free plan includes %d language pair; upgrade for up to %d",
	plan.FreeLanguagePairs, plan.PaidLanguagePairs)

func (h *Handler) Signup(w http.ResponseWriter, r *http.Request) {
	var req Request
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	in, errs := Validate(req)
	// Everyone starts on the free plan; more pairs come with an upgrade.
	if len(errs) == 0 && len(in.LanguagePairs) > plan.FreeLanguagePairs {
		errs = map[string]string{"language_pairs": FreePairsMessage}
	}
	if len(errs) > 0 {
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]any{"errors": errs})
		return
	}
	raw, err := h.Store.Create(r.Context(), in)
	if err != nil {
		h.Logger.Error("signup failed", "err", err)
		httpx.WriteJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	if raw != "" {
		h.sendConfirmation(in, raw)
	}
	// Identical answer for new and existing emails, so nobody can check who is registered.
	httpx.WriteJSON(w, http.StatusAccepted, map[string]string{"status": "check_your_email"})
}

func (h *Handler) Confirm(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Token string `json:"token"`
	}
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	userID, err := h.Store.Confirm(r.Context(), req.Token)
	switch {
	case errors.Is(err, ErrInvalidToken):
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "this link is invalid or has expired"})
	case err != nil:
		h.Logger.Error("confirm failed", "err", err)
		httpx.WriteJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
	default:
		out := map[string]string{"status": "confirmed"}
		if h.ManageToken != nil {
			out["manage_token"] = h.ManageToken(userID)
		}
		httpx.WriteJSON(w, http.StatusOK, out)
	}
}

// sendConfirmation emails the link in the background, so the response time doesn't reveal
// whether an email was sent. The token never goes into logs. The user's name is left out
// so nobody can put text into our emails to phish other people; the summary holds only
// validated codes (language pairs, service types), never free text.
func (h *Handler) sendConfirmation(in Request, raw string) {
	link := h.BaseURL + "/confirm#token=" + raw
	pairs, services := confirmationSummary(in)
	msg := mail.Message{To: in.Email, Subject: "Confirm your job alerts", Body: ConfirmationBody(in, link)}
	html, err := emails.Confirm(emails.ConfirmData{Site: emails.Site{Name: h.SiteName, BaseURL: h.BaseURL},
		Link: link, Pairs: pairs, Services: services})
	if err != nil {
		h.Logger.Error("confirmation email: html failed", "err", err) // send the text version anyway
	}
	msg.HTML = html
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := h.Mailer.Send(ctx, msg); err != nil {
			h.Logger.Error("confirmation email failed", "err", err)
		}
	}()
}

// confirmationSummary is what the link turns on, in words: only validated codes turned
// into our own names, never anything the person typed.
func confirmationSummary(in Request) (pairs, services []string) {
	pairs = make([]string, len(in.LanguagePairs))
	for i, p := range in.LanguagePairs {
		pairs[i] = classify.LanguageName(p.Source) + " → " + classify.LanguageName(p.Target)
	}
	services = make([]string, len(in.ServiceTypes))
	for i, s := range in.ServiceTypes {
		services[i] = strings.ReplaceAll(s, "_", " ")
	}
	return pairs, services
}

// ConfirmationBody tells the reader exactly what the link will turn on.
func ConfirmationBody(in Request, link string) string {
	pairs, services := confirmationSummary(in)
	var b strings.Builder
	b.WriteString("Please open this link within 24 hours and press the button there to confirm your job alerts:\n\n")
	b.WriteString(link + "\n\n")
	b.WriteString("You asked for alerts for:\n")
	b.WriteString("  Language pairs: " + strings.Join(pairs, ", ") + "\n")
	b.WriteString("  Work: " + strings.Join(services, ", ") + "\n\n")
	b.WriteString("If these are not what you chose, or you didn't sign up, ignore this email.\n")
	b.WriteString("Nothing will be sent to you.\n")
	return b.String()
}
