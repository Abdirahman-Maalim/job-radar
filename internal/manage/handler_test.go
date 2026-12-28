package manage

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Abdirahman-Maalim/job-radar/internal/mail"
	"github.com/Abdirahman-Maalim/job-radar/internal/signup"
)

// Database tests: they run only when both URLs are set. The owner inspects and cleans
// up; the API's own role does the work. Locally: make test-integration. In CI: the
// migrations job.
func testPools(t *testing.T) (owner, app *pgxpool.Pool) {
	t.Helper()
	ownerURL, appURL := os.Getenv("TEST_OWNER_DATABASE_URL"), os.Getenv("TEST_APP_DATABASE_URL")
	if ownerURL == "" || appURL == "" {
		t.Skip("set TEST_OWNER_DATABASE_URL and TEST_APP_DATABASE_URL to run database tests")
	}
	ctx := context.Background()
	var err error
	if owner, err = pgxpool.New(ctx, ownerURL); err != nil {
		t.Fatal(err)
	}
	if app, err = pgxpool.New(ctx, appURL); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { owner.Close(); app.Close() })
	return owner, app
}

type chanMailer chan mail.Message

func (c chanMailer) Send(_ context.Context, m mail.Message) error { c <- m; return nil }

// activeUser signs up and confirms through the real sign-up code, as the API role.
func activeUser(t *testing.T, owner, app *pgxpool.Pool) (email, id string) {
	t.Helper()
	ctx := context.Background()
	email = strings.ToLower(strings.NewReplacer("/", "-", "_", "-").Replace(t.Name())) + "-" + time.Now().Format("150405.000000") + "@example.com"
	t.Cleanup(func() { _, _ = owner.Exec(context.Background(), `DELETE FROM users WHERE email = $1`, email) })
	in, errs := signup.Validate(signup.Request{Name: "Tester", Email: email, ServiceTypes: []string{"interpreting"},
		LanguagePairs: []signup.LanguagePair{{Source: "en", Target: "so"}}, WorkTypes: []string{"freelance"},
		WorkModes: []string{"remote"}, Country: "KE", AlertFrequency: "instant", Consent: true})
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	store := signup.NewStore(app)
	raw, err := store.Create(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Confirm(ctx, raw); err != nil {
		t.Fatal(err)
	}
	if err := owner.QueryRow(ctx, `SELECT id FROM users WHERE email = $1`, email).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return email, id
}

func newHandler(app *pgxpool.Pool, m signup.Mailer) *Handler {
	return &Handler{Pool: app, Secret: secret, Mailer: m, BaseURL: "https://jobs.example",
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil))}
}

func call(h http.HandlerFunc, method, token, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "/", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	h(rec, req)
	return rec
}

func TestRequestLinkNeverRevealsWhoIsSubscribed(t *testing.T) {
	owner, app := testPools(t)
	email, id := activeUser(t, owner, app)
	m := make(chanMailer, 4)
	h := newHandler(app, m)

	// Same answer for a subscriber and a stranger.
	for _, addr := range []string{email, "nobody-" + email} {
		if rec := call(h.RequestLink, "POST", "", `{"email":"`+addr+`"}`); rec.Code != http.StatusAccepted ||
			!strings.Contains(rec.Body.String(), "check_your_email") {
			t.Fatalf("%s: %d %s", addr, rec.Code, rec.Body)
		}
	}
	// Only the subscriber gets an email, and its link opens their settings.
	select {
	case msg := <-m:
		_, tok, ok := strings.Cut(msg.Body, "/manage#token=")
		if !ok || msg.To != email {
			t.Fatalf("unexpected email to %s:\n%s", msg.To, msg.Body)
		}
		tok = strings.Fields(tok)[0]
		if got, ok := Verify(secret, tok, time.Now()); !ok || got != id {
			t.Fatal("the emailed link does not verify for this user")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no email was sent to the subscriber")
	}
	// Asking again right away sends nothing (no inbox flooding), with the same answer.
	if rec := call(h.RequestLink, "POST", "", `{"email":"`+email+`"}`); rec.Code != http.StatusAccepted {
		t.Fatalf("second request: %d", rec.Code)
	}
	select {
	case msg := <-m:
		t.Fatalf("a second email went out within 5 minutes, to %s", msg.To)
	case <-time.After(300 * time.Millisecond):
	}
}

func TestGetAndUpdatePreferences(t *testing.T) {
	owner, app := testPools(t)
	email, id := activeUser(t, owner, app)
	h := newHandler(app, make(chanMailer, 1))
	tok := Sign(secret, id, time.Now().Add(time.Hour))

	rec := call(h.Get, "GET", tok, "")
	var p Preferences
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &p) != nil || p.Email != email ||
		len(p.LanguagePairs) != 1 || p.LanguagePairs[0].Target != "so" {
		t.Fatalf("GET: %d %s", rec.Code, rec.Body)
	}

	// Change the pairs. The email address in the body is ignored: changing it would need
	// its own confirmation.
	body := `{"name":"Tester","email":"attacker@example.com","service_types":["translation"],
		"language_pairs":[{"source":"en","target":"ar"}],"work_types":["freelance"],"work_modes":["remote"],
		"country":"KE","alert_frequency":"daily","consent":true}`
	if rec := call(h.Update, "PUT", tok, body); rec.Code != http.StatusOK {
		t.Fatalf("PUT: %d %s", rec.Code, rec.Body)
	}
	rec = call(h.Get, "GET", tok, "")
	p = Preferences{}
	_ = json.Unmarshal(rec.Body.Bytes(), &p)
	if p.Email != email || p.LanguagePairs[0].Target != "ar" || p.AlertFrequency != "daily" || p.ServiceTypes[0] != "translation" {
		t.Fatalf("after PUT: %+v", p)
	}

	// Invalid updates are refused with the same rules as sign-up.
	bad := strings.Replace(body, `[{"source":"en","target":"ar"}]`, `[{"source":"en","target":"en"}]`, 1)
	if rec := call(h.Update, "PUT", tok, bad); rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid PUT: %d %s", rec.Code, rec.Body)
	}
}

func TestDeleteRemovesEverything(t *testing.T) {
	owner, app := testPools(t)
	email, id := activeUser(t, owner, app)
	mailer := make(chanMailer, 1)
	h := newHandler(app, mailer)
	tok := Sign(secret, id, time.Now().Add(time.Hour))

	// The settings link, which anyone who got a forwarded email has, deletes nothing.
	if rec := call(h.Delete, "DELETE", tok, ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("DELETE with a settings token: %d", rec.Code)
	}
	// It only sends another link to the owner's address.
	if rec := call(h.DeleteLink, "POST", tok, ""); rec.Code != http.StatusAccepted {
		t.Fatalf("delete link: %d %s", rec.Code, rec.Body)
	}
	m := <-mailer
	if m.To != email {
		t.Fatalf("sent to %s", m.To)
	}
	_, delTok, _ := strings.Cut(m.Body, "/delete#token=")
	delTok, _, _ = strings.Cut(delTok, "\n")
	if !strings.Contains(m.HTML, delTok) {
		t.Error("the HTML version has no link")
	}
	if rec := call(h.Get, "GET", delTok, ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("the delete token opened the settings: %d", rec.Code)
	}
	if rec := call(h.Delete, "DELETE", delTok, ""); rec.Code != http.StatusOK {
		t.Fatalf("DELETE: %d %s", rec.Code, rec.Body)
	}
	var left int
	if err := owner.QueryRow(context.Background(), `
		SELECT (SELECT count(*) FROM users WHERE id = $1) + (SELECT count(*) FROM user_preferences WHERE user_id = $1)
		     + (SELECT count(*) FROM user_language_pairs WHERE user_id = $1) + (SELECT count(*) FROM email_tokens WHERE user_id = $1)`,
		id).Scan(&left); err != nil {
		t.Fatal(err)
	}
	if left != 0 {
		t.Fatalf("%d rows about the user are left", left)
	}
	// The same link no longer opens anything.
	if rec := call(h.Get, "GET", tok, ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("GET after delete: %d", rec.Code)
	}
}

func TestAlertsTurnOffAndOnAgain(t *testing.T) {
	owner, app := testPools(t)
	_, id := activeUser(t, owner, app)
	h := newHandler(app, make(chanMailer, 1))
	tok := Sign(secret, id, time.Now().Add(time.Hour))
	status := func() (s string) {
		if err := owner.QueryRow(context.Background(), `SELECT status FROM users WHERE id = $1`, id).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	for _, step := range []struct{ body, want string }{
		{`{"on":false}`, "unsubscribed"},
		{`{"on":false}`, "unsubscribed"}, // twice is fine
		{`{"on":true}`, "active"},
	} {
		if rec := call(h.Alerts, "PUT", tok, step.body); rec.Code != http.StatusOK || status() != step.want {
			t.Fatalf("%s: %d %s, status %s", step.body, rec.Code, rec.Body, status())
		}
	}
	if rec := call(h.Alerts, "PUT", tok, `{}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("no on/off: %d", rec.Code)
	}
	// A pending sign-up can't be switched on with a settings link: it must confirm first.
	if _, err := owner.Exec(context.Background(), `UPDATE users SET status = 'pending' WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if rec := call(h.Alerts, "PUT", tok, `{"on":true}`); rec.Code != http.StatusUnauthorized || status() != "pending" {
		t.Fatalf("pending: %d, status %s", rec.Code, status())
	}
}

func TestNoValidTokenNoAccess(t *testing.T) {
	owner, app := testPools(t)
	_, id := activeUser(t, owner, app)
	h := newHandler(app, make(chanMailer, 1))
	for name, tok := range map[string]string{
		"missing": "",
		"expired": Sign(secret, id, time.Now().Add(-time.Minute)),
		"garbage": "not-a-token",
	} {
		for _, hf := range []http.HandlerFunc{h.Get, h.Update, h.Delete, h.Alerts} {
			if rec := call(hf, "GET", tok, `{}`); rec.Code != http.StatusUnauthorized {
				t.Errorf("%s token: got %d", name, rec.Code)
			}
		}
	}
}

func TestPlanLimitsLanguagePairs(t *testing.T) {
	owner, app := testPools(t)
	_, id := activeUser(t, owner, app)
	h := newHandler(app, make(chanMailer, 1))
	tok := Sign(secret, id, time.Now().Add(time.Hour))
	two := `{"name":"Tester","service_types":["interpreting"],"work_types":["freelance"],"work_modes":["remote"],
		"country":"KE","alert_frequency":"instant","consent":true,
		"language_pairs":[{"source":"en","target":"so"},{"source":"en","target":"ar"}]}`

	var p Preferences
	_ = json.Unmarshal(call(h.Get, "GET", tok, "").Body.Bytes(), &p)
	if p.Plan != "free" || p.MaxLanguagePairs != 1 || p.PaidUntil != nil {
		t.Fatalf("new user: %+v", p)
	}
	if rec := call(h.Update, "PUT", tok, two); rec.Code != http.StatusBadRequest {
		t.Fatalf("2 pairs on the free plan: %d %s", rec.Code, rec.Body)
	}

	// Paid: only a subscription row (written by the payment webhook) makes a user paid.
	if _, err := owner.Exec(context.Background(), `INSERT INTO subscriptions (user_id, provider, provider_id, status, paid_until)
		VALUES ($1::uuid, 'manual', $1::text, 'active', now() + interval '30 days')`, id); err != nil {
		t.Fatal(err)
	}
	p = Preferences{}
	_ = json.Unmarshal(call(h.Get, "GET", tok, "").Body.Bytes(), &p)
	if p.Plan != "paid" || p.MaxLanguagePairs != 6 || p.PaidUntil == nil {
		t.Fatalf("paid user: %+v", p)
	}
	if rec := call(h.Update, "PUT", tok, two); rec.Code != http.StatusOK {
		t.Fatalf("2 pairs on the paid plan: %d %s", rec.Code, rec.Body)
	}
	// A request can't make itself paid: "plan" in the body is unknown and refused.
	if rec := call(h.Update, "PUT", tok, strings.Replace(two, `"name"`, `"plan":"paid","name"`, 1)); rec.Code != http.StatusBadRequest {
		t.Fatalf("plan in the body: %d %s", rec.Code, rec.Body)
	}
}

func TestLinksPerDayAreLimited(t *testing.T) {
	owner, app := testPools(t)
	email, id := activeUser(t, owner, app)
	mailer := make(chanMailer, 20)
	h := newHandler(app, mailer)
	tok := Sign(secret, id, time.Now().Add(time.Hour))
	sent := func() int { // emails go out in the background
		time.Sleep(100 * time.Millisecond)
		return len(mailer)
	}
	age := func(d string) {
		if _, err := owner.Exec(context.Background(), `UPDATE users SET manage_link_sent_at = now() - $2::interval WHERE id = $1`, id, d); err != nil {
			t.Fatal(err)
		}
	}
	for range 10 { // someone keeps asking, always after the 5 minutes
		if rec := call(h.RequestLink, "POST", "", `{"email":"`+email+`"}`); rec.Code != http.StatusAccepted {
			t.Fatalf("the answer changed: %d", rec.Code)
		}
		age("6 minutes")
	}
	if n := sent(); n != maxLinksPerDay {
		t.Fatalf("%d emails in a day, want %d", n, maxLinksPerDay)
	}
	if rec := call(h.DeleteLink, "POST", tok, ""); rec.Code != http.StatusTooManyRequests {
		t.Errorf("delete link over the limit: %d", rec.Code)
	}
	age("25 hours")
	if rec := call(h.DeleteLink, "POST", tok, ""); rec.Code != http.StatusAccepted || sent() != maxLinksPerDay+1 {
		t.Errorf("the next day: %d", rec.Code)
	}
}
