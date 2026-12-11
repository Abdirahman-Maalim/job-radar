// Package notifier emails users the job matches that are due.
package notifier

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Abdirahman-Maalim/job-radar/internal/emails"
	"github.com/Abdirahman-Maalim/job-radar/internal/mail"
	"github.com/Abdirahman-Maalim/job-radar/internal/manage"
	"github.com/Abdirahman-Maalim/job-radar/internal/unsub"
)

const (
	maxJobsPerEmail = 25 // any more go in the next email
	maxFailures     = 5  // after this many failed sends in a row, stop trying (address likely broken)
	usersPerRound   = 200
	sendTimeout     = 45 * time.Second
	// lease is how long a claimed user is reserved for this notifier copy. It must be
	// longer than sendTimeout, so a slow send can never be claimed twice; if the process
	// dies, the lease simply runs out and the user is picked up again.
	lease = 5 * time.Minute
	// workers send to this many users at once. The jobradar_notifier role allows 5
	// connections and each worker uses at most one at a time.
	workers = 4
)

type Mailer interface {
	Send(ctx context.Context, msg mail.Message) error
}

type Notifier struct {
	Pool     *pgxpool.Pool
	Mailer   Mailer
	Secret   []byte // signs unsubscribe links
	BaseURL  string
	SiteName string // sender name and email header; may be empty in tests
	Logger   *slog.Logger
}

// Job is what one line of the email shows.
type Job struct {
	ID, Title, Company, Location, WorkMode, URL string
	PostedAt                                    *time.Time // nil when the careers system doesn't say
	Source                                      string     // "greenhouse", "adzuna", ...
}

// RunOnce emails every user who has due matches, several users at a time. Delivery is
// at-least-once: if the process dies after sending but before recording it, the lease
// runs out and that email is sent again.
func (n *Notifier) RunOnce(ctx context.Context) (sent, failed int, err error) {
	rows, err := n.Pool.Query(ctx, dueUsersSQL, maxFailures, usersPerRound)
	if err != nil {
		return 0, 0, fmt.Errorf("notifier: due users: %w", err)
	}
	users, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return 0, 0, fmt.Errorf("notifier: due users: %w", err)
	}

	var nSent, nFailed atomic.Int64
	work := make(chan string)
	var wg sync.WaitGroup
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for id := range work {
				ok, err := n.notifyUser(ctx, id)
				switch {
				case err != nil:
					nFailed.Add(1)
					n.Logger.Error("notify failed", "user_id", id, "err", err) // user ID only, never the email address
				case ok:
					nSent.Add(1)
				}
			}
		}()
	}
feed:
	for _, id := range users {
		select {
		case work <- id:
		case <-ctx.Done():
			break feed
		}
	}
	close(work)
	wg.Wait()
	return int(nSent.Load()), int(nFailed.Load()), nil
}

// notifyUser sends one email to one user in three short steps, so no database lock or
// transaction is ever held while the mail server is being talked to:
//  1. claim the user with a lease (one UPDATE; a user someone else holds is skipped),
//  2. read the due jobs and send the email, outside any transaction,
//  3. record the result in one short transaction, and release the lease.
func (n *Notifier) notifyUser(ctx context.Context, userID string) (bool, error) {
	var email string
	err := n.Pool.QueryRow(ctx, `
		UPDATE users SET notify_lease_until = now() + make_interval(secs => $2)
		WHERE id = $1 AND status = 'active'
		  AND (notify_lease_until IS NULL OR notify_lease_until < now())
		RETURNING email`, userID, lease.Seconds()).Scan(&email)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil // another copy holds the lease, or the user just unsubscribed
	}
	if err != nil {
		return false, fmt.Errorf("notifier: claim: %w", err)
	}

	rows, err := n.Pool.Query(ctx, dueJobsSQL, userID, maxJobsPerEmail)
	if err != nil {
		return false, n.release(userID, fmt.Errorf("notifier: due jobs: %w", err))
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Job])
	if err != nil {
		return false, n.release(userID, fmt.Errorf("notifier: due jobs: %w", err))
	}
	if len(list) == 0 {
		return false, n.release(userID, nil)
	}

	msg := Digest(n.site(), email, list, unsub.Sign(n.Secret, userID),
		manage.Sign(n.Secret, userID, time.Now().Add(manage.EmailLinkTTL)))
	sendCtx, cancel := context.WithTimeout(ctx, sendTimeout)
	sendErr := n.Mailer.Send(sendCtx, msg)
	cancel()
	if sendErr != nil {
		// Matches stay unsent, so they are retried next round.
		if _, err := n.Pool.Exec(context.WithoutCancel(ctx), `
			UPDATE users SET notify_failures = notify_failures + 1, notify_lease_until = NULL
			WHERE id = $1`, userID); err != nil {
			return false, fmt.Errorf("notifier: send: %w (and recording the failure: %v)", sendErr, err)
		}
		return false, fmt.Errorf("notifier: send: %w", sendErr)
	}

	// The email is out: record it even if shutdown has started, or it would go out again.
	ids := make([]string, len(list))
	for i, j := range list {
		ids[i] = j.ID
	}
	rctx := context.WithoutCancel(ctx)
	err = pgx.BeginFunc(rctx, n.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(rctx, `
			UPDATE job_matches SET sent_at = now()
			WHERE user_id = $1 AND job_id = ANY($2::uuid[])`, userID, ids); err != nil {
			return err
		}
		_, err := tx.Exec(rctx, `
			UPDATE users SET last_notified_at = now(), notify_failures = 0, notify_lease_until = NULL
			WHERE id = $1`, userID)
		return err
	})
	if err != nil {
		// The lease expires by itself; the email may then be sent again (at-least-once).
		return false, fmt.Errorf("notifier: record sent: %w", err)
	}
	return true, nil
}

func (n *Notifier) site() emails.Site { return emails.Site{Name: n.SiteName, BaseURL: n.BaseURL} }

// release ends a lease early when nothing was sent, and passes err through.
func (n *Notifier) release(userID string, err error) error {
	if _, relErr := n.Pool.Exec(context.Background(), `
		UPDATE users SET notify_lease_until = NULL WHERE id = $1`, userID); relErr != nil && err == nil {
		err = fmt.Errorf("notifier: release: %w", relErr)
	}
	return err
}

const dueUsersSQL = `
SELECT u.id
FROM users u
JOIN user_preferences p ON p.user_id = u.id
WHERE u.status = 'active'
  AND u.notify_failures < $1
  AND (u.notify_lease_until IS NULL OR u.notify_lease_until < now())
  AND (p.alert_frequency = 'instant'
       OR (p.alert_frequency = 'daily'  AND (u.last_notified_at IS NULL OR u.last_notified_at <= now() - interval '1 day'))
       OR (p.alert_frequency = 'weekly' AND (u.last_notified_at IS NULL OR u.last_notified_at <= now() - interval '7 days')))
  AND EXISTS (
      SELECT 1 FROM job_matches m JOIN jobs j ON j.id = m.job_id
      WHERE m.user_id = u.id AND m.sent_at IS NULL AND j.closed_at IS NULL
        AND (m.deliver_after <= now()
             -- Someone who upgrades gets what was waiting for the free plan's delay.
             OR EXISTS (SELECT 1 FROM subscriptions s WHERE s.user_id = m.user_id AND s.paid_until > now())))
ORDER BY u.id
LIMIT $2`

const dueJobsSQL = `
SELECT j.id, j.title, j.company_name, coalesce(j.location, ''), j.work_mode, j.url, j.posted_at, j.source
FROM job_matches m
JOIN jobs j ON j.id = m.job_id
WHERE m.user_id = $1 AND m.sent_at IS NULL AND j.closed_at IS NULL
        AND (m.deliver_after <= now()
             -- Someone who upgrades gets what was waiting for the free plan's delay.
             OR EXISTS (SELECT 1 FROM subscriptions s WHERE s.user_id = m.user_id AND s.paid_until > now()))
ORDER BY m.deliver_after DESC
LIMIT $2`
