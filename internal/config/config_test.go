package config

import (
	"strings"
	"testing"
)

func TestLoadDefaults(t *testing.T) {
	t.Setenv("APP_ENV", "")
	t.Setenv("PORT", "")
	t.Setenv("DATABASE_URL", "postgres://u:p@localhost:5432/db?sslmode=disable")
	c, err := Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if c.Env != "development" || c.Port != "8080" {
		t.Fatalf("got env=%q port=%q", c.Env, c.Port)
	}
}

func TestDatabaseURLRequired(t *testing.T) {
	t.Setenv("APP_ENV", "")
	t.Setenv("DATABASE_URL", "")
	if _, err := Load(); err == nil {
		t.Fatal("expected error when DATABASE_URL is empty")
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
		{"prod rejects prefer", "production", "postgres://u:p@h/db?sslmode=prefer", true},
		{"prod allows require", "production", "postgres://u:p@h/db?sslmode=require", false},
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
	t.Setenv("APP_ENV", "production")
	t.Setenv("DATABASE_URL", "postgres://u:p@h/db?sslmode=require")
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
	if c.PublicBaseURL != "https://example.com" {
		t.Fatalf("trailing slash not trimmed: %q", c.PublicBaseURL)
	}
}
