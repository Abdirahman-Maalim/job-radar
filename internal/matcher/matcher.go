// Package matcher pairs open jobs with active users whose preferences fit them.
package matcher

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Abdirahman-Maalim/job-radar/internal/plan"
)

const (
	backlog   = 30 * 24 * time.Hour // a new user also gets matching jobs from the month before confirming
	maxJobAge = 30 * 24 * time.Hour // older jobs are never matched
)

type Matcher struct {
	pool  *pgxpool.Pool
	delay time.Duration
}

// New returns a Matcher. delay postpones delivery of new jobs for free-plan users
// (FREE_DELIVERY_DELAY, 12h in production); paid users always get them at once.
func New(pool *pgxpool.Pool, delay time.Duration) *Matcher {
	return &Matcher{pool: pool, delay: delay}
}

// Run records new matches and returns how many were added. It is safe to run
// repeatedly: the (user_id, job_id) primary key means each match is created once.
//
// One statement matches everyone. If a user deletes their account (or a job is removed)
// while it runs, the database refuses the match for the row that just went away and the
// whole statement fails; running it again no longer sees that row, so it is retried.
// (Locking the users' rows instead would need write access the matcher doesn't have.)
func (m *Matcher) Run(ctx context.Context) (int64, error) {
	var err error
	for attempt := 0; attempt < 3; attempt++ {
		var tag pgconn.CommandTag
		tag, err = m.pool.Exec(ctx, matchSQL, m.delay.Seconds(), backlog.Seconds(), maxJobAge.Seconds(),
			plan.FreeLanguagePairs, plan.PaidLanguagePairs)
		if err == nil {
			return tag.RowsAffected(), nil
		}
		if !deletedMeanwhile(err) {
			break
		}
	}
	return 0, fmt.Errorf("matcher: %w", err)
}

// deletedMeanwhile: a foreign-key violation, i.e. the user or job was deleted mid-run.
func deletedMeanwhile(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "23503"
}

const matchSQL = `
INSERT INTO job_matches (user_id, job_id, deliver_after)
SELECT u.id, j.id,
	CASE
		-- New job, posted after the user joined: at once on the paid plan, after the
		-- free plan's delay otherwise.
		WHEN j.first_seen_at >= u.confirmed_at
			THEN j.first_seen_at + CASE WHEN pl.paid THEN interval '0' ELSE make_interval(secs => $1) END
		-- Backlog from the last 15 days: in the welcome email, right away.
		WHEN j.first_seen_at >= u.confirmed_at - interval '15 days'
			THEN u.confirmed_at
		-- Older backlog (15–30 days), still open: a second email 12 hours later.
		ELSE u.confirmed_at + interval '12 hours'
	END
FROM users u
JOIN user_preferences p ON p.user_id = u.id
CROSS JOIN LATERAL (
	-- Paid while any subscription runs past now.
	SELECT coalesce(max(s.paid_until) > now(), false) AS paid
	FROM subscriptions s WHERE s.user_id = u.id
) pl
JOIN LATERAL (
	-- The user's languages without English: nearly every job mentions English.
	-- coalesce: a user whose only languages were English would get NULL here; '{}'
	-- says "no languages" plainly (it matches nothing, same as NULL, but not by accident).
	-- has_en: English is in one of their pairs, for English-only jobs (below).
	SELECT coalesce(array_agg(DISTINCT l) FILTER (WHERE l <> 'en'), '{}') AS langs,
	       coalesce(bool_or(l = 'en'), false) AS has_en
	FROM (
		-- The plan's number of pairs, oldest first. After a paid plan ends, the extra
		-- pairs stay saved but unused, and count again on upgrading.
		SELECT source_lang, target_lang FROM user_language_pairs
		WHERE user_id = u.id
		ORDER BY created_at, id
		LIMIT CASE WHEN pl.paid THEN $5::int ELSE $4::int END
	) lp
	CROSS JOIN LATERAL unnest(ARRAY[lp.source_lang, lp.target_lang]) AS l
) ul ON true
JOIN jobs j
	ON  j.closed_at IS NULL
	AND j.service_types && p.service_types
	AND (j.languages && ul.langs
	     -- English-only work (raters, evaluators, transcribers): only AI-training and
	     -- transcription jobs, only for people who chose that kind of work and have
	     -- English in a pair. English-only translation or interpreting is a classifier
	     -- miss (a language we don't know yet), never sent to everyone.
	     OR (j.languages = '{en}' AND ul.has_en
	         AND EXISTS (SELECT 1 FROM unnest(j.service_types) st
	                     WHERE st IN ('ai_training', 'transcription') AND st = ANY (p.service_types))))
	AND (j.work_mode = 'unknown' OR j.work_mode = ANY (p.work_modes))
	-- Freelance, full-time or part-time; a job that doesn't say is open to everyone.
	AND (cardinality(j.work_types) = 0 OR j.work_types && p.work_types)
	-- Where the job is. No known country means open to everyone (a region, "Remote", or
	-- a place we couldn't read), so nobody misses a job because of our parsing.
	AND (cardinality(j.countries) = 0
	     OR CASE WHEN j.work_mode IN ('onsite', 'hybrid')
	             -- Being there in person: their own country, and their city when they gave one.
	             THEN p.country = ANY (j.countries)
	                  AND (coalesce(p.city, '') = ''
	                       OR position(lower(p.city) IN lower(coalesce(j.location, ''))) > 0)
	             -- Remote (or not stated): their country, or a country they can work for.
	             ELSE j.countries && (ARRAY[p.country] || p.work_countries)
	        END)
	AND j.first_seen_at >= u.confirmed_at - make_interval(secs => $2)
	AND j.first_seen_at >= now() - make_interval(secs => $3)
WHERE u.status = 'active'
ON CONFLICT (user_id, job_id) DO NOTHING`
