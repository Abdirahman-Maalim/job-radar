package billing

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Abdirahman-Maalim/job-radar/internal/config"
	"github.com/Abdirahman-Maalim/job-radar/internal/manage"
	"github.com/Abdirahman-Maalim/job-radar/internal/signup"
)

const testKey = "sk_test_job_radar_unit_tests"

var secret = []byte("0123456789abcdef0123456789abcdef")

func TestValidSignature(t *testing.T) {
	body := []byte(`{"event":"charge.success"}`)
	if !ValidSignature(testKey, body, sign(body)) {
		t.Fatal("rejected a correct signature")
	}
	for name, sig := range map[string]string{
		"empty":       "",
		"not hex":     "zz",
		"other key":   signWith("sk_test_other", body),
		"other body":  sign([]byte(`{"event":"charge.success "}`)),
		"truncated":   sign(body)[:64],
		"upper-cased": strings.ToUpper(sign(body)) + "00",
	} {
		if ValidSignature(testKey, body, sig) {
			t.Errorf("%s: accepted", name)
		}
	}
}

func sign(body []byte) string { return signWith(testKey, body) }

func signWith(key string, body []byte) string {
	m := hmac.New(sha512.New, []byte(key))
	m.Write(body)
	return hex.EncodeToString(m.Sum(nil))
}

// fakePaystack answers the four calls job-radar makes, from transactions the test sets up.
type fakePaystack struct {
	mu   sync.Mutex
	init []InitRequest
	txs  map[string]map[string]any // reference -> verify answer
	plan map[string]any            // the answer for any plan
}

func (f *fakePaystack) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r.Header.Get("Authorization") != "Bearer "+testKey {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	answer := func(data any) { _ = json.NewEncoder(w).Encode(map[string]any{"status": true, "data": data}) }
	switch {
	case r.Method == "POST" && r.URL.Path == "/transaction/initialize":
		var in InitRequest
		_ = json.NewDecoder(r.Body).Decode(&in)
		f.init = append(f.init, in)
		answer(map[string]string{"authorization_url": "https://checkout.paystack.com/abc123", "reference": in.Reference})
	case r.Method == "GET" && strings.HasPrefix(r.URL.Path, "/transaction/verify/"):
		tx, ok := f.txs[strings.TrimPrefix(r.URL.Path, "/transaction/verify/")]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"status":false}`))
			return
		}
		answer(tx)
	case r.Method == "GET" && strings.HasPrefix(r.URL.Path, "/plan/"):
		answer(f.plan)
	case r.Method == "GET" && strings.HasSuffix(r.URL.Path, "/manage/link"):
		answer(map[string]string{"link": "https://paystack.com/manage/subscriptions/xyz"})
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func (f *fakePaystack) addTx(ref string, tx map[string]any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	tx["reference"] = ref
	f.txs[ref] = tx
}

// Database tests: they run only when both URLs are set, like the other packages.
func setup(t *testing.T) (owner *pgxpool.Pool, h *Handler, fake *fakePaystack) {
	t.Helper()
	ownerURL, appURL := os.Getenv("TEST_OWNER_DATABASE_URL"), os.Getenv("TEST_APP_DATABASE_URL")
	if ownerURL == "" || appURL == "" {
		t.Skip("set TEST_OWNER_DATABASE_URL and TEST_APP_DATABASE_URL to run database tests")
	}
	ctx := context.Background()
	owner, err := pgxpool.New(ctx, ownerURL)
	if err != nil {
		t.Fatal(err)
	}
	app, err := pgxpool.New(ctx, appURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { owner.Close(); app.Close() })
	fake = &fakePaystack{txs: map[string]map[string]any{}, plan: map[string]any{"currency": "USD", "amount": 500}}
	srv := httptest.NewServer(fake)
	t.Cleanup(srv.Close)
	cfg := &config.BillingConfig{SecretKey: testKey, PaystackURL: srv.URL,
		Plans:     map[string]string{"month": "PLN_testmonth1", "year": "PLN_testyear12"},
		PricesKES: map[string]int64{"month": 650, "year": 6900},
		PricesUSD: map[string]int64{"month": 5, "year": 53}, Countries: []string{"KE", "UG"}}
	h = &Handler{Pool: app, Paystack: NewPaystack(testKey, srv.URL), Config: cfg, Secret: secret,
		BaseURL: "https://jobs.example", Logger: slog.New(slog.NewTextHandler(io.Discard, nil))}
	return owner, h, fake
}

// activeUser signs up and confirms through the real sign-up code, as the API role.
func activeUser(t *testing.T, owner *pgxpool.Pool, h *Handler, country string) (email, id string) {
	t.Helper()
	ctx := context.Background()
	email = strings.ToLower(strings.NewReplacer("/", "-", "_", "-").Replace(t.Name())) + "-" + time.Now().Format("150405.000000") + "@example.com"
	t.Cleanup(func() {
		_, _ = owner.Exec(context.Background(), `DELETE FROM payments WHERE user_id = (SELECT id FROM users WHERE email = $1)`, email)
		_, _ = owner.Exec(context.Background(), `DELETE FROM users WHERE email = $1`, email)
	})
	in, errs := signup.Validate(signup.Request{Name: "Tester", Email: email, ServiceTypes: []string{"interpreting"},
		LanguagePairs: []signup.LanguagePair{{Source: "en", Target: "so"}}, WorkTypes: []string{"freelance"},
		WorkModes: []string{"remote"}, Country: country, AlertFrequency: "instant", Consent: true})
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	store := signup.NewStore(h.Pool)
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

func call(h http.HandlerFunc, token, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("POST", "/", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	h(rec, req)
	return rec
}

func webhook(h *Handler, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("POST", "/api/webhooks/paystack", strings.NewReader(body))
	req.Header.Set("X-Paystack-Signature", sign([]byte(body)))
	rec := httptest.NewRecorder()
	h.Webhook(rec, req)
	return rec
}

// paidUntil is the user's latest paid_until, or zero time.
func paidUntil(t *testing.T, owner *pgxpool.Pool, id string) time.Time {
	t.Helper()
	var until *time.Time
	if err := owner.QueryRow(context.Background(), `SELECT max(paid_until) FROM subscriptions WHERE user_id = $1`, id).Scan(&until); err != nil {
		t.Fatal(err)
	}
	if until == nil {
		return time.Time{}
	}
	return *until
}

func near(a, b time.Time) bool { d := a.Sub(b); return d > -time.Minute && d < time.Minute }

func TestCheckoutSendsTheRightPayment(t *testing.T) {
	owner, h, fake := setup(t)
	email, id := activeUser(t, owner, h, "UG")
	tok := manage.Sign(secret, id, time.Now().Add(time.Hour))
	_, kenyan := activeUser(t, owner, h, "KE")
	kenyanTok := manage.Sign(secret, kenyan, time.Now().Add(time.Hour))

	fake.plan["amount"] = 5300
	rec := call(h.Checkout, tok, `{"interval":"year","method":"card"}`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "https://checkout.paystack.com/") {
		t.Fatalf("card checkout: %d %s", rec.Code, rec.Body)
	}
	rec = call(h.Checkout, kenyanTok, `{"interval":"month","method":"mobile_money"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("mobile money checkout: %d %s", rec.Code, rec.Body)
	}
	card, mm := fake.init[0], fake.init[1]
	if card.Email != email || card.Plan != "PLN_testyear12" || card.Currency != "USD" || card.Amount != "5300" ||
		strings.Join(card.Channels, ",") != "card" || card.CallbackURL != "https://jobs.example/billing/done" ||
		!refRe.MatchString(card.Reference) || !strings.Contains(card.Metadata, `"user_id":"`+id+`"`) {
		t.Errorf("card checkout sent %+v", card)
	}
	if mm.Plan != "" || mm.Currency != "KES" || mm.Amount != "65000" || strings.Join(mm.Channels, ",") != "mobile_money" || mm.Reference == card.Reference {
		t.Errorf("mobile money checkout sent %+v", mm)
	}

	for name, tc := range map[string]struct {
		token, body string
		want        int
	}{
		"no token":       {"", `{"interval":"month","method":"card"}`, http.StatusUnauthorized},
		"bad interval":   {tok, `{"interval":"week","method":"card"}`, http.StatusBadRequest},
		"bad method":     {tok, `{"interval":"month","method":"bitcoin"}`, http.StatusBadRequest},
		"unknown field":  {tok, `{"interval":"month","method":"card","amount":1}`, http.StatusBadRequest},
		"expired token":  {manage.Sign(secret, id, time.Now().Add(-time.Minute)), `{"interval":"month","method":"card"}`, http.StatusUnauthorized},
		"forged account": {strings.Replace(tok, id[:8], "00000000", 1), `{"interval":"month","method":"card"}`, http.StatusUnauthorized},
	} {
		if rec := call(h.Checkout, tc.token, tc.body); rec.Code != tc.want {
			t.Errorf("%s: %d %s, want %d", name, rec.Code, rec.Body, tc.want)
		}
	}
}

func TestMPesaOnlyForPeopleInKenya(t *testing.T) {
	owner, h, fake := setup(t)
	_, id := activeUser(t, owner, h, "UG") // the plan is sold in Uganda, but M-Pesa is Kenyan
	tok := manage.Sign(secret, id, time.Now().Add(time.Hour))
	if rec := call(h.Checkout, tok, `{"interval":"month","method":"mobile_money"}`); rec.Code != http.StatusBadRequest ||
		!strings.Contains(rec.Body.String(), "Kenya only") || len(fake.init) != 0 {
		t.Fatalf("mobile money from Uganda: %d %s, %d checkouts", rec.Code, rec.Body, len(fake.init))
	}
	if rec := call(h.Checkout, tok, `{"interval":"month","method":"card"}`); rec.Code != http.StatusOK {
		t.Fatalf("card from Uganda: %d %s", rec.Code, rec.Body)
	}
	_, kenyan := activeUser(t, owner, h, "KE")
	if rec := call(h.Checkout, manage.Sign(secret, kenyan, time.Now().Add(time.Hour)), `{"interval":"month","method":"card"}`); rec.Code != http.StatusBadRequest || len(fake.init) != 1 {
		t.Fatalf("card from Kenya: %d %s, %d checkouts", rec.Code, rec.Body, len(fake.init))
	}
}

// Paystack charges what the plan says, so a plan in shillings or at another price must
// stop the checkout before anyone pays.
func TestCheckoutStopsWhenThePlanChargesSomethingElse(t *testing.T) {
	owner, h, fake := setup(t)
	_, id := activeUser(t, owner, h, "UG")
	tok := manage.Sign(secret, id, time.Now().Add(time.Hour))
	for _, plan := range []map[string]any{{"currency": "KES", "amount": 500}, {"currency": "USD", "amount": 50000}} {
		fake.plan = plan
		if rec := call(h.Checkout, tok, `{"interval":"month","method":"card"}`); rec.Code != http.StatusBadGateway || len(fake.init) != 0 {
			t.Errorf("plan %v: %d, %d checkouts", plan, rec.Code, len(fake.init))
		}
	}
}

// 650 US cents is not KES 650: each way of paying counts only in its own currency.
func TestPaymentInTheWrongCurrencyIsNotGranted(t *testing.T) {
	owner, h, fake := setup(t)
	_, id := activeUser(t, owner, h, "UG")
	for currency, plan := range map[string]string{"KES": "PLN_testmonth1", "USD": ""} {
		ref := "jr-" + currency + fmt.Sprint(time.Now().UnixNano())
		fake.addTx(ref, map[string]any{"status": "success", "amount": 65000, "currency": currency,
			"plan": map[string]string{"plan_code": plan}, "customer": map[string]string{"customer_code": "CUS_x1"},
			"metadata": map[string]string{"user_id": id, "interval": "month"}})
		if rec := webhook(h, fmt.Sprintf(`{"event":"charge.success","data":{"reference":%q}}`, ref)); rec.Code != http.StatusOK || !paidUntil(t, owner, id).IsZero() {
			t.Errorf("%s, plan %q: %d, paid until %v", currency, plan, rec.Code, paidUntil(t, owner, id))
		}
	}
}

func TestCheckoutOnlyWhereThePlanIsSold(t *testing.T) {
	owner, h, fake := setup(t)
	_, id := activeUser(t, owner, h, "US")
	rec := call(h.Checkout, manage.Sign(secret, id, time.Now().Add(time.Hour)), `{"interval":"month","method":"card"}`)
	if rec.Code != http.StatusForbidden || len(fake.init) != 0 {
		t.Fatalf("US user: %d %s, %d checkouts", rec.Code, rec.Body, len(fake.init))
	}
}

func TestWebhookRejectsBadSignatures(t *testing.T) {
	owner, h, fake := setup(t)
	_, id := activeUser(t, owner, h, "KE")
	fake.addTx("jr-forged1", map[string]any{"status": "success", "amount": 65000, "currency": "KES",
		"channel": "mobile_money", "metadata": map[string]string{"user_id": id, "interval": "month"}})
	body := `{"event":"charge.success","data":{"reference":"jr-forged1"}}`
	req := httptest.NewRequest("POST", "/", strings.NewReader(body))
	req.Header.Set("X-Paystack-Signature", signWith("sk_test_guess", []byte(body)))
	rec := httptest.NewRecorder()
	h.Webhook(rec, req)
	if rec.Code != http.StatusUnauthorized || !paidUntil(t, owner, id).IsZero() {
		t.Fatalf("forged webhook: %d, paid until %v", rec.Code, paidUntil(t, owner, id))
	}
}

func TestMobileMoneyBuysPrepaidTime(t *testing.T) {
	owner, h, fake := setup(t)
	_, id := activeUser(t, owner, h, "KE")
	ref := "jr-mm" + fmt.Sprint(time.Now().UnixNano())
	fake.addTx(ref, map[string]any{"status": "success", "amount": 65000, "currency": "KES", "channel": "mobile_money",
		"fees": 975, "paid_at": time.Now().Format(time.RFC3339),
		"authorization": map[string]string{"country_code": "KE"},
		"metadata":      fmt.Sprintf(`{"user_id":%q,"interval":"month","method":"mobile_money"}`, id)})
	body := fmt.Sprintf(`{"event":"charge.success","data":{"reference":%q}}`, ref)

	if rec := webhook(h, body); rec.Code != http.StatusOK {
		t.Fatalf("webhook: %d %s", rec.Code, rec.Body)
	}
	first := paidUntil(t, owner, id)
	if !near(first, time.Now().AddDate(0, 1, 0)) {
		t.Fatalf("paid until %v, want about a month from now", first)
	}
	// Paystack retries: the same event must not add another month.
	if rec := webhook(h, body); rec.Code != http.StatusOK || !paidUntil(t, owner, id).Equal(first) {
		t.Fatalf("retry: %d, paid until %v (was %v)", rec.Code, paidUntil(t, owner, id), first)
	}
	// A second payment starts when the first month ends.
	ref2 := ref + "b"
	fake.addTx(ref2, map[string]any{"status": "success", "amount": 690000, "currency": "KES", "channel": "mobile_money",
		"metadata": map[string]string{"user_id": id, "interval": "year"}})
	webhook(h, fmt.Sprintf(`{"event":"charge.success","data":{"reference":%q}}`, ref2))
	if got := paidUntil(t, owner, id); !near(got, first.AddDate(0, 12, 0)) {
		t.Fatalf("after a year more: paid until %v, want %v", got, first.AddDate(0, 12, 0))
	}

	var n int
	var country, declared string
	var fees int64
	if err := owner.QueryRow(context.Background(), `SELECT count(*), max(payment_country), max(declared_country), max(fees)
		FROM payments WHERE user_id = $1`, id).Scan(&n, &country, &declared, &fees); err != nil {
		t.Fatal(err)
	}
	if n != 2 || country != "KE" || declared != "KE" || fees != 975 {
		t.Fatalf("ledger: %d payments, country %s/%s, fees %d", n, country, declared, fees)
	}
}

func TestUnderpaymentIsRecordedButNotGranted(t *testing.T) {
	owner, h, fake := setup(t)
	_, id := activeUser(t, owner, h, "KE")
	ref := "jr-low" + fmt.Sprint(time.Now().UnixNano())
	fake.addTx(ref, map[string]any{"status": "success", "amount": 100, "currency": "KES", "channel": "mobile_money",
		"metadata": map[string]string{"user_id": id, "interval": "year"}})
	if rec := webhook(h, fmt.Sprintf(`{"event":"charge.success","data":{"reference":%q}}`, ref)); rec.Code != http.StatusOK {
		t.Fatalf("webhook: %d", rec.Code)
	}
	var n int
	_ = owner.QueryRow(context.Background(), `SELECT count(*) FROM payments WHERE reference = $1`, ref).Scan(&n)
	if !paidUntil(t, owner, id).IsZero() || n != 1 {
		t.Fatalf("paid until %v, %d ledger rows", paidUntil(t, owner, id), n)
	}
}

// A payment on a Paystack plan we don't sell (an old or mistyped one) must be answered
// with 200, so Paystack doesn't retry it forever, and must not grant anything.
func TestPaymentOnAnUnknownPlanIsNotRetried(t *testing.T) {
	owner, h, fake := setup(t)
	_, id := activeUser(t, owner, h, "KE")
	ref := "jr-unknown-plan" + strings.ReplaceAll(id[:8], "-", "")
	fake.addTx(ref, map[string]any{"status": "success", "amount": 500, "currency": "USD", "channel": "card",
		"paid_at": time.Now().Format(time.RFC3339), "plan": map[string]string{"plan_code": "PLN_retired99"},
		"customer": map[string]string{"email": "x@example.com", "customer_code": "CUS_x1"},
		"metadata": map[string]string{"user_id": id, "interval": "month"}})
	if rec := webhook(h, fmt.Sprintf(`{"event":"charge.success","data":{"reference":%q}}`, ref)); rec.Code != http.StatusOK {
		t.Fatalf("unknown plan: %d %s (Paystack would retry)", rec.Code, rec.Body)
	}
	if got := paidUntil(t, owner, id); !got.IsZero() {
		t.Fatalf("unknown plan granted paid time until %v", got)
	}
}

func TestCardSubscriptionLifecycle(t *testing.T) {
	owner, h, fake := setup(t)
	email, id := activeUser(t, owner, h, "UG")
	tok := manage.Sign(secret, id, time.Now().Add(time.Hour))
	suffix := fmt.Sprint(time.Now().UnixNano())
	cus, sub := "CUS_t"+suffix, "SUB_t"+suffix
	customer := map[string]string{"email": email, "customer_code": cus}

	// First payment (the checkout's metadata), then Paystack's subscription.create.
	ref := "jr-card" + suffix
	fake.addTx(ref, map[string]any{"status": "success", "amount": 500, "currency": "USD", "channel": "card",
		"paid_at": time.Now().Format(time.RFC3339), "plan": map[string]string{"plan_code": "PLN_testmonth1"},
		"customer": customer, "authorization": map[string]string{"country_code": "UG"},
		"metadata": map[string]string{"user_id": id, "interval": "month", "method": "card"}})
	webhook(h, fmt.Sprintf(`{"event":"charge.success","data":{"reference":%q}}`, ref))
	next := time.Now().AddDate(0, 1, 0)
	created, _ := json.Marshal(map[string]any{"event": "subscription.create", "data": map[string]any{
		"subscription_code": sub, "status": "active", "next_payment_date": next.Format(time.RFC3339),
		"plan": map[string]string{"plan_code": "PLN_testmonth1"}, "customer": customer}})
	if rec := webhook(h, string(created)); rec.Code != http.StatusOK {
		t.Fatalf("subscription.create: %d %s", rec.Code, rec.Body)
	}
	if got := paidUntil(t, owner, id); !near(got, next.Add(cardGrace)) {
		t.Fatalf("paid until %v, want %v", got, next.Add(cardGrace))
	}

	// While it renews: no second checkout, no account deletion, and the manage page works.
	if rec := call(h.Checkout, tok, `{"interval":"year","method":"card"}`); rec.Code != http.StatusConflict {
		t.Errorf("checkout while renewing: %d", rec.Code)
	}
	mh := &manage.Handler{Pool: h.Pool, Secret: secret, Logger: h.Logger}
	del := func() int {
		req := httptest.NewRequest("DELETE", "/", nil)
		req.Header.Set("Authorization", "Bearer "+manage.SignDelete(secret, id, time.Now().Add(time.Hour)))
		rec := httptest.NewRecorder()
		mh.Delete(rec, req)
		return rec.Code
	}
	if code := del(); code != http.StatusConflict {
		t.Errorf("delete while renewing: %d", code)
	}
	if rec := call(h.Manage, tok, ""); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "paystack.com/manage") {
		t.Errorf("manage link: %d %s", rec.Code, rec.Body)
	}

	// A renewal carries no metadata: found by the customer's email, and extends the period.
	ref2 := "jr-renew" + suffix
	renewAt := time.Now().AddDate(0, 1, 0)
	fake.addTx(ref2, map[string]any{"status": "success", "amount": 500, "currency": "USD", "channel": "card",
		"paid_at": renewAt.Format(time.RFC3339), "plan": map[string]string{"plan_code": "PLN_testmonth1"},
		"customer": customer, "metadata": ""})
	webhook(h, fmt.Sprintf(`{"event":"charge.success","data":{"reference":%q}}`, ref2))
	if got := paidUntil(t, owner, id); !near(got, renewAt.AddDate(0, 1, 0).Add(cardGrace)) {
		t.Fatalf("after renewal: paid until %v", got)
	}

	// Cancelled: still paid until the end, and now the account can be deleted.
	before := paidUntil(t, owner, id)
	if rec := webhook(h, fmt.Sprintf(`{"event":"subscription.not_renew","data":{"subscription_code":%q}}`, sub)); rec.Code != http.StatusOK {
		t.Fatalf("not_renew: %d", rec.Code)
	}
	if !paidUntil(t, owner, id).Equal(before) {
		t.Fatal("cancelling changed the paid time")
	}
	if code := del(); code != http.StatusOK {
		t.Fatalf("delete after cancelling: %d", code)
	}
	// The ledger keeps the payments, without the person.
	var n int
	_ = owner.QueryRow(context.Background(), `SELECT count(*) FROM payments WHERE reference IN ($1, $2) AND user_id IS NULL`, ref, ref2).Scan(&n)
	if n != 2 {
		t.Fatalf("%d anonymous ledger rows, want 2", n)
	}
	_, _ = owner.Exec(context.Background(), `DELETE FROM payments WHERE reference IN ($1, $2)`, ref, ref2)
}

func TestEventForAnUnknownSubscriptionIsRetried(t *testing.T) {
	_, h, _ := setup(t)
	code := "SUB_unknown" + fmt.Sprint(time.Now().UnixNano())
	body := fmt.Sprintf(`{"event":"subscription.disable","data":{"subscription_code":%q,"status":"complete"}}`, code)
	if rec := webhook(h, body); rec.Code != http.StatusInternalServerError {
		t.Fatalf("first try: %d, want 500 so Paystack retries", rec.Code)
	}
	if rec := webhook(h, body); rec.Code != http.StatusInternalServerError {
		t.Fatalf("retry was swallowed: %d", rec.Code)
	}
}

func TestReturnedMoneyEndsThePaidTime(t *testing.T) {
	owner, h, fake := setup(t)
	email, id := activeUser(t, owner, h, "KE")
	suffix := fmt.Sprint(time.Now().UnixNano())
	pay := func(ref string) {
		fake.addTx(ref, map[string]any{"status": "success", "amount": 65000, "currency": "KES", "channel": "mobile_money",
			"paid_at": time.Now().Format(time.RFC3339), "customer": map[string]string{"email": email},
			"metadata": map[string]string{"user_id": id, "interval": "month", "method": "mobile_money"}})
		if rec := webhook(h, fmt.Sprintf(`{"event":"charge.success","data":{"reference":%q}}`, ref)); rec.Code != http.StatusOK {
			t.Fatalf("charge: %d", rec.Code)
		}
		t.Cleanup(func() { _, _ = owner.Exec(context.Background(), `DELETE FROM payments WHERE reference = $1`, ref) })
	}
	status := func(ref, status string) {
		fake.mu.Lock()
		defer fake.mu.Unlock()
		fake.txs[ref]["status"] = status
	}
	ref := "jr-back" + suffix
	pay(ref)
	paid := paidUntil(t, owner, id)

	// A dispute was opened, or part was refunded: nothing is taken away yet.
	for _, body := range []string{
		`{"event":"charge.dispute.create","data":{"transaction":{"reference":%q}}}`,
		`{"event":"refund.processed","data":{"transaction_reference":%q}}`,
	} {
		if rec := webhook(h, fmt.Sprintf(body, ref)); rec.Code != http.StatusOK || !paidUntil(t, owner, id).Equal(paid) {
			t.Fatalf("%s: %d, paid until %v", body, rec.Code, paidUntil(t, owner, id))
		}
	}
	// Paystack says the payment was returned: the time it bought ends. Twice is fine.
	status(ref, "reversed")
	for range 2 {
		if rec := webhook(h, fmt.Sprintf(`{"event":"refund.processed","data":{"transaction_reference":%q}}`, ref)); rec.Code != http.StatusOK {
			t.Fatalf("refund: %d %s", rec.Code, rec.Body)
		}
		if paidUntil(t, owner, id).After(time.Now().Add(time.Second)) {
			t.Fatal("still paid after the refund")
		}
	}
	// A late "charge.success" for the returned payment gives nothing back.
	if rec := webhook(h, fmt.Sprintf(`{"event":"charge.success","data":{"reference":%q}}`, ref)); rec.Code != http.StatusOK || paidUntil(t, owner, id).After(time.Now().Add(time.Second)) {
		t.Errorf("a returned payment was granted again")
	}
	// Events that name no payment are answered, not retried for days.
	if rec := webhook(h, `{"event":"refund.processed","data":{"transaction":12345}}`); rec.Code != http.StatusOK {
		t.Errorf("refund without a reference: %d", rec.Code)
	}
}

func TestReturningAnOldCardPaymentKeepsTheCurrentTime(t *testing.T) {
	owner, h, fake := setup(t)
	email, id := activeUser(t, owner, h, "UG")
	suffix := fmt.Sprint(time.Now().UnixNano())
	customer := map[string]string{"email": email, "customer_code": "CUS_back" + suffix}
	old, current := "jr-old"+suffix, "jr-new"+suffix
	for ref, at := range map[string]time.Time{old: time.Now().AddDate(0, -2, 0), current: time.Now()} {
		fake.addTx(ref, map[string]any{"status": "success", "amount": 500, "currency": "USD", "channel": "card",
			"paid_at": at.Format(time.RFC3339), "plan": map[string]string{"plan_code": "PLN_testmonth1"}, "customer": customer,
			"metadata": map[string]string{"user_id": id}})
		if rec := webhook(h, fmt.Sprintf(`{"event":"charge.success","data":{"reference":%q}}`, ref)); rec.Code != http.StatusOK {
			t.Fatalf("charge: %d", rec.Code)
		}
		t.Cleanup(func() { _, _ = owner.Exec(context.Background(), `DELETE FROM payments WHERE reference = $1`, ref) })
	}
	// Paid, but Paystack's subscription code hasn't arrived: the account can't be deleted yet,
	// or the card would keep being charged for nobody.
	var renewing bool
	if err := owner.QueryRow(context.Background(), manage.RenewingSQL, id).Scan(&renewing); err != nil || !renewing {
		t.Errorf("a card payment without a code yet must count as renewing: %v", err)
	}
	paid := paidUntil(t, owner, id)
	refund := func(ref string) {
		fake.mu.Lock()
		fake.txs[ref]["status"] = "reversed"
		fake.mu.Unlock()
		if rec := webhook(h, fmt.Sprintf(`{"event":"refund.processed","data":{"transaction_reference":%q}}`, ref)); rec.Code != http.StatusOK {
			t.Fatalf("refund: %d %s", rec.Code, rec.Body)
		}
	}
	refund(old)
	if !paidUntil(t, owner, id).Equal(paid) {
		t.Error("refunding an old month ended the current one")
	}
	refund(current)
	if paidUntil(t, owner, id).After(time.Now().Add(time.Second)) {
		t.Error("still paid after the current month was refunded")
	}
}
