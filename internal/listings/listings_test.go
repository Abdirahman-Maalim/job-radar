package listings

import (
	"context"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Database test: the owner adds jobs, the app role reads them, as the api does.
func TestOpen(t *testing.T) {
	ownerURL, appURL := os.Getenv("TEST_OWNER_DATABASE_URL"), os.Getenv("TEST_APP_DATABASE_URL")
	if ownerURL == "" || appURL == "" {
		t.Skip("set TEST_OWNER_DATABASE_URL and TEST_APP_DATABASE_URL to run database tests")
	}
	ctx := context.Background()
	owner, err := pgxpool.New(ctx, ownerURL)
	if err != nil {
		t.Fatal(err)
	}
	defer owner.Close()
	app, err := pgxpool.New(ctx, appURL)
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()

	const company = "Listings Test Co"
	clean := func() { _, _ = owner.Exec(ctx, `DELETE FROM jobs WHERE company_name = $1`, company) }
	clean()
	defer clean()
	add := func(title, source, languages, age string, closed bool) {
		t.Helper()
		_, err := owner.Exec(ctx, `
            INSERT INTO jobs (company_name, source, external_id, url, title, fingerprint, languages, first_seen_at, closed_at)
            VALUES ($1, $2, 'listings-test-' || $3, 'https://example.com/1', $3, sha256(convert_to($3, 'UTF8')), $4::text[],
                    now() - $5::interval, CASE WHEN $6 THEN now() END)`, company, source, title, languages, age, closed)
		if err != nil {
			t.Fatal(err)
		}
	}
	add("older", "lever", "{so,en}", "3 days", false)
	add("newer", "lever", "{so}", "2 days", false)
	add("too new", "lever", "{so}", "1 hour", false)
	add("closed", "lever", "{so}", "3 days", true)
	add("no language", "lever", "{}", "3 days", false)
	add("from jooble", "jooble", "{so}", "3 days", false)
	add("from adzuna", "adzuna", "{so}", "3 days", false)

	titles := func(delay time.Duration) []string {
		t.Helper()
		list, err := Open(ctx, app, delay)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, j := range list {
			if j.Company == company {
				out = append(out, j.Title)
			}
		}
		return out
	}
	if got := titles(24 * time.Hour); !slices.Equal(got, []string{"newer", "older"}) {
		t.Errorf("after a day: %q", got)
	}
	if got := titles(0); !slices.Equal(got, []string{"too new", "newer", "older"}) {
		t.Errorf("without a delay: %q", got)
	}
}
