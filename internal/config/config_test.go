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
	t.Setenv("TRUSTED_PROXY_HEADER", "")
	t.Setenv("PUBLIC_BASE_URL", "")
	t.Setenv("SMTP_ADDR", "")
	t.Setenv("MAIL_FROM", "")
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
