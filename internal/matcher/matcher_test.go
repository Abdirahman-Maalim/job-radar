package matcher

import (
	"context"
	"crypto/rand"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Database test: runs only when both URLs are set. The owner sets up and cleans up, the
// matcher role does the work. Its languages (zza, zzb, zzc) are made up, so the test
// never matches anyone else in a shared development database.
func testPools(t *testing.T) (owner, matcher *pgxpool.Pool) {
	t.Helper()
	ownerURL, matcherURL := os.Getenv("TEST_OWNER_DATABASE_URL"), os.Getenv("TEST_MATCHER_DATABASE_URL")
	if ownerURL == "" || matcherURL == "" {
		t.Skip("set TEST_OWNER_DATABASE_URL and TEST_MATCHER_DATABASE_URL to run database tests")
	}
	ctx := context.Background()
	var err error
	if owner, err = pgxpool.New(ctx, ownerURL); err != nil {
		t.Fatal(err)
	}
	if matcher, err = pgxpool.New(ctx, matcherURL); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { owner.Close(); matcher.Close() })
	return owner, matcher
}

func mustExec(t *testing.T, p *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	if _, err := p.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("%v\n%s", err, sql)
	}
}

// user creates an active user, confirmed an hour ago, with three pairs added in order.
func user(t *testing.T, owner *pgxpool.Pool, tag string, paid bool) string {
	t.Helper()
	ctx := context.Background()
	var id string
	email := strings.ToLower(tag) + "-" + time.Now().Format("150405.000000") + "@example.com"
	if err := owner.QueryRow(ctx, `
		INSERT INTO users (email, name, status, consent_version, confirmed_at)
		VALUES ($1, 'T', 'active', 'test', now() - interval '1 hour') RETURNING id`, email).Scan(&id); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { mustExec(t, owner, `DELETE FROM users WHERE id = $1`, id) })
	mustExec(t, owner, `INSERT INTO user_preferences (user_id, service_types, work_types, work_modes, country)
		VALUES ($1, '{interpreting}', '{freelance}', '{remote}', 'KE')`, id)
	for i, l := range []string{"zza", "zzb", "zzc"} {
		mustExec(t, owner, `INSERT INTO user_language_pairs (user_id, source_lang, target_lang, created_at)
			VALUES ($1, 'en', $2, now() - make_interval(mins => 10 - $3))`, id, l, i)
	}
	if paid {
		mustExec(t, owner, `INSERT INTO subscriptions (user_id, provider, provider_id, status, paid_until)
			VALUES ($1::uuid, 'manual', $1::text, 'active', now() + interval '30 days')`, id)
	}
	return id
}

// job creates an open interpreting job in one language, first seen just now.
func job(t *testing.T, owner *pgxpool.Pool, lang string) string {
	t.Helper()
	fp := make([]byte, 32)
	_, _ = rand.Read(fp)
	var id string
	if err := owner.QueryRow(context.Background(), `
		INSERT INTO jobs (company_name, source, external_id, url, title, fingerprint, languages, service_types, work_mode)
		VALUES ('Acme', 'greenhouse', $1, 'https://example.com/job', 'Interpreter', $2, ARRAY[$3], '{interpreting}', 'remote')
		RETURNING id`, "matcher-test-"+lang+"-"+time.Now().Format("150405.000000"), fp, lang).Scan(&id); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { mustExec(t, owner, `DELETE FROM jobs WHERE id = $1`, id) })
	return id
}

func TestPlansDecideDelayAndLanguagePairs(t *testing.T) {
	owner, pool := testPools(t)
	free := user(t, owner, "free", false)
	paid := user(t, owner, "paid", true)
	first := job(t, owner, "zza") // the users' first pair
	third := job(t, owner, "zzc") // their third pair: beyond the free plan's two

	const delay = 12 * time.Hour
	if _, err := New(pool, delay).Run(context.Background()); err != nil {
		t.Fatal(err)
	}

	got := map[string]time.Duration{} // user:job -> how long after the job was found
	rows, err := owner.Query(context.Background(), `
		SELECT m.user_id || ':' || m.job_id, extract(epoch FROM m.deliver_after - j.first_seen_at)
		FROM job_matches m JOIN jobs j ON j.id = m.job_id WHERE m.user_id = ANY($1)`, []string{free, paid})
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var k string
		var secs float64
		if err := rows.Scan(&k, &secs); err != nil {
			t.Fatal(err)
		}
		got[k] = time.Duration(secs * float64(time.Second))
	}

	want := map[string]time.Duration{
		free + ":" + first: delay, // free: matched, after the delay
		paid + ":" + first: 0,     // paid: at once
		paid + ":" + third: 0,     // paid: the third pair counts
	}
	if len(got) != len(want) {
		t.Fatalf("matches = %v, want %v (a free user's third pair must not match)", got, want)
	}
	for k, d := range want {
		if g, ok := got[k]; !ok || g < d-time.Second || g > d+time.Second {
			t.Errorf("%s: delay %v, want %v", k, g, d)
		}
	}
}
