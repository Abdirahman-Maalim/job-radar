package config

import (
	"encoding/hex"
	"errors"
	"net/url"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	Env                string
	Port               string
	DatabaseURL        string
	TrustedProxyHeader string
	Mail               MailConfig
	UnsubscribeSecret  []byte
}

// MailConfig is shared by every service that sends email.
type MailConfig struct {
	PublicBaseURL string
	SMTPAddr      string
	SMTPUsername  string
	SMTPPassword  string
	MailFrom      string
}

// Env returns APP_ENV, defaulting to development.
func Env() string { return getenv("APP_ENV", "development") }

// Load reads the API's configuration.
func Load() (Config, error) {
	env := Env()
	c := Config{
		Env:                env,
		Port:               getenv("PORT", "8080"),
		DatabaseURL:        os.Getenv("DATABASE_URL"),
		TrustedProxyHeader: os.Getenv("TRUSTED_PROXY_HEADER"),
	}
	if p, err := strconv.Atoi(c.Port); err != nil || p < 1 || p > 65535 {
		return c, errors.New("PORT must be a number from 1 to 65535")
	}
	if c.DatabaseURL == "" {
		return c, errors.New("DATABASE_URL is required")
	}
	if err := CheckTLS(env, c.DatabaseURL); err != nil {
		return c, err
	}
	switch c.TrustedProxyHeader {
	case "", "CF-Connecting-IP":
	default:
		return c, errors.New("TRUSTED_PROXY_HEADER must be empty or CF-Connecting-IP")
	}
	var err error
	if c.Mail, err = LoadMail(env); err != nil {
		return c, err
	}
	if c.UnsubscribeSecret, err = LoadUnsubscribeSecret(); err != nil {
		return c, err
	}
	return c, nil
}

// LoadMail reads the email settings. Convenient defaults exist only in development.
func LoadMail(env string) (MailConfig, error) {
	m := MailConfig{
		PublicBaseURL: os.Getenv("PUBLIC_BASE_URL"),
		SMTPAddr:      os.Getenv("SMTP_ADDR"),
		SMTPUsername:  os.Getenv("SMTP_USERNAME"),
		SMTPPassword:  os.Getenv("SMTP_PASSWORD"),
		MailFrom:      os.Getenv("MAIL_FROM"),
	}
	if env == "development" {
		m.PublicBaseURL = orDefault(m.PublicBaseURL, "http://localhost:8080")
		m.SMTPAddr = orDefault(m.SMTPAddr, "localhost:1025")
		m.MailFrom = orDefault(m.MailFrom, "no-reply@jobradar.local")
	}
	if m.PublicBaseURL == "" || m.SMTPAddr == "" || m.MailFrom == "" {
		return m, errors.New("PUBLIC_BASE_URL, SMTP_ADDR and MAIL_FROM are required outside development")
	}
	if env != "development" && !strings.HasPrefix(m.PublicBaseURL, "https://") {
		return m, errors.New("PUBLIC_BASE_URL must use https outside development")
	}
	m.PublicBaseURL = strings.TrimRight(m.PublicBaseURL, "/")
	return m, nil
}

// LoadUnsubscribeSecret reads the key that signs unsubscribe links: at least 32 random bytes, hex-encoded.
func LoadUnsubscribeSecret() ([]byte, error) {
	b, err := hex.DecodeString(os.Getenv("UNSUBSCRIBE_SECRET"))
	if err != nil || len(b) < 32 {
		return nil, errors.New("UNSUBSCRIBE_SECRET must be at least 32 random bytes in hex (openssl rand -hex 32)")
	}
	return b, nil
}

// CheckTLS rejects database URLs that allow unverified connections outside development.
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
