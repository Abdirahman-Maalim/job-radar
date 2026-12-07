package config

import (
	"errors"
	"net/url"
	"os"
	"strings"
)

type Config struct {
	Env                string
	Port               string
	DatabaseURL        string
	PublicBaseURL      string
	SMTPAddr           string
	SMTPUsername       string
	SMTPPassword       string
	MailFrom           string
	TrustedProxyHeader string
}

func Load() (Config, error) {
	env := getenv("APP_ENV", "development")
	c := Config{
		Env:                env,
		Port:               getenv("PORT", "8080"),
		DatabaseURL:        os.Getenv("DATABASE_URL"),
		PublicBaseURL:      os.Getenv("PUBLIC_BASE_URL"),
		SMTPAddr:           os.Getenv("SMTP_ADDR"),
		SMTPUsername:       os.Getenv("SMTP_USERNAME"),
		SMTPPassword:       os.Getenv("SMTP_PASSWORD"),
		MailFrom:           os.Getenv("MAIL_FROM"),
		TrustedProxyHeader: os.Getenv("TRUSTED_PROXY_HEADER"),
	}
	// Convenient defaults exist only in development; production must be configured explicitly.
	if env == "development" {
		c.PublicBaseURL = orDefault(c.PublicBaseURL, "http://localhost:8080")
		c.SMTPAddr = orDefault(c.SMTPAddr, "localhost:1025")
		c.MailFrom = orDefault(c.MailFrom, "no-reply@jobradar.local")
	}

	if c.DatabaseURL == "" {
		return c, errors.New("DATABASE_URL is required")
	}
	if err := CheckTLS(env, c.DatabaseURL); err != nil {
		return c, err
	}
	if c.PublicBaseURL == "" || c.SMTPAddr == "" || c.MailFrom == "" {
		return c, errors.New("PUBLIC_BASE_URL, SMTP_ADDR and MAIL_FROM are required outside development")
	}
	if env != "development" && !strings.HasPrefix(c.PublicBaseURL, "https://") {
		return c, errors.New("PUBLIC_BASE_URL must use https outside development")
	}
	switch c.TrustedProxyHeader {
	case "", "CF-Connecting-IP":
	default:
		return c, errors.New("TRUSTED_PROXY_HEADER must be empty or CF-Connecting-IP")
	}
	c.PublicBaseURL = strings.TrimRight(c.PublicBaseURL, "/")
	return c, nil
}

// CheckTLS rejects database URLs that allow unencrypted connections outside development.
// Errors never include the URL, because it contains the password.
func CheckTLS(env, databaseURL string) error {
	if env == "development" {
		return nil
	}
	u, err := url.Parse(databaseURL)
	if err != nil {
		return errors.New("database URL is not a valid URL")
	}

	// verify-full checks the server's certificate AND hostname; "require" only encrypts,
	// so an attacker in the middle could still present their own certificate.
	if u.Query().Get("sslmode") == "verify-full" {
		return nil
	}
	return errors.New("database URL must use sslmode=verify-full outside development")
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func orDefault(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}
