package signup

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/Abdirahman-Maalim/job-radar/internal/httpx"
	"github.com/Abdirahman-Maalim/job-radar/internal/mail"
)

type Mailer interface {
	Send(ctx context.Context, msg mail.Message) error
}

type Handler struct {
	Store   *Store
	Mailer  Mailer
	BaseURL string
	Logger  *slog.Logger
}

func (h *Handler) Signup(w http.ResponseWriter, r *http.Request) {
	var req Request
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	in, errs := Validate(req)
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
		h.sendConfirmation(in.Email, raw)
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
	err := h.Store.Confirm(r.Context(), req.Token)
	switch {
	case errors.Is(err, ErrInvalidToken):
		httpx.WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "this link is invalid or has expired"})
	case err != nil:
		h.Logger.Error("confirm failed", "err", err)
		httpx.WriteJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
	default:
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "confirmed"})
	}
}

// sendConfirmation emails the link in the background, so the response time doesn't reveal
// whether an email was sent. The token never goes into logs. The user's name is left out
// so nobody can put text into our emails to phish other people.
func (h *Handler) sendConfirmation(to, raw string) {
	link := h.BaseURL + "/confirm#token=" + raw
	body := "Please confirm your job alerts by opening this link within 24 hours:\n\n" +
		link + "\n\n" +
		"If you didn't sign up, ignore this email. Nothing will be sent to you.\n"
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		msg := mail.Message{To: to, Subject: "Confirm your job alerts", Body: body}
		if err := h.Mailer.Send(ctx, msg); err != nil {
			h.Logger.Error("confirmation email failed", "err", err)
		}
	}()
}
