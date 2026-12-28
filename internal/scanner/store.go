// Package scanner runs the job sources and stores what they find.
package scanner

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Abdirahman-Maalim/job-radar/internal/jobs"
)

type Company struct {
	ID        string
	Name      string
	ATS       string
	Slug      string
	ScannedAt *time.Time // last finished scan; nil if never
}

// Job boards (Jooble, Adzuna) list many employers' jobs, often ones we also read from the
// employer's own careers system. Their jobs are treated a little differently: see SaveJobs.
var boardSources = []string{"jooble", "adzuna"}

func isBoard(ats string) bool { return slices.Contains(boardSources, ats) }

// BoardCloseAfter: a board's search shows only its best matches, so a job missing from
// one scan isn't gone. Board jobs close once they haven't been listed for this long.
var BoardCloseAfter = 7 * 24 * time.Hour

type Store struct{ pool *pgxpool.Pool }

func NewStore(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

// ActiveCompanies lists the companies on ATS systems we have a source for.
func (s *Store) ActiveCompanies(ctx context.Context, ats []string) ([]Company, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, name, ats, ats_slug, scanned_at FROM companies
		WHERE active AND ats = ANY($1)
		ORDER BY name`, ats)
	if err != nil {
		return nil, fmt.Errorf("scanner: list companies: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Company])
}

// SaveJobs stores the language jobs of one company's complete, successful scan and closes jobs that disappeared.
// A job is one posting on one source, (source, external_id): a new posting is added, and
// a known one gets its current title, link, text and classification, so an employer's
// edits reach the next alert. Two postings with the same title and place are two jobs.
func (s *Store) SaveJobs(ctx context.Context, c Company, list []jobs.Job) (added, closed int, suspicious bool, err error) {
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		added, closed = 0, 0
		board := isBoard(c.ATS)
		for _, j := range list {
			if board {
				// The same job from the employer's own careers system, or already from
				// another board: keep that one, so nobody gets it twice.
				var twin bool
				if err := tx.QueryRow(ctx, `
					SELECT EXISTS (SELECT 1 FROM jobs WHERE fingerprint = $1 AND closed_at IS NULL
					                 AND NOT (source = $2 AND external_id = $3))`,
					j.Fingerprint(), j.Source, j.ExternalID).Scan(&twin); err != nil {
					return err
				}
				if twin {
					continue
				}
			}
			// xmax = 0 only on a row this statement inserted, so it tells new from updated.
			var inserted bool
			if err := tx.QueryRow(ctx, `
				INSERT INTO jobs (company_id, company_name, source, external_id, url, title,
				                  location, description, fingerprint, work_mode, posted_at,
				                  languages, service_types, countries, employment_type, work_types)
				VALUES ($1, $2, $3, $4, $5, $6, NULLIF($7, ''), NULLIF($8, ''), $9, $10, $11, $12, $13, $14,
				        NULLIF($15, ''), $16)
				ON CONFLICT (source, external_id) DO UPDATE SET
					company_id    = EXCLUDED.company_id,
					company_name  = EXCLUDED.company_name,
					url           = EXCLUDED.url,
					title         = EXCLUDED.title,
					location      = EXCLUDED.location,
					-- The stored text again when it's the same, so Postgres doesn't write it anew
					-- every hour: each write also goes to the backups.
					description   = CASE WHEN jobs.description IS NOT DISTINCT FROM EXCLUDED.description
					                     THEN jobs.description ELSE EXCLUDED.description END,
					fingerprint   = EXCLUDED.fingerprint,
					work_mode     = EXCLUDED.work_mode,
					-- The earliest date seen: Workday's "30+ Days Ago" must not creep forward.
					posted_at     = least(EXCLUDED.posted_at, jobs.posted_at),
					languages     = EXCLUDED.languages,
					service_types = EXCLUDED.service_types,
					countries     = EXCLUDED.countries,
					employment_type = EXCLUDED.employment_type,
					work_types    = EXCLUDED.work_types,
					last_seen_at  = now(),
					closed_at     = NULL
				RETURNING xmax = 0`,
				c.ID, j.CompanyName, j.Source, j.ExternalID, j.URL, j.Title,
				j.Location, j.Description, j.Fingerprint(), j.WorkMode, j.PostedAt,
				nonNil(j.Languages), nonNil(j.ServiceTypes), nonNil(j.Countries),
				j.EmploymentType, nonNil(j.WorkTypes)).Scan(&inserted); err != nil {
				return err
			}
			if inserted {
				added++
			}
		}
		if board {
			tag, err := tx.Exec(ctx, `
				UPDATE jobs SET closed_at = now()
				WHERE company_id = $1 AND closed_at IS NULL
				  AND last_seen_at < now() - make_interval(secs => $2)`, c.ID, BoardCloseAfter.Seconds())
			if err != nil {
				return err
			}
			closed = int(tag.RowsAffected())
			return nil
		}
		// A job a board found first now shows up on the employer's own system: keep this
		// one (the direct link) and close the board's copy.
		fps := make([][]byte, len(list))
		for i, j := range list {
			fps[i] = j.Fingerprint()
		}
		if _, err := tx.Exec(ctx, `
			UPDATE jobs SET closed_at = now()
			WHERE source = ANY($1) AND closed_at IS NULL AND fingerprint = ANY($2)`, boardSources, fps); err != nil {
			return err
		}

		// Other work, stored before the scanner kept only language jobs: it must not count
		// as missing below.
		if _, err := tx.Exec(ctx, `
			UPDATE jobs SET closed_at = now()
			WHERE company_id = $1 AND closed_at IS NULL AND service_types = '{}'`, c.ID); err != nil {
			return err
		}

		// now() is fixed for the whole transaction, so every job seen above has
		// last_seen_at = now(); anything older is no longer listed and gets closed.
		//
		// Unless most of the company's open jobs vanished at once: that is more often a
		// source changing its pages, cutting a list short or answering half a list with
		// 200 than a real mass closure. Then they stay open for MassCloseWait; if they're
		// still missing after that, they close like any other.
		var open, missing int
		if err := tx.QueryRow(ctx, `
			SELECT count(*), count(*) FILTER (WHERE last_seen_at < now())
			FROM jobs WHERE company_id = $1 AND closed_at IS NULL`, c.ID).Scan(&open, &missing); err != nil {
			return err
		}
		suspicious = open >= massCloseMinOpen && missing*2 > open
		tag, err := tx.Exec(ctx, `
			UPDATE jobs SET closed_at = now()
			WHERE company_id = $1 AND closed_at IS NULL AND last_seen_at < now()
			  AND (NOT $2 OR last_seen_at < now() - make_interval(secs => $3))`,
			c.ID, suspicious, MassCloseWait.Seconds())
		if err != nil {
			return err
		}
		closed = int(tag.RowsAffected())
		return nil
	})
	if err != nil {
		return 0, 0, false, fmt.Errorf("scanner: save jobs for %s: %w", c.Name, err)
	}
	return added, closed, suspicious, nil
}

// A scan that drops more than half of a company's open jobs (when it has at least
// massCloseMinOpen) leaves them open for MassCloseWait before closing them.
const massCloseMinOpen = 10

var MassCloseWait = 3 * 24 * time.Hour

// MarkScanned records a finished scan, so boards are scanned only as often as their
// request limits allow.
func (s *Store) MarkScanned(ctx context.Context, companyID string) error {
	_, err := s.pool.Exec(ctx, `UPDATE companies SET scanned_at = now() WHERE id = $1`, companyID)
	return err
}

// reclassifyPage is how many jobs Reclassify reads and updates per round trip.
const reclassifyPage = 500

// Reclassify re-runs fn over every stored job and saves the jobs whose result changed.
// Run it whenever the classifier rules improve. It works through the table in pages
// ordered by id (keyset pagination), so memory stays flat however many jobs there are,
// and it sends each page's updates in one batch instead of one round trip per job.
func (s *Store) Reclassify(ctx context.Context, fn func(jobs.Job) jobs.Job) (changed int, err error) {
	type stored struct {
		ID, Title, Location, Description, WorkMode, EmploymentType string
		Languages, ServiceTypes, Countries, WorkTypes              []string
	}
	lastID := "00000000-0000-0000-0000-000000000000"
	for {
		rows, err := s.pool.Query(ctx, `
			SELECT id, title, coalesce(location, ''), coalesce(description, ''),
			       work_mode, coalesce(employment_type, ''), languages, service_types, countries, work_types
			FROM jobs
			WHERE id > $1
			ORDER BY id
			LIMIT $2`, lastID, reclassifyPage)
		if err != nil {
			return changed, fmt.Errorf("scanner: load jobs: %w", err)
		}
		page, err := pgx.CollectRows(rows, pgx.RowToStructByPos[stored])
		if err != nil {
			return changed, fmt.Errorf("scanner: read jobs: %w", err)
		}

		batch := &pgx.Batch{}
		for _, r := range page {
			got := fn(jobs.Job{Title: r.Title, Location: r.Location, Description: r.Description,
				WorkMode: r.WorkMode, EmploymentType: r.EmploymentType})
			if got.WorkMode == r.WorkMode && slices.Equal(got.Languages, r.Languages) &&
				slices.Equal(got.ServiceTypes, r.ServiceTypes) && slices.Equal(nonNil(got.Countries), r.Countries) &&
				slices.Equal(nonNil(got.WorkTypes), r.WorkTypes) {
				continue
			}
			batch.Queue(`UPDATE jobs SET languages = $2, service_types = $3, work_mode = $4, countries = $5,
				work_types = $6 WHERE id = $1`,
				r.ID, nonNil(got.Languages), nonNil(got.ServiceTypes), got.WorkMode, nonNil(got.Countries),
				nonNil(got.WorkTypes))
		}
		if batch.Len() > 0 {
			// Close reads every result and returns the first error.
			if err := s.pool.SendBatch(ctx, batch).Close(); err != nil {
				return changed, fmt.Errorf("scanner: update jobs: %w", err)
			}
			changed += batch.Len()
		}
		if len(page) < reclassifyPage {
			return changed, nil
		}
		lastID = page[len(page)-1].ID
	}
}

// nonNil turns a nil slice into an empty one: the array columns are NOT NULL.
func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
