// Package notifier emails users the job matches that are due.
package notifier

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Abdirahman-Maalim/job-radar/internal/mail"
	"github.com/Abdirahman-Maalim/job-radar/internal/unsub"
)

const (
	maxJobsPerEmail = 25 // any more go in the next email
	maxFailures     = 5  // after this many failed sends in a row, stop trying (address likely broken)
	usersPerRound   = 200
	sendTimeout     = 45 * time.Second
)

type Mailer interface {
	Send(ctx context.Context, msg mail.Message) error
}

type Notifier struct {
	Pool    *pgxpool.Pool
	Mailer  Mailer
	Secret  []byte // signs unsubscribe links
	BaseURL string
	Logger  *slog.Logger
}

// Job is what one line of the email shows.
type Job struct {
	ID, Title, Company, Location, WorkMode, URL string
}

// RunOnce emails every user who has due matches. Delivery is at-least-once: if the
// process dies after sending but before recording it, that email is sent again.
func (n *Notifier) RunOnce(ctx context.Context) (sent, failed int, err error) {
	rows, err := n.Pool.Query(ctx, dueUsersSQL, maxFailures, usersPerRound)
	if err != nil {
		return 0, 0, fmt.Errorf("notifier: due users: %w", err)
	}
	users, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return 0, 0, fmt.Errorf("notifier: due users: %w", err)
	}
	for _, id := range users {
		if ctx.Err() != nil {
			break
		}
		ok, err := n.notifyUser(ctx, id)
		switch {
		case err != nil:
			failed++
			n.Logger.Error("notify failed", "user_id", id, "err", err) // user ID only, never the email address
		case ok:
			sent++
		}
	}
	return sent, failed, nil
}

// notifyUser sends one email to one user inside a transaction. The row lock
// (FOR UPDATE SKIP LOCKED) means two notifier copies never email the same user at once.
func (n *Notifier) notifyUser(ctx context.Context, userID string) (bool, error) {
	var sent bool
	var sendErr error
	err := pgx.BeginFunc(ctx, n.Pool, func(tx pgx.Tx) error {
		var email string
		err := tx.QueryRow(ctx, `
			SELECT email FROM users WHERE id = $1 AND status = 'active'
			FOR UPDATE SKIP LOCKED`, userID).Scan(&email)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil // another copy is handling this user, or they just unsubscribed
		}
		if err != nil {
			return err
		}

		rows, err := tx.Query(ctx, dueJobsSQL, userID, maxJobsPerEmail)
		if err != nil {
			return err
		}
		list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Job])
		if err != nil {
			return err
		}
		if len(list) == 0 {
			return nil
		}

		msg := Digest(email, list, n.BaseURL, unsub.Sign(n.Secret, userID))
		sendCtx, cancel := context.WithTimeout(ctx, sendTimeout)
		defer cancel()
		if sendErr = n.Mailer.Send(sendCtx, msg); sendErr != nil {
			// Matches stay unsent, so they are retried next round.
			_, err := tx.Exec(ctx, `UPDATE users SET notify_failures = notify_failures + 1 WHERE id = $1`, userID)
			return err
		}

		ids := make([]string, len(list))
		for i, j := range list {
			ids[i] = j.ID
		}
		if _, err := tx.Exec(ctx, `
			UPDATE job_matches SET sent_at = now()
			WHERE user_id = $1 AND job_id = ANY($2::uuid[])`, userID, ids); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE users SET last_notified_at = now(), notify_failures = 0 WHERE id = $1`, userID); err != nil {
			return err
		}
		sent = true
		return nil
	})
	if err != nil {
		return false, fmt.Errorf("notifier: %w", err)
	}
	if sendErr != nil {
		return false, fmt.Errorf("notifier: send: %w", sendErr)
	}
	return sent, nil
}

const dueUsersSQL = `
SELECT u.id
FROM users u
JOIN user_preferences p ON p.user_id = u.id
WHERE u.status = 'active'
  AND u.notify_failures < $1
  AND (p.alert_frequency = 'instant'
       OR (p.alert_frequency = 'daily'  AND (u.last_notified_at IS NULL OR u.last_notified_at <= now() - interval '1 day'))
       OR (p.alert_frequency = 'weekly' AND (u.last_notified_at IS NULL OR u.last_notified_at <= now() - interval '7 days')))
  AND EXISTS (
      SELECT 1 FROM job_matches m JOIN jobs j ON j.id = m.job_id
      WHERE m.user_id = u.id AND m.sent_at IS NULL AND m.deliver_after <= now() AND j.closed_at IS NULL)
ORDER BY u.id
LIMIT $2`

const dueJobsSQL = `
SELECT j.id, j.title, j.company_name, coalesce(j.location, ''), j.work_mode, j.url
FROM job_matches m
JOIN jobs j ON j.id = m.job_id
WHERE m.user_id = $1 AND m.sent_at IS NULL AND m.deliver_after <= now() AND j.closed_at IS NULL
ORDER BY m.deliver_after DESC
LIMIT $2`
