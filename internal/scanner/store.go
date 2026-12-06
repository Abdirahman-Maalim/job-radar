// Package scanner runs the job sources and stores what they find.
package scanner

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Abdirahman-Maalim/job-radar/internal/jobs"
)

type Company struct {
	ID   string
	Name string
	ATS  string
	Slug string
}

type Store struct{ pool *pgxpool.Pool }

func NewStore(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

// ActiveCompanies lists the companies on ATS systems we have a source for.
func (s *Store) ActiveCompanies(ctx context.Context, ats []string) ([]Company, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, name, ats, ats_slug FROM companies
		WHERE active AND ats = ANY($1)
		ORDER BY name`, ats)
	if err != nil {
		return nil, fmt.Errorf("scanner: list companies: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Company])
}

// SaveJobs stores one company's complete, successful scan and closes jobs that disappeared.
func (s *Store) SaveJobs(ctx context.Context, c Company, list []jobs.Job) (added, closed int, err error) {
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		added, closed = 0, 0
		for _, j := range list {
			// DO NOTHING skips both kinds of duplicate: same posting (source, external_id)
			// and the same job seen on another source (fingerprint).
			tag, err := tx.Exec(ctx, `
				INSERT INTO jobs (company_id, company_name, source, external_id, url, title,
				                  location, description, fingerprint, work_mode, posted_at)
				VALUES ($1, $2, $3, $4, $5, $6, NULLIF($7, ''), NULLIF($8, ''), $9, $10, $11)
				ON CONFLICT DO NOTHING`,
				c.ID, j.CompanyName, j.Source, j.ExternalID, j.URL, j.Title,
				j.Location, j.Description, j.Fingerprint(), j.WorkMode, j.PostedAt)
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 1 {
				added++
				continue
			}
			if _, err := tx.Exec(ctx, `
				UPDATE jobs SET last_seen_at = now(), closed_at = NULL
				WHERE source = $1 AND external_id = $2`, j.Source, j.ExternalID); err != nil {
				return err
			}
		}
		// now() is fixed for the whole transaction, so every job seen above has
		// last_seen_at = now(); anything older is no longer listed and gets closed.
		tag, err := tx.Exec(ctx, `
			UPDATE jobs SET closed_at = now()
			WHERE company_id = $1 AND closed_at IS NULL AND last_seen_at < now()`, c.ID)
		if err != nil {
			return err
		}
		closed = int(tag.RowsAffected())
		return nil
	})
	if err != nil {
		return 0, 0, fmt.Errorf("scanner: save jobs for %s: %w", c.Name, err)
	}
	return added, closed, nil
}
