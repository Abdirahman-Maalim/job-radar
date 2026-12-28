// Package cleanup deletes data we no longer need (data minimisation).
package cleanup

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Result struct {
	PendingUsers, UnsubscribedUsers, Tokens, Matches, WebhookEvents int64
}

// Run deletes expired data once. Deleting a user also deletes their preferences,
// language pairs, tokens and matches (ON DELETE CASCADE).
func Run(ctx context.Context, pool *pgxpool.Pool) (Result, error) {
	var r Result
	steps := []struct {
		dst *int64
		sql string
	}{
		// Never confirmed: we have no consent to keep their data.
		{&r.PendingUsers, `DELETE FROM users WHERE status = 'pending' AND created_at < now() - interval '7 days'`},
		// Unsubscribed a month ago: nothing left to use their data for.
		// ...unless a card subscription would keep charging them: that needs cancelling first.
		{&r.UnsubscribedUsers, `DELETE FROM users u WHERE status = 'unsubscribed' AND updated_at < now() - interval '30 days'
		  AND NOT EXISTS (SELECT 1 FROM subscriptions s WHERE s.user_id = u.id AND s.provider = 'paystack' AND (s.provider_sub_code IS NOT NULL OR s.paid_until > now())
		                  AND s.status IN ('active', 'attention') AND NOT s.cancel_at_period_end)`},
		{&r.Tokens, `DELETE FROM email_tokens WHERE created_at < now() - interval '7 days'
		             AND (used_at IS NOT NULL OR expires_at < now())`},
		// Safe: the matcher only looks at jobs from the last 30 days, so these can't be re-sent.
		{&r.Matches, `DELETE FROM job_matches WHERE sent_at < now() - interval '90 days'`},
		// Paystack stops retrying an event after 72 hours, so a month is plenty.
		{&r.WebhookEvents, `DELETE FROM webhook_events WHERE received_at < now() - interval '30 days'`},
	}
	for _, s := range steps {
		tag, err := pool.Exec(ctx, s.sql)
		if err != nil {
			return r, fmt.Errorf("cleanup: %w", err)
		}
		*s.dst = tag.RowsAffected()
	}
	return r, nil
}

// Loop runs cleanup now and then every `every` until ctx is cancelled.
func Loop(ctx context.Context, pool *pgxpool.Pool, logger *slog.Logger, every time.Duration) {
	for {
		if r, err := Run(ctx, pool); err != nil {
			if ctx.Err() != nil {
				return // shutting down: not a failure
			}
			logger.Error("cleanup failed", "err", err)
		} else {
			logger.Info("cleanup finished", "pending_users", r.PendingUsers,
				"unsubscribed_users", r.UnsubscribedUsers, "tokens", r.Tokens, "matches", r.Matches, "webhook_events", r.WebhookEvents)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(every):
		}
	}
}
