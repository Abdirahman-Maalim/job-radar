// Package listings reads the open jobs shown on the public pages.
package listings

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Job is one open job, as the public may see it.
type Job struct {
	Title, Company, Location, WorkMode, URL string
	ServiceTypes, Languages                 []string
	PostedAt                                *time.Time
	FirstSeenAt                             time.Time
}

// maxJobs bounds one read, so the pages can't outgrow the program's memory.
const maxJobs = 10000

// Jobs from job boards are left out: Jooble and Adzuna allow them in email alerts, and
// haven't said yes to public pages.
const openSQL = `
SELECT title, company_name, coalesce(location, ''), work_mode, url, service_types, languages, posted_at, first_seen_at
FROM jobs
WHERE closed_at IS NULL
  AND source NOT IN ('jooble', 'adzuna')
  AND languages <> '{}'
  AND first_seen_at <= now() - make_interval(secs => $1)
ORDER BY coalesce(posted_at, first_seen_at) DESC, id
LIMIT $2`

// Open returns the open jobs first seen at least delay ago, newest first. The delay keeps
// new jobs for subscribers before everyone sees them.
func Open(ctx context.Context, pool *pgxpool.Pool, delay time.Duration) ([]Job, error) {
	rows, err := pool.Query(ctx, openSQL, delay.Seconds(), maxJobs)
	if err != nil {
		return nil, fmt.Errorf("listings: %w", err)
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Job, error) {
		var j Job
		err := r.Scan(&j.Title, &j.Company, &j.Location, &j.WorkMode, &j.URL, &j.ServiceTypes, &j.Languages, &j.PostedAt, &j.FirstSeenAt)
		return j, err
	})
	if err != nil {
		return nil, fmt.Errorf("listings: %w", err)
	}
	return list, nil
}
