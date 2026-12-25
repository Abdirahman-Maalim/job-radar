// Package billing sells the paid plan through Paystack: cards pay in US dollars
// and renew on Paystack's side; in Kenya, M-Pesa buys a prepaid month or year in
// shillings. Paystack's signed webhooks are the only thing that makes anyone paid; the page a customer returns to after paying
// is never trusted.
package billing

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Paystack is a minimal client for the four Paystack calls job-radar needs.
type Paystack struct {
	SecretKey string // sent only in the Authorization header; never logged
	BaseURL   string // https://api.paystack.co
	HTTP      *http.Client
}

func NewPaystack(secretKey, baseURL string) *Paystack {
	return &Paystack{SecretKey: secretKey, BaseURL: strings.TrimRight(baseURL, "/"),
		HTTP: &http.Client{Timeout: 15 * time.Second}}
}

// ErrPaystack is returned for any failed call. It never carries the response body,
// which could hold customer details.
var ErrPaystack = errors.New("paystack request failed")

const maxResponse = 1 << 20

func (p *Paystack) do(ctx context.Context, method, path string, body, out any) error {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, p.BaseURL+path, rd)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+p.SecretKey)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := p.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %s %s: network error", ErrPaystack, method, redact(path))
	}
	defer resp.Body.Close()
	var env struct {
		Status bool            `json:"status"`
		Data   json.RawMessage `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxResponse)).Decode(&env); err != nil ||
		resp.StatusCode != http.StatusOK || !env.Status {
		return fmt.Errorf("%w: %s %s: status %d", ErrPaystack, method, redact(path), resp.StatusCode)
	}
	if err := json.Unmarshal(env.Data, out); err != nil {
		return fmt.Errorf("%w: %s %s: unexpected answer", ErrPaystack, method, redact(path))
	}
	return nil
}

// redact keeps references and codes out of errors and logs: the path's first part is enough.
func redact(path string) string {
	parts := strings.SplitN(strings.TrimPrefix(path, "/"), "/", 3)
	if len(parts) > 2 {
		return "/" + parts[0] + "/" + parts[1] + "/…"
	}
	return path
}

// InitRequest starts a checkout.
type InitRequest struct {
	Email       string   `json:"email"`
	Amount      string   `json:"amount"` // subunits, as a string
	Currency    string   `json:"currency"`
	Reference   string   `json:"reference"`
	CallbackURL string   `json:"callback_url"`
	Channels    []string `json:"channels"`
	Plan        string   `json:"plan,omitempty"` // card subscriptions only
	Metadata    string   `json:"metadata"`       // a JSON object, as a string
}

// Initialize returns the Paystack page the customer pays on.
func (p *Paystack) Initialize(ctx context.Context, in InitRequest) (string, error) {
	var out struct {
		AuthorizationURL string `json:"authorization_url"`
	}
	if err := p.do(ctx, http.MethodPost, "/transaction/initialize", in, &out); err != nil {
		return "", err
	}
	// Only ever send someone to Paystack's own checkout.
	if u, err := url.Parse(out.AuthorizationURL); err != nil || u.Scheme != "https" || u.Host != "checkout.paystack.com" {
		return "", fmt.Errorf("%w: unexpected checkout address", ErrPaystack)
	}
	return out.AuthorizationURL, nil
}

// CheckPlan makes sure a plan charges exactly this much. Paystack takes the amount and
// currency of the plan, not of the checkout.
func (p *Paystack) CheckPlan(ctx context.Context, code, currency string, amount int64) error {
	var out struct {
		Amount   int64  `json:"amount"`
		Currency string `json:"currency"`
	}
	if err := p.do(ctx, http.MethodGet, "/plan/"+url.PathEscape(code), nil, &out); err != nil {
		return err
	}
	if out.Currency != currency || out.Amount != amount {
		return fmt.Errorf("%w: the plan charges %s %d, the settings say %s %d (in cents)",
			ErrPaystack, out.Currency, out.Amount, currency, amount)
	}
	return nil
}

// Transaction is what Paystack's verify call says about a payment.
type Transaction struct {
	Status        string    `json:"status"`
	Reference     string    `json:"reference"`
	Amount        int64     `json:"amount"`
	Currency      string    `json:"currency"`
	Channel       string    `json:"channel"`
	Fees          int64     `json:"fees"`
	PaidAt        time.Time `json:"paid_at"`
	Metadata      Metadata  `json:"metadata"`
	Plan          planField `json:"plan"`
	Authorization struct {
		CountryCode string `json:"country_code"`
	} `json:"authorization"`
	Customer struct {
		Email        string `json:"email"`
		CustomerCode string `json:"customer_code"`
	} `json:"customer"`
}

// Metadata is what job-radar attaches to each checkout. Renewals that Paystack starts
// on its own carry none, so every field may be empty.
type Metadata struct {
	UserID   string `json:"user_id"`
	Interval string `json:"interval"`
	Method   string `json:"method"`
}

// UnmarshalJSON accepts metadata as an object, a JSON string holding one, or empty.
func (m *Metadata) UnmarshalJSON(b []byte) error {
	var s string
	if json.Unmarshal(b, &s) == nil {
		if s == "" {
			return nil
		}
		b = []byte(s)
	}
	type plain Metadata
	if err := json.Unmarshal(b, (*plain)(m)); err != nil {
		*m = Metadata{} // unknown shape: treat as "no metadata"
	}
	return nil
}

// planField is a plan object, a plan code string, or null/empty, depending on the call.
type planField struct{ Code string }

func (p *planField) UnmarshalJSON(b []byte) error {
	var s string
	if json.Unmarshal(b, &s) == nil {
		p.Code = s
		return nil
	}
	var o struct {
		PlanCode string `json:"plan_code"`
	}
	if json.Unmarshal(b, &o) == nil {
		p.Code = o.PlanCode
	}
	return nil
}

// Verify asks Paystack directly what happened to a payment.
func (p *Paystack) Verify(ctx context.Context, reference string) (Transaction, error) {
	var t Transaction
	err := p.do(ctx, http.MethodGet, "/transaction/verify/"+url.PathEscape(reference), nil, &t)
	return t, err
}

// ManageLink returns Paystack's page where a customer updates their card or cancels.
func (p *Paystack) ManageLink(ctx context.Context, subscriptionCode string) (string, error) {
	var out struct {
		Link string `json:"link"`
	}
	if err := p.do(ctx, http.MethodGet, "/subscription/"+url.PathEscape(subscriptionCode)+"/manage/link", nil, &out); err != nil {
		return "", err
	}
	if u, err := url.Parse(out.Link); err != nil || u.Scheme != "https" ||
		(u.Host != "paystack.com" && !strings.HasSuffix(u.Host, ".paystack.com")) {
		return "", fmt.Errorf("%w: unexpected manage address", ErrPaystack)
	}
	return out.Link, nil
}
