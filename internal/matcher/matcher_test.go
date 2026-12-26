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
	return userAt(t, owner, tag, paid, "KE", "", []string{"remote"}, nil)
}

// userAt is user with a chosen country, city, work modes and remote-work countries.
func userAt(t *testing.T, owner *pgxpool.Pool, tag string, paid bool, country, city string, modes, workCountries []string) string {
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
	if workCountries == nil {
		workCountries = []string{}
	}
	mustExec(t, owner, `INSERT INTO user_preferences (user_id, service_types, work_types, work_modes, country, city, work_countries)
		VALUES ($1, '{interpreting}', '{freelance}', $2, $3, nullif($4, ''), $5)`, id, modes, country, city, workCountries)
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
	return jobAt(t, owner, lang, "remote", "", nil)
}

// jobAt is job with a chosen work mode, location and countries.
func jobAt(t *testing.T, owner *pgxpool.Pool, lang, mode, location string, countries []string) string {
	t.Helper()
	if countries == nil {
		countries = []string{} // the column is NOT NULL; nil would be sent as NULL
	}
	fp := make([]byte, 32)
	_, _ = rand.Read(fp)
	var id string
	if err := owner.QueryRow(context.Background(), `
		INSERT INTO jobs (company_name, source, external_id, url, title, fingerprint, languages, service_types,
		                  work_mode, location, countries)
		VALUES ('Acme', 'greenhouse', $1, 'https://example.com/job', 'Interpreter', $2, ARRAY[$3], '{interpreting}',
		        $4, nullif($5, ''), $6)
		RETURNING id`, "matcher-test-"+lang+"-"+time.Now().Format("150405.000000000"), fp, lang, mode, location, countries).Scan(&id); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { mustExec(t, owner, `DELETE FROM jobs WHERE id = $1`, id) })
	return id
}

// matched lists "user:job" for every match the test's users got.
func matched(t *testing.T, owner *pgxpool.Pool, users ...string) map[string]bool {
	t.Helper()
	rows, err := owner.Query(context.Background(),
		`SELECT user_id || ':' || job_id FROM job_matches WHERE user_id = ANY($1)`, users)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			t.Fatal(err)
		}
		got[k] = true
	}
	return got
}

func TestLocationDecidesMatches(t *testing.T) {
	owner, pool := testPools(t)
	// A works remotely from Kenya and can also work for US clients.
	a := userAt(t, owner, "remote", false, "KE", "", []string{"remote"}, []string{"US"})
	// B is in Nairobi and takes on-site and remote work, for Kenya only.
	b := userAt(t, owner, "nairobi", false, "KE", "Nairobi", []string{"onsite", "remote"}, nil)

	anywhere := jobAt(t, owner, "zza", "remote", "Remote", nil)
	usRemote := jobAt(t, owner, "zza", "remote", "Remote - US", []string{"US"})
	nairobi := jobAt(t, owner, "zza", "onsite", "Nairobi, Kenya", []string{"KE"})
	mombasa := jobAt(t, owner, "zza", "onsite", "Mombasa, Kenya", []string{"KE"})
	seattle := jobAt(t, owner, "zza", "unknown", "Seattle, WA, USA", []string{"US"})
	london := jobAt(t, owner, "zza", "onsite", "London, United Kingdom", []string{"GB"})

	if _, err := New(pool, 0).Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	got := matched(t, owner, a, b)
	want := map[string]bool{
		a + ":" + anywhere: true, b + ":" + anywhere: true, // open to everyone
		a + ":" + usRemote: true, // B can't work for the US
		b + ":" + nairobi:  true, // A doesn't do on-site work
		a + ":" + seattle:  true, // mode not stated: treated like remote, so country rules
	}
	for k := range want {
		if !got[k] {
			t.Errorf("missing match %s", name(k, a, b, anywhere, usRemote, nairobi, mombasa, seattle, london))
		}
	}
	for k := range got {
		if !want[k] {
			t.Errorf("unexpected match %s", name(k, a, b, anywhere, usRemote, nairobi, mombasa, seattle, london))
		}
	}
}

func TestWorkTypesDecideMatches(t *testing.T) {
	owner, pool := testPools(t)
	u := user(t, owner, "freelancer", false) // signed up for freelance work only
	open := job(t, owner, "zza")             // doesn't say: open to everyone
	fullTime := job(t, owner, "zza")
	either := job(t, owner, "zza")
	mustExec(t, owner, `UPDATE jobs SET work_types = '{full_time}' WHERE id = $1`, fullTime)
	mustExec(t, owner, `UPDATE jobs SET work_types = '{freelance,full_time}' WHERE id = $1`, either)

	if _, err := New(pool, 0).Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	got := matched(t, owner, u)
	if !got[u+":"+open] || !got[u+":"+either] || got[u+":"+fullTime] || len(got) != 2 {
		t.Fatalf("matches = %v; want the open and the freelance-or-full-time job, not the full-time one", got)
	}
}

// name turns "uuid:uuid" into "A:nairobi" for readable failures.
func name(k string, ids ...string) string {
	labels := []string{"A", "B", "anywhere", "usRemote", "nairobi", "mombasa", "seattle", "london"}
	for i, id := range ids {
		k = strings.ReplaceAll(k, id, labels[i])
	}
	return k
}

func TestPlansDecideDelayAndLanguagePairs(t *testing.T) {
	owner, pool := testPools(t)
	free := user(t, owner, "free", false)
	paid := user(t, owner, "paid", true)
	first := job(t, owner, "zza")  // the users' first pair
	second := job(t, owner, "zzb") // their second pair: beyond the free plan's one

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
		free + ":" + first:  delay, // free: matched, after the delay
		paid + ":" + first:  0,     // paid: at once
		paid + ":" + second: 0,     // paid: the second pair counts
	}
	if len(got) != len(want) {
		t.Fatalf("matches = %v, want %v (a free user's second pair must not match)", got, want)
	}
	for k, d := range want {
		if g, ok := got[k]; !ok || g < d-time.Second || g > d+time.Second {
			t.Errorf("%s: delay %v, want %v", k, g, d)
		}
	}
}

// englishJob is an English-only job of the given service type, for country ZZ only, so it
// can't match anyone outside this test in a shared database.
func englishJob(t *testing.T, owner *pgxpool.Pool, service string) string {
	t.Helper()
	fp := make([]byte, 32)
	_, _ = rand.Read(fp)
	var id string
	if err := owner.QueryRow(context.Background(), `
		INSERT INTO jobs (company_name, source, external_id, url, title, fingerprint, languages, service_types,
		                  work_mode, countries)
		VALUES ('Acme', 'greenhouse', $1, 'https://example.com/job', 'Rater - English (ZZ)', $2, '{en}', ARRAY[$3],
		        'remote', '{ZZ}')
		RETURNING id`, "matcher-test-en-"+service+"-"+time.Now().Format("150405.000000000"), fp, service).Scan(&id); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { mustExec(t, owner, `DELETE FROM jobs WHERE id = $1`, id) })
	return id
}

func TestEnglishOnlyJobsGoOnlyToThoseWhoChoseThatWork(t *testing.T) {
	owner, pool := testPools(t)
	// rater: AI training ticked, English in a pair. interp: interpreting only.
	rater := userAt(t, owner, "rater", false, "ZZ", "", []string{"remote"}, nil)
	mustExec(t, owner, `UPDATE user_preferences SET service_types = '{interpreting,ai_training}' WHERE user_id = $1`, rater)
	interp := userAt(t, owner, "interp", false, "ZZ", "", []string{"remote"}, nil)
	// noEnglish: AI training ticked, but no English in any pair.
	noEnglish := userAt(t, owner, "noenglish", false, "ZZ", "", []string{"remote"}, nil)
	mustExec(t, owner, `UPDATE user_preferences SET service_types = '{ai_training}' WHERE user_id = $1`, noEnglish)
	mustExec(t, owner, `UPDATE user_language_pairs SET source_lang = 'zzd' WHERE user_id = $1`, noEnglish)

	rating := englishJob(t, owner, "ai_training")
	translation := englishJob(t, owner, "translation")
	if _, err := New(pool, 0).Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	got := matched(t, owner, rater, interp, noEnglish)
	if !got[rater+":"+rating] {
		t.Error("the rater didn't get the English rating job")
	}
	if len(got) != 1 {
		t.Errorf("want only that one match, got %d (an English-only translation job must reach nobody: %v)",
			len(got), got[rater+":"+translation])
	}
}

// A user deleting their account while the matcher runs must not fail the round. The
// delete is held open in a transaction, so the matcher still sees the user, then has to
// wait on them, and finds them gone when the delete commits.
func TestAccountDeletedDuringARunDoesNotFailIt(t *testing.T) {
	owner, pool := testPools(t)
	ctx := context.Background()
	gone := user(t, owner, "gone", false)
	stays := user(t, owner, "stays", false)
	j := job(t, owner, "zza")

	tx, err := owner.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `DELETE FROM users WHERE id = $1`, gone); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := New(pool, 0).Run(ctx)
		done <- err
	}()
	time.Sleep(300 * time.Millisecond) // let the matcher reach the deleted user and wait on it
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("the run failed: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the run did not finish")
	}
	if got := matched(t, owner, stays); !got[stays+":"+j] {
		t.Error("the user who stayed didn't get the job")
	}
}
