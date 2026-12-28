package config

import (
	"strings"
	"testing"
)

// 32 bytes in hex; tests only.
const testSecret = "abababababababababababababababababababababababababababababababab"

func setBaseEnv(t *testing.T) {
	t.Setenv("APP_ENV", "")
	t.Setenv("PORT", "")
	t.Setenv("DATABASE_URL", "postgres://u:p@localhost:5432/db?sslmode=disable")
	t.Setenv("UNSUBSCRIBE_SECRET", testSecret)
	t.Setenv("UNSUBSCRIBE_SECRET_PREVIOUS", "")
	t.Setenv("TRUSTED_PROXY_HEADER", "")
	t.Setenv("PUBLIC_BASE_URL", "")
	t.Setenv("SMTP_ADDR", "")
	t.Setenv("MAIL_FROM", "")
	t.Setenv("PAYSTACK_SECRET_KEY", "")
}

func setBillingEnv(t *testing.T, key string) {
	t.Setenv("PAYSTACK_SECRET_KEY", key)
	t.Setenv("PAYSTACK_PLAN_MONTHLY", "PLN_monthly123")
	t.Setenv("PAYSTACK_PLAN_YEARLY", "PLN_yearly1234")
	t.Setenv("PAYSTACK_PRICE_MONTHLY_KES", "650")
	t.Setenv("PAYSTACK_PRICE_YEARLY_KES", "6900")
	t.Setenv("PAYSTACK_PRICE_MONTHLY_USD", "5")
	t.Setenv("PAYSTACK_PRICE_YEARLY_USD", "53")
	t.Setenv("BILLING_COUNTRIES", "ke, ug,KE")
}

func TestLoadDefaults(t *testing.T) {
	setBaseEnv(t)
	c, err := Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if c.Env != "development" || c.Port != "8080" || c.Mail.SMTPAddr != "localhost:1025" {
		t.Fatalf("got env=%q port=%q smtp=%q", c.Env, c.Port, c.Mail.SMTPAddr)
	}
}

func TestDatabaseURLRequired(t *testing.T) {
	setBaseEnv(t)
	t.Setenv("DATABASE_URL", "")
	if _, err := Load(); err == nil {
		t.Fatal("expected error when DATABASE_URL is empty")
	}
}

func TestUnsubscribeSecretMustBeStrong(t *testing.T) {
	for _, v := range []string{"", "not-hex", "abcd"} {
		setBaseEnv(t)
		t.Setenv("UNSUBSCRIBE_SECRET", v)
		if _, err := Load(); err == nil {
			t.Errorf("secret %q should be rejected", v)
		}
	}
}

func TestTrustedProxyHeaderIsValidated(t *testing.T) {
	setBaseEnv(t)
	t.Setenv("TRUSTED_PROXY_HEADER", "X-Forwarded-For")
	if _, err := Load(); err == nil {
		t.Fatal("only CF-Connecting-IP should be accepted")
	}
}

func TestCheckTLS(t *testing.T) {
	tests := []struct {
		name, env, url string
		wantErr        bool
	}{
		{"dev allows disable", "development", "postgres://u:p@h/db?sslmode=disable", false},
		{"prod rejects disable", "production", "postgres://u:p@h/db?sslmode=disable", true},
		{"prod rejects missing sslmode", "production", "postgres://u:p@h/db", true},
		{"prod rejects require (no certificate check)", "production", "postgres://u:p@h/db?sslmode=require", true},
		{"prod allows verify-full", "production", "postgres://u:p@h/db?sslmode=verify-full", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := CheckTLS(tt.env, tt.url)
			if (err != nil) != tt.wantErr {
				t.Fatalf("CheckTLS() err=%v, wantErr=%v", err, tt.wantErr)
			}
		})
	}
}

func TestCheckTLSNeverLeaksPassword(t *testing.T) {
	err := CheckTLS("production", "postgres://u:supersecretpw@h/db")
	if err == nil || strings.Contains(err.Error(), "supersecretpw") {
		t.Fatalf("error must exist and must not contain the password, got: %v", err)
	}
}

func TestProductionRequiresHTTPSBaseURL(t *testing.T) {
	setBaseEnv(t)
	t.Setenv("APP_ENV", "production")
	t.Setenv("DATABASE_URL", "postgres://u:p@h/db?sslmode=verify-full")
	t.Setenv("SMTP_ADDR", "smtp.example.com:587")
	t.Setenv("MAIL_FROM", "no-reply@example.com")

	t.Setenv("CONTACT_EMAIL", "hello@example.com")
	t.Setenv("TRUSTED_PROXY_HEADER", "CF-Connecting-IP")
	t.Setenv("PUBLIC_BASE_URL", "http://example.com")
	if _, err := Load(); err == nil {
		t.Fatal("expected error for http base URL in production")
	}
	t.Setenv("PUBLIC_BASE_URL", "https://example.com/")
	c, err := Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if c.Mail.PublicBaseURL != "https://example.com" {
		t.Fatalf("trailing slash not trimmed: %q", c.Mail.PublicBaseURL)
	}
}

func TestPortIsValidated(t *testing.T) {
	for _, bad := range []string{"http", "0", "65536", "-1", "80a", " 8080"} {
		setBaseEnv(t)
		t.Setenv("PORT", bad)
		if _, err := Load(); err == nil {
			t.Errorf("PORT=%q was accepted", bad)
		}
	}
	setBaseEnv(t)
	t.Setenv("PORT", "9090")
	if c, err := Load(); err != nil || c.Port != "9090" {
		t.Fatalf("PORT=9090: port=%q err=%v", c.Port, err)
	}
}

func TestBillingIsOffWithoutAKey(t *testing.T) {
	setBaseEnv(t)
	c, err := Load()
	if err != nil || c.Billing != nil {
		t.Fatalf("billing = %+v, err = %v", c.Billing, err)
	}
}

func TestBillingLoads(t *testing.T) {
	setBaseEnv(t)
	setBillingEnv(t, "sk_test_abc")
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	b := c.Billing
	if b.Plans["month"] != "PLN_monthly123" || b.PricesKES["year"] != 6900 || b.PricesUSD["month"] != 5 || b.PricesUSD["year"] != 53 ||
		strings.Join(b.Countries, ",") != "KE,UG" || b.PaystackURL != "https://api.paystack.co" {
		t.Fatalf("got %+v", b)
	}
}

func TestBillingRejects(t *testing.T) {
	for name, tc := range map[string]struct{ env, key, setting, value string }{
		"live key in development": {"", "sk_live_abc", "", ""},
		"test key in production":  {"production", "sk_test_abc", "", ""},
		"bad plan code":           {"", "sk_test_abc", "PAYSTACK_PLAN_MONTHLY", "monthly"},
		"same plan twice":         {"", "sk_test_abc", "PAYSTACK_PLAN_YEARLY", "PLN_monthly123"},
		"missing price":           {"", "sk_test_abc", "PAYSTACK_PRICE_YEARLY_KES", ""},
		"price in cents":          {"", "sk_test_abc", "PAYSTACK_PRICE_MONTHLY_KES", "65000.5"},
		"missing dollar price":    {"", "sk_test_abc", "PAYSTACK_PRICE_MONTHLY_USD", ""},
		"no countries":            {"", "sk_test_abc", "BILLING_COUNTRIES", " , "},
		"country name":            {"", "sk_test_abc", "BILLING_COUNTRIES", "Kenya"},
	} {
		t.Run(name, func(t *testing.T) {
			setBaseEnv(t)
			setBillingEnv(t, tc.key)
			if tc.setting != "" {
				t.Setenv(tc.setting, tc.value)
			}
			b, err := LoadBilling(tc.env)
			if err == nil {
				t.Fatalf("accepted: %+v", b)
			}
			if strings.Contains(err.Error(), "sk_") && strings.Contains(err.Error(), "abc") {
				t.Fatalf("error leaks the key: %v", err)
			}
		})
	}
}

func TestProductionRequiresContactAndProxyHeader(t *testing.T) {
	for _, missing := range []string{"CONTACT_EMAIL", "TRUSTED_PROXY_HEADER"} {
		setBaseEnv(t)
		t.Setenv("APP_ENV", "production")
		t.Setenv("DATABASE_URL", "postgres://u:p@h/db?sslmode=verify-full")
		t.Setenv("SMTP_ADDR", "smtp.example.com:587")
		t.Setenv("MAIL_FROM", "no-reply@example.com")
		t.Setenv("PUBLIC_BASE_URL", "https://example.com")
		t.Setenv("CONTACT_EMAIL", "hello@example.com")
		t.Setenv("TRUSTED_PROXY_HEADER", "CF-Connecting-IP")
		if _, err := Load(); err != nil {
			t.Fatalf("complete settings: %v", err)
		}
		t.Setenv(missing, "")
		if _, err := Load(); err == nil {
			t.Errorf("no error without %s", missing)
		}
	}
}

func TestPreviousSecret(t *testing.T) {
	setBaseEnv(t)
	if c, err := Load(); err != nil || c.PreviousSecret != nil {
		t.Fatalf("unset: %v %v", c.PreviousSecret, err)
	}
	t.Setenv("UNSUBSCRIBE_SECRET_PREVIOUS", "too-short")
	if _, err := Load(); err == nil {
		t.Error("a weak previous secret was accepted")
	}
	t.Setenv("UNSUBSCRIBE_SECRET_PREVIOUS", strings.Repeat("ab", 32))
	if c, err := Load(); err != nil || len(c.PreviousSecret) != 32 {
		t.Errorf("valid: %v", err)
	}
}
