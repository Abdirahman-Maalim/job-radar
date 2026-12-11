package scanner

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Abdirahman-Maalim/job-radar/internal/jobs"
)

// These tests need a migrated database, so they only run when both URLs are set:
// the owner sets up and cleans up, the scanner role does the work, exactly as in
// production. Locally: make test-integration. In CI: the migrations job.
func testPools(t *testing.T) (owner, scanner *pgxpool.Pool) {
	t.Helper()
	ownerURL, scannerURL := os.Getenv("TEST_OWNER_DATABASE_URL"), os.Getenv("TEST_SCANNER_DATABASE_URL")
	if ownerURL == "" || scannerURL == "" {
		t.Skip("set TEST_OWNER_DATABASE_URL and TEST_SCANNER_DATABASE_URL to run database tests")
	}
	ctx := context.Background()
	var err error
	if owner, err = pgxpool.New(ctx, ownerURL); err != nil {
		t.Fatal(err)
	}
	if scanner, err = pgxpool.New(ctx, scannerURL); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { owner.Close(); scanner.Close() })
	return owner, scanner
}

// testCompany creates a company that only this test uses, and removes it and its jobs after.
func testCompany(t *testing.T, owner *pgxpool.Pool) Company {
	t.Helper()
	ctx := context.Background()
	c := Company{Name: "TEST " + t.Name(), ATS: "greenhouse", Slug: "test-" + time.Now().Format("150405.000000")}
	if err := owner.QueryRow(ctx, `INSERT INTO companies (name, ats, ats_slug) VALUES ($1, $2, $3) RETURNING id`,
		c.Name, c.ATS, c.Slug).Scan(&c.ID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = owner.Exec(ctx, `DELETE FROM jobs WHERE company_id = $1`, c.ID)
		_, _ = owner.Exec(ctx, `DELETE FROM companies WHERE id = $1`, c.ID)
	})
	return c
}

func job(c Company, id, title string) jobs.Job {
	return jobs.Job{Source: "greenhouse", ExternalID: c.Slug + "-" + id, CompanyName: c.Name,
		URL: "https://example.com/jobs/" + id, Title: title, Location: "Remote", WorkMode: "remote"}
}

func TestSaveJobsKeepsPostingsWithTheSameTitle(t *testing.T) {
	owner, pool := testPools(t)
	c := testCompany(t, owner)
	store := NewStore(pool)
	ctx := context.Background()

	// Two different postings with the same title and location: both are real jobs.
	list := []jobs.Job{job(c, "1", "Freelance Translator"), job(c, "2", "Freelance Translator")}
	added, closed, _, err := store.SaveJobs(ctx, c, list)
	if err != nil {
		t.Fatal(err)
	}
	if added != 2 || closed != 0 {
		t.Fatalf("added=%d closed=%d, want 2 and 0", added, closed)
	}
	var urls int
	if err := owner.QueryRow(ctx, `SELECT count(DISTINCT url) FROM jobs WHERE company_id = $1`, c.ID).Scan(&urls); err != nil {
		t.Fatal(err)
	}
	if urls != 2 {
		t.Fatalf("stored %d distinct links, want 2", urls)
	}
}

func TestSaveJobsUpdatesClosesAndReopens(t *testing.T) {
	owner, pool := testPools(t)
	c := testCompany(t, owner)
	store := NewStore(pool)
	ctx := context.Background()

	if _, _, _, err := store.SaveJobs(ctx, c, []jobs.Job{job(c, "1", "Spanish Interpreter"), job(c, "2", "Somali Translator")}); err != nil {
		t.Fatal(err)
	}

	// Scan 2: job 1 was edited, job 2 is gone. Same rows, no new ones.
	edited := job(c, "1", "Spanish Medical Interpreter")
	added, closed, _, err := store.SaveJobs(ctx, c, []jobs.Job{edited})
	if err != nil {
		t.Fatal(err)
	}
	if added != 0 || closed != 1 {
		t.Fatalf("scan 2: added=%d closed=%d, want 0 and 1", added, closed)
	}
	var title string
	if err := owner.QueryRow(ctx, `SELECT title FROM jobs WHERE source = 'greenhouse' AND external_id = $1`,
		edited.ExternalID).Scan(&title); err != nil {
		t.Fatal(err)
	}
	if title != "Spanish Medical Interpreter" {
		t.Fatalf("title = %q: an employer's edit must reach the stored job", title)
	}

	// Scan 3: job 2 is listed again, so it reopens instead of becoming a new row.
	added, closed, _, err = store.SaveJobs(ctx, c, []jobs.Job{edited, job(c, "2", "Somali Translator")})
	if err != nil {
		t.Fatal(err)
	}
	var open, total int
	if err := owner.QueryRow(ctx, `SELECT count(*) FILTER (WHERE closed_at IS NULL), count(*) FROM jobs WHERE company_id = $1`,
		c.ID).Scan(&open, &total); err != nil {
		t.Fatal(err)
	}
	if added != 0 || closed != 0 || open != 2 || total != 2 {
		t.Fatalf("scan 3: added=%d closed=%d open=%d total=%d, want 0, 0, 2, 2", added, closed, open, total)
	}
}

func TestSaveJobsDoesNotTrustAScanThatLostMostJobs(t *testing.T) {
	owner, pool := testPools(t)
	c := testCompany(t, owner)
	store := NewStore(pool)
	ctx := context.Background()
	all := make([]jobs.Job, 20)
	for i := range all {
		all[i] = job(c, fmt.Sprint(i), fmt.Sprintf("Somali Interpreter %d", i))
	}
	open := func() (n int) {
		t.Helper()
		if err := owner.QueryRow(ctx, `SELECT count(*) FROM jobs WHERE company_id = $1 AND closed_at IS NULL`, c.ID).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if _, _, _, err := store.SaveJobs(ctx, c, all); err != nil {
		t.Fatal(err)
	}

	// A normal scan: 2 of 20 gone, they close.
	if _, closed, suspicious, err := store.SaveJobs(ctx, c, all[:18]); err != nil || closed != 2 || suspicious {
		t.Fatalf("2 gone: closed=%d suspicious=%v err=%v", closed, suspicious, err)
	}
	// A broken-looking scan: only 5 of 18 listed. Nothing closes yet.
	if _, closed, suspicious, err := store.SaveJobs(ctx, c, all[:5]); err != nil || closed != 0 || !suspicious || open() != 18 {
		t.Fatalf("13 gone at once: closed=%d suspicious=%v open=%d err=%v", closed, suspicious, open(), err)
	}
	// Still missing after the wait: now they really are gone.
	if _, err := owner.Exec(ctx, `UPDATE jobs SET last_seen_at = last_seen_at - interval '4 days'
		WHERE company_id = $1 AND closed_at IS NULL`, c.ID); err != nil {
		t.Fatal(err)
	}
	if _, closed, _, err := store.SaveJobs(ctx, c, all[:5]); err != nil || closed != 13 || open() != 5 {
		t.Fatalf("after the wait: closed=%d open=%d err=%v", closed, open(), err)
	}
}
