// Package matcher pairs open jobs with active users whose preferences fit them.
package matcher

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	backlog   = 7 * 24 * time.Hour  // a new user also gets matching jobs from the week before confirming
	maxJobAge = 30 * 24 * time.Hour // older jobs are never matched
)

type Matcher struct {
	pool  *pgxpool.Pool
	delay time.Duration
}

// New returns a Matcher. delay postpones delivery (0 = instant). When paid plans
// arrive, free users get a delay and paid users get 0.
func New(pool *pgxpool.Pool, delay time.Duration) *Matcher {
	return &Matcher{pool: pool, delay: delay}
}

// Run records new matches and returns how many were added. It is safe to run
// repeatedly: the (user_id, job_id) primary key means each match is created once.
func (m *Matcher) Run(ctx context.Context) (int64, error) {
	tag, err := m.pool.Exec(ctx, matchSQL, m.delay.Seconds(), backlog.Seconds(), maxJobAge.Seconds())
	if err != nil {
		return 0, fmt.Errorf("matcher: %w", err)
	}
	return tag.RowsAffected(), nil
}

const matchSQL = `
INSERT INTO job_matches (user_id, job_id, deliver_after)
SELECT u.id, j.id, j.first_seen_at + make_interval(secs => $1)
FROM users u
JOIN user_preferences p ON p.user_id = u.id
JOIN LATERAL (
	-- The user's languages without English: nearly every job mentions English.
	SELECT array_agg(DISTINCT l) AS langs
	FROM user_language_pairs lp
	CROSS JOIN LATERAL unnest(ARRAY[lp.source_lang, lp.target_lang]) AS l
	WHERE lp.user_id = u.id AND l <> 'en'
) ul ON true
JOIN jobs j
	ON  j.closed_at IS NULL
	AND j.service_types && p.service_types
	AND j.languages && ul.langs
	AND (j.work_mode = 'unknown' OR j.work_mode = ANY (p.work_modes))
	AND j.first_seen_at >= u.confirmed_at - make_interval(secs => $2)
	AND j.first_seen_at >= now() - make_interval(secs => $3)
WHERE u.status = 'active'
ON CONFLICT (user_id, job_id) DO NOTHING`
