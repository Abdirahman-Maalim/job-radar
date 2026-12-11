package notifier

import (
	"context"
	"crypto/rand"
	"errors"
	"io"
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Abdirahman-Maalim/job-radar/internal/mail"
)

// These tests need a migrated database, so they only run when both URLs are set:
// the owner sets up and cleans up, the notifier role does the work, as in production.
// They call notifyUser for their own users only, so they never email anyone else in a
// shared development database. Locally: make test-integration. In CI: the migrations job.
func testPools(t *testing.T) (owner, notifier *pgxpool.Pool) {
	t.Helper()
	ownerURL, notifierURL := os.Getenv("TEST_OWNER_DATABASE_URL"), os.Getenv("TEST_NOTIFIER_DATABASE_URL")
	if ownerURL == "" || notifierURL == "" {
		t.Skip("set TEST_OWNER_DATABASE_URL and TEST_NOTIFIER_DATABASE_URL to run database tests")
	}
	ctx := context.Background()
	var err error
	if owner, err = pgxpool.New(ctx, ownerURL); err != nil {
		t.Fatal(err)
	}
	if notifier, err = pgxpool.New(ctx, notifierURL); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { owner.Close(); notifier.Close() })
	return owner, notifier
}

// testUser creates an active user with one due match, and removes everything after.
func testUser(t *testing.T, owner *pgxpool.Pool) (userID string) {
	t.Helper()
	ctx := context.Background()
	tag := strings.ToLower(strings.NewReplacer("/", "-", "_", "-").Replace(t.Name())) + "-" + time.Now().Format("150405.000000")
	if err := owner.QueryRow(ctx, `
		INSERT INTO users (email, name, status, consent_version, confirmed_at)
		VALUES ($1, 'Test', 'active', 'test', now()) RETURNING id`, tag+"@example.com").Scan(&userID); err != nil {
		t.Fatal(err)
	}
	fp := make([]byte, 32)
	_, _ = rand.Read(fp)
	var jobID string
	if err := owner.QueryRow(ctx, `
		INSERT INTO jobs (company_name, source, external_id, url, title, fingerprint, languages, service_types, work_mode)
		VALUES ('Acme', 'greenhouse', $1, 'https://example.com/job', 'Somali Interpreter', $2, '{so}', '{interpreting}', 'remote')
		RETURNING id`, tag, fp).Scan(&jobID); err != nil {
		t.Fatal(err)
	}
	if _, err := owner.Exec(ctx, `
		INSERT INTO user_preferences (user_id, service_types, work_types, work_modes, country)
		VALUES ($1, '{interpreting}', '{freelance}', '{remote}', 'KE')`, userID); err != nil {
		t.Fatal(err)
	}
	if _, err := owner.Exec(ctx, `INSERT INTO job_matches (user_id, job_id) VALUES ($1, $2)`, userID, jobID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = owner.Exec(ctx, `DELETE FROM users WHERE id = $1`, userID) // cascades to preferences and matches
		_, _ = owner.Exec(ctx, `DELETE FROM jobs WHERE id = $1`, jobID)
	})
	return userID
}

type fakeMailer struct {
	send func(ctx context.Context, msg mail.Message) error
	sent []mail.Message
}

func (f *fakeMailer) Send(ctx context.Context, msg mail.Message) error {
	if f.send != nil {
		if err := f.send(ctx, msg); err != nil {
			return err
		}
	}
	f.sent = append(f.sent, msg)
	return nil
}

func newNotifier(pool *pgxpool.Pool, m Mailer) *Notifier {
	return &Notifier{Pool: pool, Mailer: m, Secret: make([]byte, 32), BaseURL: "https://example.com", SiteName: "TestJobs",
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil))}
}

func userState(t *testing.T, owner *pgxpool.Pool, userID string) (unsent, failures int, leased bool) {
	t.Helper()
	if err := owner.QueryRow(context.Background(), `
		SELECT (SELECT count(*) FROM job_matches WHERE user_id = u.id AND sent_at IS NULL),
		       u.notify_failures, u.notify_lease_until IS NOT NULL
		FROM users u WHERE u.id = $1`, userID).Scan(&unsent, &failures, &leased); err != nil {
		t.Fatal(err)
	}
	return unsent, failures, leased
}

func TestNotifyUserSendsOnceAndRecordsIt(t *testing.T) {
	owner, pool := testPools(t)
	userID := testUser(t, owner)
	m := &fakeMailer{}
	n := newNotifier(pool, m)
	ctx := context.Background()

	if ok, err := n.notifyUser(ctx, userID); !ok || err != nil {
		t.Fatalf("first send: ok=%v err=%v", ok, err)
	}
	if ok, err := n.notifyUser(ctx, userID); ok || err != nil {
		t.Fatalf("second send: ok=%v err=%v, want nothing to send", ok, err)
	}
	if len(m.sent) != 1 {
		t.Fatalf("sent %d emails, want 1", len(m.sent))
	}
	if unsent, failures, leased := userState(t, owner, userID); unsent != 0 || failures != 0 || leased {
		t.Fatalf("unsent=%d failures=%d leased=%v, want 0, 0, false", unsent, failures, leased)
	}
}

func TestUnsubscribeIsNotBlockedWhileSending(t *testing.T) {
	owner, pool := testPools(t)
	userID := testUser(t, owner)
	// While the email is "being sent", the user unsubscribes. With a row lock held over
	// the send (the old design), this UPDATE would wait until the send finished.
	m := &fakeMailer{send: func(ctx context.Context, _ mail.Message) error {
		uctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		_, err := owner.Exec(uctx, `UPDATE users SET status = 'unsubscribed' WHERE id = $1`, userID)
		return err
	}}
	if ok, err := newNotifier(pool, m).notifyUser(context.Background(), userID); !ok || err != nil {
		t.Fatalf("ok=%v err=%v: the unsubscribe had to wait for the send", ok, err)
	}
}

func TestFailedSendIsCountedAndReleased(t *testing.T) {
	owner, pool := testPools(t)
	userID := testUser(t, owner)
	m := &fakeMailer{send: func(context.Context, mail.Message) error { return errors.New("smtp: 451 try later") }}
	if ok, err := newNotifier(pool, m).notifyUser(context.Background(), userID); ok || err == nil {
		t.Fatalf("ok=%v err=%v, want a send error", ok, err)
	}
	// The match stays unsent for the next round, and the lease is released right away.
	if unsent, failures, leased := userState(t, owner, userID); unsent != 1 || failures != 1 || leased {
		t.Fatalf("unsent=%d failures=%d leased=%v, want 1, 1, false", unsent, failures, leased)
	}
}

func TestLeasedUserIsSkipped(t *testing.T) {
	owner, pool := testPools(t)
	userID := testUser(t, owner)
	// Another notifier copy holds this user.
	if _, err := owner.Exec(context.Background(),
		`UPDATE users SET notify_lease_until = now() + interval '1 minute' WHERE id = $1`, userID); err != nil {
		t.Fatal(err)
	}
	m := &fakeMailer{}
	if ok, err := newNotifier(pool, m).notifyUser(context.Background(), userID); ok || err != nil || len(m.sent) != 0 {
		t.Fatalf("ok=%v err=%v sent=%d: a leased user must be skipped", ok, err, len(m.sent))
	}
}

func TestUpgradeSkipsTheFreeDelay(t *testing.T) {
	owner, pool := testPools(t)
	userID := testUser(t, owner)
	ctx := context.Background()
	// The match waits 12 hours for a free user...
	if _, err := owner.Exec(ctx, `UPDATE job_matches SET deliver_after = now() + interval '12 hours' WHERE user_id = $1`, userID); err != nil {
		t.Fatal(err)
	}
	m := &fakeMailer{}
	if ok, err := newNotifier(pool, m).notifyUser(ctx, userID); ok || err != nil {
		t.Fatalf("free user, not yet due: ok=%v err=%v", ok, err)
	}
	// ...and goes out at once after an upgrade.
	if _, err := owner.Exec(ctx, `INSERT INTO subscriptions (user_id, provider, provider_id, status, paid_until)
		VALUES ($1::uuid, 'manual', $1::text, 'active', now() + interval '30 days')`, userID); err != nil {
		t.Fatal(err)
	}
	if ok, err := newNotifier(pool, m).notifyUser(ctx, userID); !ok || err != nil || len(m.sent) != 1 {
		t.Fatalf("after upgrade: ok=%v err=%v sent=%d", ok, err, len(m.sent))
	}
}

func TestRenewalReminderOncePerPaidPeriod(t *testing.T) {
	owner, pool := testPools(t)
	ctx := context.Background()
	id := testUser(t, owner) // lives in Kenya
	m := &fakeMailer{}
	n := newNotifier(pool, m)
	pay := func(ref string, until time.Duration) {
		t.Helper()
		if _, err := owner.Exec(ctx, `
			INSERT INTO subscriptions (user_id, provider, provider_id, status, paid_until)
			VALUES ($1, 'paystack', $2, 'success', now() + make_interval(secs => $3))`,
			id, ref+"-"+id, until.Seconds()); err != nil {
			t.Fatal(err)
		}
	}
	remind := func() int {
		t.Helper()
		sent, failed, err := n.remind(ctx, &id)
		if err != nil || failed != 0 {
			t.Fatalf("remind: %v, %d failed", err, failed)
		}
		return sent
	}

	pay("a", 10*24*time.Hour) // plenty of time left: nothing yet
	if got := remind(); got != 0 {
		t.Fatalf("10 days left: %d reminders", got)
	}
	if _, err := owner.Exec(ctx, `UPDATE subscriptions SET paid_until = now() + interval '2 days' WHERE user_id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if got := remind(); got != 1 {
		t.Fatalf("2 days left: %d reminders", got)
	}
	msg := m.sent[0]
	if !strings.Contains(msg.Subject, "end on") || !strings.Contains(msg.Body, "M-Pesa") ||
		!strings.Contains(msg.HTML, "M-Pesa") || !strings.Contains(msg.Body, "/manage#token=") {
		t.Fatalf("reminder: %q\n%s", msg.Subject, msg.Body)
	}
	if got := remind(); got != 0 {
		t.Fatal("reminded twice for the same period")
	}
	// Paying again moves the end date; that period gets its own reminder when it's near.
	pay("b", 2*24*time.Hour+time.Hour)
	if got := remind(); got != 1 {
		t.Fatalf("new period: %d reminders", got)
	}
	// A card that renews by itself needs no reminder.
	if _, err := owner.Exec(ctx, `
		INSERT INTO subscriptions (user_id, provider, provider_id, status, paid_until, provider_sub_code)
		VALUES ($1, 'paystack', $2, 'active', now() + interval '2 days 2 hours', $2)`, id, "SUB_"+id[:8]); err != nil {
		t.Fatal(err)
	}
	if got := remind(); got != 0 {
		t.Fatal("reminded someone whose card renews")
	}
}

func TestFailedReminderIsRetried(t *testing.T) {
	owner, pool := testPools(t)
	ctx := context.Background()
	id := testUser(t, owner)
	if _, err := owner.Exec(ctx, `UPDATE user_preferences SET country = 'NG' WHERE user_id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if _, err := owner.Exec(ctx, `
		INSERT INTO subscriptions (user_id, provider, provider_id, status, paid_until)
		VALUES ($1, 'paystack', $2, 'success', now() + interval '1 day')`, id, "r-"+id); err != nil {
		t.Fatal(err)
	}
	broken := &fakeMailer{send: func(context.Context, mail.Message) error { return errors.New("smtp down") }}
	if sent, failed, _ := newNotifier(pool, broken).remind(ctx, &id); sent != 0 || failed != 1 {
		t.Fatalf("broken mailer: sent %d failed %d", sent, failed)
	}
	ok := &fakeMailer{}
	if sent, _, _ := newNotifier(pool, ok).remind(ctx, &id); sent != 1 {
		t.Fatal("the failed reminder was not retried")
	}
	if strings.Contains(ok.sent[0].Body, "M-Pesa") || strings.Contains(ok.sent[0].HTML, "M-Pesa") {
		t.Error("M-Pesa offered outside Kenya")
	}
}
