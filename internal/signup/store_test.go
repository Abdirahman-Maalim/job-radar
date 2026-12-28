package signup

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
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

// request builds a form submission and runs it through Validate, as the handler does.
func request(t *testing.T, email string, pairs ...LanguagePair) Request {
	t.Helper()
	in, errs := Validate(Request{Name: "Tester", Email: email, ServiceTypes: []string{"interpreting"},
		LanguagePairs: pairs, WorkTypes: []string{"freelance"}, WorkModes: []string{"remote"},
		Country: "KE", AlertFrequency: "instant", Consent: true})
	if len(errs) > 0 {
		t.Fatalf("test request is invalid: %v", errs)
	}
	return in
}

func testEmail(t *testing.T, owner *pgxpool.Pool) string {
	t.Helper()
	email := strings.ToLower(t.Name()) + "-" + time.Now().Format("150405.000000") + "@example.com"
	t.Cleanup(func() { _, _ = owner.Exec(context.Background(), `DELETE FROM users WHERE email = $1`, email) })
	return email
}

func pairsOf(t *testing.T, owner *pgxpool.Pool, email string) []string {
	t.Helper()
	rows, err := owner.Query(context.Background(), `
		SELECT lp.source_lang || '-' || lp.target_lang FROM user_language_pairs lp
		JOIN users u ON u.id = lp.user_id WHERE u.email = $1 ORDER BY 1`, email)
	if err != nil {
		t.Fatal(err)
	}
	got, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// ageTokens makes the last link look older than the 2-minute flood guard.
func ageTokens(t *testing.T, owner *pgxpool.Pool, email string) {
	t.Helper()
	if _, err := owner.Exec(context.Background(), `
		UPDATE email_tokens SET created_at = now() - interval '5 minutes'
		WHERE user_id = (SELECT id FROM users WHERE email = $1)`, email); err != nil {
		t.Fatal(err)
	}
}

func TestResignupReplacesPreferences(t *testing.T) {
	owner, app := testPools(t)
	store := NewStore(app)
	ctx := context.Background()
	email := testEmail(t, owner)

	if raw, err := store.Create(ctx, request(t, email, LanguagePair{"en", "so"})); err != nil || raw == "" {
		t.Fatalf("first signup: raw=%q err=%v", raw, err)
	}
	// Within 2 minutes: no new email and no change, so the first link still confirms
	// exactly what its email listed.
	if raw, err := store.Create(ctx, request(t, email, LanguagePair{"en", "ar"})); err != nil || raw != "" {
		t.Fatalf("second signup: raw=%q err=%v, want no new link", raw, err)
	}
	if got := pairsOf(t, owner, email); !slices.Equal(got, []string{"en-so"}) {
		t.Fatalf("pairs changed inside the flood guard: %v", got)
	}

	// Later, the corrected form replaces the old one and gets a new link.
	ageTokens(t, owner, email)
	if raw, err := store.Create(ctx, request(t, email, LanguagePair{"en", "ar"}, LanguagePair{"so", "ar"})); err != nil || raw == "" {
		t.Fatalf("corrected signup: raw=%q err=%v", raw, err)
	}
	if got := pairsOf(t, owner, email); !slices.Equal(got, []string{"en-ar", "so-ar"}) {
		t.Fatalf("pairs = %v, want the corrected ones only", got)
	}
}

func TestResignupNeverChangesAnActiveUser(t *testing.T) {
	owner, app := testPools(t)
	store := NewStore(app)
	ctx := context.Background()
	email := testEmail(t, owner)

	raw, err := store.Create(ctx, request(t, email, LanguagePair{"en", "so"}))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Confirm(ctx, raw); err != nil {
		t.Fatal(err)
	}
	// Someone submits the form with this address: an active subscription stays as it is.
	ageTokens(t, owner, email)
	if raw, err := store.Create(ctx, request(t, email, LanguagePair{"en", "fr"})); err != nil || raw != "" {
		t.Fatalf("raw=%q err=%v, want no link for an active user", raw, err)
	}
	if got := pairsOf(t, owner, email); !slices.Equal(got, []string{"en-so"}) {
		t.Fatalf("an active user's pairs changed: %v", got)
	}
}

func TestConfirmReturnsASettingsToken(t *testing.T) {
	owner, app := testPools(t)
	h := &Handler{Store: NewStore(app), Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
		ManageToken: func(userID string) string { return "settings-for-" + userID }}
	email := testEmail(t, owner)
	raw, err := h.Store.Create(context.Background(), request(t, email, LanguagePair{"en", "so"}))
	if err != nil {
		t.Fatal(err)
	}
	call := func(token string) (int, map[string]string) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/confirm", strings.NewReader(`{"token":"`+token+`"}`))
		req.Header.Set("Content-Type", "application/json")
		h.Confirm(rec, req)
		var out map[string]string
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}
	code, out := call(raw)
	var id string
	if err := owner.QueryRow(context.Background(), `SELECT id FROM users WHERE email = $1`, email).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if code != http.StatusOK || out["manage_token"] != "settings-for-"+id {
		t.Fatalf("confirm: %d %v", code, out)
	}
	// The link works once: a second try gets no token.
	if code, out := call(raw); code != http.StatusBadRequest || out["manage_token"] != "" {
		t.Fatalf("second confirm: %d %v", code, out)
	}
}

func TestConfirmationEmailsPerDayAreLimited(t *testing.T) {
	owner, app := testPools(t)
	store := NewStore(app)
	email := testEmail(t, owner)
	sent := 0
	for range 10 { // someone keeps filling in the form, always after the 2 minutes
		raw, err := store.Create(context.Background(), request(t, email, LanguagePair{"en", "so"}))
		if err != nil {
			t.Fatal(err)
		}
		if raw != "" {
			sent++
		}
		ageTokens(t, owner, email)
	}
	if sent != maxConfirmLinks {
		t.Errorf("%d emails, want %d", sent, maxConfirmLinks)
	}
}
