package notifier

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Abdirahman-Maalim/job-radar/internal/emails"
	"github.com/Abdirahman-Maalim/job-radar/internal/mail"
	"github.com/Abdirahman-Maalim/job-radar/internal/manage"
	"github.com/Abdirahman-Maalim/job-radar/internal/plan"
	"github.com/Abdirahman-Maalim/job-radar/internal/unsub"
)

// RemindBefore is how long before paid time runs out people get the renewal reminder.
const RemindBefore = 3 * 24 * time.Hour

// remindSQL claims everyone whose paid time ends within the window and who hasn't been
// reminded for this end date yet. Claiming first (one UPDATE) means two notifiers never
// remind the same person twice. People whose card renews by itself are skipped: the
// same rule as manage.RenewingSQL. $2 limits it to one user, for tests.
const remindSQL = `
WITH due AS (
    SELECT s.user_id, max(s.paid_until) AS until
    FROM subscriptions s
    WHERE $2::uuid IS NULL OR s.user_id = $2
    GROUP BY s.user_id
    HAVING max(s.paid_until) > now() AND max(s.paid_until) <= now() + make_interval(secs => $1)
    LIMIT 200
)
UPDATE users u SET renewal_reminded_for = d.until
FROM due d
WHERE u.id = d.user_id AND u.status = 'active'
  AND u.renewal_reminded_for IS DISTINCT FROM d.until
  AND NOT EXISTS (
      SELECT 1 FROM subscriptions r
      WHERE r.user_id = u.id AND r.provider = 'paystack' AND r.provider_sub_code IS NOT NULL
        AND r.status IN ('active', 'attention') AND NOT r.cancel_at_period_end)
RETURNING u.id, u.email, d.until,
    coalesce((SELECT p.country FROM user_preferences p WHERE p.user_id = u.id), '')`

type reminder struct {
	ID, Email string
	Until     time.Time
	Country   string
}

// RemindOnce emails everyone whose prepaid time (M-Pesa, or a cancelled card) ends
// within RemindBefore: once per paid period, never if their card renews by itself.
func (n *Notifier) RemindOnce(ctx context.Context) (sent, failed int, err error) {
	return n.remind(ctx, nil)
}

func (n *Notifier) remind(ctx context.Context, onlyUser *string) (sent, failed int, err error) {
	rows, err := n.Pool.Query(ctx, remindSQL, RemindBefore.Seconds(), onlyUser)
	if err != nil {
		return 0, 0, fmt.Errorf("notifier: reminders: %w", err)
	}
	due, err := pgx.CollectRows(rows, pgx.RowToStructByPos[reminder])
	if err != nil {
		return 0, 0, fmt.Errorf("notifier: reminders: %w", err)
	}
	for _, r := range due {
		sendCtx, cancel := context.WithTimeout(ctx, sendTimeout)
		sendErr := n.Mailer.Send(sendCtx, n.reminderMessage(r))
		cancel()
		if sendErr == nil {
			sent++
			continue
		}
		failed++
		n.Logger.Error("reminder failed", "user_id", r.ID, "err", sendErr)
		// Unclaim, so the next round tries again.
		if _, err := n.Pool.Exec(context.WithoutCancel(ctx), `
			UPDATE users SET renewal_reminded_for = NULL WHERE id = $1`, r.ID); err != nil {
			n.Logger.Error("reminder: unclaim failed", "user_id", r.ID, "err", err)
		}
	}
	return sent, failed, nil
}

func (n *Notifier) reminderMessage(r reminder) mail.Message {
	until := r.Until.UTC().Format("2 January 2006")
	manageURL := n.BaseURL + "/manage#token=" + manage.Sign(n.Secret, r.ID, time.Now().Add(manage.EmailLinkTTL))
	unsubURL := n.BaseURL + "/unsubscribe#token=" + unsub.Sign(n.Secret, r.ID)
	mpesa := r.Country == "KE"
	how := "by card"
	if mpesa {
		how = "with M-Pesa or card"
	}
	body := fmt.Sprintf("Your instant job alerts end on %s.\n\n"+
		"After that you'll move to the free plan: new jobs arrive after a short delay, for up to %d language pairs.\n"+
		"To keep getting jobs the moment they're posted, add more time %s:\n\n%s\n\n"+
		"Nothing is charged unless you pay again. If you'd rather stay free, you don't need to do anything.\n\n"+
		"Unsubscribe: %s\n", until, plan.FreeLanguagePairs, how, manageURL, unsubURL)
	msg := mail.Message{To: r.Email, Subject: "Your instant alerts end on " + until, Body: body}
	msg.HTML, _ = emails.Reminder(emails.ReminderData{Site: n.site(), Until: until, FreePairs: plan.FreeLanguagePairs,
		MPesa: mpesa, Link: manageURL, Footer: emails.Footer{ManageURL: manageURL, UnsubURL: unsubURL,
			Why: "You get this because your paid plan is ending soon."}})
	return msg
}
