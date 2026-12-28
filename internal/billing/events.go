package billing

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type event struct {
	Event string    `json:"event"`
	Data  eventData `json:"data"`
}

type eventData struct {
	Reference        string     `json:"reference"`
	SubscriptionCode string     `json:"subscription_code"`
	Status           string     `json:"status"`
	NextPaymentDate  *time.Time `json:"next_payment_date"`
	Plan             planField  `json:"plan"`
	Customer         struct {
		Email        string `json:"email"`
		CustomerCode string `json:"customer_code"`
	} `json:"customer"`
	Subscription struct { // invoice events
		SubscriptionCode string `json:"subscription_code"`
	} `json:"subscription"`
	TransactionReference string          `json:"transaction_reference"` // refund events
	Transaction          json.RawMessage `json:"transaction"`           // dispute events: the payment
}

// paymentReference is the payment a refund or dispute is about; "" if the event names none.
func (d eventData) paymentReference() string {
	ref := d.TransactionReference
	if ref == "" {
		var t struct {
			Reference string `json:"reference"`
		}
		if json.Unmarshal(d.Transaction, &t) == nil {
			ref = t.Reference
		}
	}
	if !refRe.MatchString(ref) {
		return ""
	}
	return ref
}

var (
	refRe  = regexp.MustCompile(`^[A-Za-z0-9.=-]{1,100}$`)
	codeRe = regexp.MustCompile(`^(SUB|CUS|PLN)_[A-Za-z0-9]{1,60}$`)
	uuidRe = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
)

// errRetry rolls back and asks Paystack to send the event again later: it refers to a
// subscription whose "create" event hasn't arrived yet.
var errRetry = errors.New("subscription not known yet; retry later")

// cardGrace keeps a renewing subscriber paid while Paystack retries a late renewal.
const cardGrace = 2 * 24 * time.Hour

func months(interval string) int {
	if interval == "year" {
		return 12
	}
	return 1
}

func (h *Handler) intervalOfPlan(code string) string {
	for interval, c := range h.Config.Plans {
		if c == code {
			return interval
		}
	}
	return ""
}

func (h *Handler) apply(ctx context.Context, ev event) error {
	d := ev.Data
	switch ev.Event {
	case "charge.success":
		return h.chargeSuccess(ctx, d.Reference)
	case "subscription.create":
		return h.subscriptionCreated(ctx, d)
	case "subscription.not_renew":
		return h.setSubscriptionStatus(ctx, ev.Event, d.SubscriptionCode, "non-renewing", true)
	case "subscription.disable":
		status := "cancelled"
		if d.Status == "complete" {
			status = "complete"
		}
		return h.setSubscriptionStatus(ctx, ev.Event, d.SubscriptionCode, status, true)
	case "invoice.payment_failed":
		// Not paid: they stay paid until paid_until (plus grace) runs out, then drop to free.
		return h.setSubscriptionStatus(ctx, ev.Event, d.Subscription.SubscriptionCode, "attention", false)
	case "refund.processed", "refund.failed", "charge.dispute.create", "charge.dispute.resolve":
		return h.moneyBack(ctx, ev.Event, d.paymentReference())
	default:
		return nil // not an event job-radar uses
	}
}

// firstTime records the event id, so a retried event is applied only once. False means
// it was already applied.
func firstTime(ctx context.Context, tx pgx.Tx, id string) (bool, error) {
	tag, err := tx.Exec(ctx, `INSERT INTO webhook_events (provider, event_id) VALUES ('paystack', $1)
		ON CONFLICT DO NOTHING`, id)
	return tag.RowsAffected() == 1, err
}

// userFor finds the job-radar user a payment belongs to: by the id job-radar put in the
// checkout, or, for renewals Paystack starts on its own, by the customer's email.
func userFor(ctx context.Context, tx pgx.Tx, metaUserID, email string) (string, error) {
	var id string
	var err error
	if uuidRe.MatchString(metaUserID) {
		err = tx.QueryRow(ctx, `SELECT id FROM users WHERE id = $1`, metaUserID).Scan(&id)
	} else {
		err = tx.QueryRow(ctx, `SELECT id FROM users WHERE email = lower($1)`, strings.TrimSpace(email)).Scan(&id)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return id, err
}

func (h *Handler) chargeSuccess(ctx context.Context, reference string) error {
	if !refRe.MatchString(reference) {
		h.Logger.Warn("paystack webhook: charge without a valid reference")
		return nil
	}
	// The webhook only says "look at this payment"; the amounts come from Paystack itself.
	t, err := h.Paystack.Verify(ctx, reference)
	if err != nil {
		return err
	}
	if t.Status != "success" || t.Reference != reference {
		h.Logger.Warn("paystack webhook: payment not successful on verify", "status", t.Status)
		return nil
	}
	// A card pays for a plan, in dollars. Mobile money has no plan and pays in shillings.
	interval, currency, prices := t.Metadata.Interval, "KES", h.Config.PricesKES
	if t.Plan.Code != "" {
		interval, currency, prices = h.intervalOfPlan(t.Plan.Code), "USD", h.Config.PricesUSD
	}
	price, known := prices[interval]
	if t.Currency != currency || !known {
		h.Logger.Error("paystack webhook: payment for an unknown plan or currency; not granted",
			"reference", reference, "currency", t.Currency)
		return nil
	}
	paidAt := t.PaidAt
	if paidAt.IsZero() {
		paidAt = h.now()
	}
	grant := t.Amount >= price*100
	if !grant {
		h.Logger.Error("paystack webhook: paid less than the price; recorded but not granted",
			"reference", reference, "amount", t.Amount)
	}
	country := strings.ToUpper(t.Authorization.CountryCode)
	if !countryOK(country) {
		country = ""
	}

	return pgx.BeginFunc(ctx, h.Pool, func(tx pgx.Tx) error {
		if ok, err := firstTime(ctx, tx, "charge:"+reference); err != nil || !ok {
			return err
		}
		userID, err := userFor(ctx, tx, t.Metadata.UserID, t.Customer.Email)
		if err != nil {
			return err
		}
		if userID == "" {
			h.Logger.Error("paystack webhook: payment for no known user; refund it in Paystack", "reference", reference)
		}
		// The money arrived either way, so it always goes in the ledger.
		if _, err := tx.Exec(ctx, `
			INSERT INTO payments (user_id, provider, reference, channel, billing_interval, currency,
			                      amount, fees, payment_country, declared_country, paid_at)
			VALUES ($1, 'paystack', $2, $3, $4, $5, $6, $7, nullif($8, ''),
			        (SELECT country FROM user_preferences WHERE user_id = $1), $9)
			ON CONFLICT (provider, reference) DO NOTHING`,
			nullUUID(userID), reference, orUnknown(t.Channel), interval, t.Currency, t.Amount, max(t.Fees, 0),
			country, paidAt); err != nil {
			return err
		}
		if !grant || userID == "" {
			return nil
		}
		if t.Plan.Code != "" {
			// Card subscription, first payment or a renewal: one row per customer and plan.
			if !codeRe.MatchString(t.Customer.CustomerCode) {
				return fmt.Errorf("charge %s: card payment without a customer code", reference)
			}
			_, err = tx.Exec(ctx, `
				INSERT INTO subscriptions (user_id, provider, provider_id, status, paid_until, last_event_at)
				VALUES ($1, 'paystack', $2, 'active', $3, $4)
				ON CONFLICT (provider, provider_id) DO UPDATE SET
					user_id = excluded.user_id, status = 'active', cancel_at_period_end = false,
					paid_until = greatest(subscriptions.paid_until, excluded.paid_until),
					last_event_at = excluded.last_event_at, updated_at = now()`,
				userID, t.Customer.CustomerCode+":"+t.Plan.Code,
				paidAt.AddDate(0, months(interval), 0).Add(cardGrace), paidAt)
			return err
		}
		// Mobile money: a prepaid month or year, starting when any paid time already bought ends.
		_, err = tx.Exec(ctx, `
			INSERT INTO subscriptions (user_id, provider, provider_id, status, paid_until, cancel_at_period_end, last_event_at)
			VALUES ($1, 'paystack', $2, 'prepaid',
			        greatest(now(), (SELECT max(paid_until) FROM subscriptions WHERE user_id = $1))
			            + make_interval(months => $3), true, $4)
			ON CONFLICT (provider, provider_id) DO NOTHING`,
			userID, "pay:"+reference, months(interval), paidAt)
		return err
	})
}

// moneyBack handles refunds and disputes. Every one is logged as an error, so a person looks
// at it. The paid plan ends only when Paystack itself says the whole payment was returned, and
// only the time that payment bought.
func (h *Handler) moneyBack(ctx context.Context, name, reference string) error {
	if reference == "" {
		h.Logger.Error("paystack webhook: refund or dispute without a reference; look in Paystack", "event", name)
		return nil
	}
	t, err := h.Paystack.Verify(ctx, reference)
	if err != nil {
		return err
	}
	if t.Status != "reversed" || t.Reference != reference {
		h.Logger.Error("paystack webhook: refund or dispute; the paid plan stays for now",
			"event", name, "reference", reference, "status", t.Status)
		return nil
	}
	return pgx.BeginFunc(ctx, h.Pool, func(tx pgx.Tx) error {
		if ok, err := firstTime(ctx, tx, "reversed:"+reference); err != nil || !ok {
			return err
		}
		// M-Pesa: the payment has a row of its own. Card: the row is shared by every renewal, so
		// it ends only if this payment is the one that paid for the time now running.
		providerID, latest := "pay:"+reference, time.Time{}
		if t.Plan.Code != "" {
			providerID = t.Customer.CustomerCode + ":" + t.Plan.Code
			latest = t.PaidAt.AddDate(0, months(h.intervalOfPlan(t.Plan.Code)), 0).Add(cardGrace + 3*24*time.Hour)
		}
		tag, err := tx.Exec(ctx, `
			UPDATE subscriptions SET paid_until = least(paid_until, now()), updated_at = now()
			WHERE provider = 'paystack' AND provider_id = $1 AND ($2::timestamptz IS NULL OR paid_until <= $2)`,
			providerID, nullTime(latest))
		if err != nil {
			return err
		}
		h.Logger.Error("paystack webhook: payment returned to the customer; cancel their card subscription in Paystack if it still renews",
			"event", name, "reference", reference, "plan_ended", tag.RowsAffected() == 1)
		return nil
	})
}

func nullTime(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t
}

func (h *Handler) subscriptionCreated(ctx context.Context, d eventData) error {
	interval := h.intervalOfPlan(d.Plan.Code)
	if !codeRe.MatchString(d.SubscriptionCode) || !codeRe.MatchString(d.Customer.CustomerCode) || interval == "" {
		h.Logger.Warn("paystack webhook: subscription for an unknown plan or with bad codes; ignored")
		return nil
	}
	until := h.now().AddDate(0, months(interval), 0)
	if d.NextPaymentDate != nil {
		until = *d.NextPaymentDate
	}
	return pgx.BeginFunc(ctx, h.Pool, func(tx pgx.Tx) error {
		if ok, err := firstTime(ctx, tx, "subscription.create:"+d.SubscriptionCode); err != nil || !ok {
			return err
		}
		userID, err := userFor(ctx, tx, "", d.Customer.Email)
		if err != nil || userID == "" {
			if userID == "" {
				h.Logger.Error("paystack webhook: subscription for no known user; cancel it in Paystack")
			}
			return err
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO subscriptions (user_id, provider, provider_id, provider_sub_code, status, paid_until)
			VALUES ($1, 'paystack', $2, $3, 'active', $4)
			ON CONFLICT (provider, provider_id) DO UPDATE SET
				user_id = excluded.user_id, provider_sub_code = excluded.provider_sub_code,
				status = 'active', cancel_at_period_end = false,
				paid_until = greatest(subscriptions.paid_until, excluded.paid_until), updated_at = now()`,
			userID, d.Customer.CustomerCode+":"+d.Plan.Code, d.SubscriptionCode, until.Add(cardGrace))
		return err
	})
}

// setSubscriptionStatus records a cancellation or failed renewal. It never changes
// paid_until: what was paid for stays paid for.
func (h *Handler) setSubscriptionStatus(ctx context.Context, name, code, status string, cancelled bool) error {
	if !codeRe.MatchString(code) {
		h.Logger.Warn("paystack webhook: event without a valid subscription code", "event", name)
		return nil
	}
	return pgx.BeginFunc(ctx, h.Pool, func(tx pgx.Tx) error {
		if ok, err := firstTime(ctx, tx, name+":"+code); err != nil || !ok {
			return err
		}
		tag, err := tx.Exec(ctx, `
			UPDATE subscriptions SET status = $2, cancel_at_period_end = cancel_at_period_end OR $3, updated_at = now()
			WHERE provider = 'paystack' AND provider_sub_code = $1`, code, status, cancelled)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return errRetry // also undoes the event id, so the retry is applied
		}
		return nil
	})
}

func countryOK(c string) bool {
	return len(c) == 2 && c[0] >= 'A' && c[0] <= 'Z' && c[1] >= 'A' && c[1] <= 'Z'
}

func nullUUID(id string) any {
	if id == "" {
		return nil
	}
	return id
}

func orUnknown(s string) string {
	if s == "" || len(s) > 40 {
		return "unknown"
	}
	return s
}
