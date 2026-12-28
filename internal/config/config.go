package config

import (
	"encoding/hex"
	"errors"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Env                string
	Port               string
	DatabaseURL        string
	TrustedProxyHeader string
	Mail               MailConfig
	UnsubscribeSecret  []byte
	PreviousSecret     []byte         // the key before the last change (UNSUBSCRIBE_SECRET_PREVIOUS); nil if never changed
	Billing            *BillingConfig // nil: the paid plan isn't sold (no Paystack settings)
	SiteName           string         // shown on pages and in emails (SITE_NAME)
	ContactEmail       string         // shown on the privacy page (CONTACT_EMAIL)
	// CountryHeader is the request header our proxy sets to the visitor's country, e.g.
	// Cloudflare's CF-IPCountry (VISITOR_COUNTRY_HEADER). Only set it behind a proxy that
	// overwrites the header, or visitors could set it themselves. It only picks wording.
	CountryHeader string
	// PublicJobsDelay is how long new jobs are kept off the public pages (PUBLIC_JOBS_DELAY).
	PublicJobsDelay time.Duration
}

// BillingConfig is how the paid plan is sold through Paystack.
type BillingConfig struct {
	SecretKey   string            // sk_test_… or sk_live_…; never logged
	Plans       map[string]string // interval ("month", "year") -> Paystack plan code, in USD
	PricesKES   map[string]int64  // interval -> M-Pesa price in whole KES
	PricesUSD   map[string]int64  // interval -> card price in whole USD
	Countries   []string          // where the paid plan is sold (ISO codes)
	PaystackURL string            // https://api.paystack.co; tests use a fake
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
	if c.PublicJobsDelay, err = time.ParseDuration(getenv("PUBLIC_JOBS_DELAY", "24h")); err != nil || c.PublicJobsDelay < 0 || c.PublicJobsDelay > 30*24*time.Hour {
		return c, errors.New("PUBLIC_JOBS_DELAY must be a duration from 0s to 720h, such as 24h")
	}
	if c.Mail, err = LoadMail(env); err != nil {
		return c, err
	}
	if c.UnsubscribeSecret, err = LoadUnsubscribeSecret(); err != nil {
		return c, err
	}
	if os.Getenv("UNSUBSCRIBE_SECRET_PREVIOUS") != "" {
		if c.PreviousSecret, err = loadSecret("UNSUBSCRIBE_SECRET_PREVIOUS"); err != nil {
			return c, err
		}
	}
	if c.Billing, err = LoadBilling(env); err != nil {
		return c, err
	}
	if c.SiteName, err = LoadSiteName(); err != nil {
		return c, err
	}
	c.CountryHeader = strings.TrimSpace(os.Getenv("VISITOR_COUNTRY_HEADER"))
	if c.CountryHeader != "" && !headerNameRe.MatchString(c.CountryHeader) {
		return c, errors.New("VISITOR_COUNTRY_HEADER must be a header name such as CF-IPCountry")
	}
	c.ContactEmail = strings.TrimSpace(os.Getenv("CONTACT_EMAIL"))
	if c.ContactEmail != "" && !contactRe.MatchString(c.ContactEmail) {
		return c, errors.New("CONTACT_EMAIL must be a plain email address")
	}
	if env != "development" {
		// People must be able to reach someone about their data.
		if c.ContactEmail == "" {
			return c, errors.New("CONTACT_EMAIL is required outside development")
		}
		// Without it every visitor looks like the proxy, and they all share one rate limit.
		if c.TrustedProxyHeader == "" {
			return c, errors.New("TRUSTED_PROXY_HEADER is required outside development")
		}
	}
	return c, nil
}

var (
	headerNameRe = regexp.MustCompile(`^[A-Za-z0-9-]{1,64}$`)
	contactRe    = regexp.MustCompile(`^[A-Za-z0-9._%+-]{1,64}@[A-Za-z0-9.-]{1,190}\.[A-Za-z]{2,24}$`)
	planCodeRe   = regexp.MustCompile(`^PLN_[a-z0-9]{6,40}$`)
	countryRe    = regexp.MustCompile(`^[A-Z]{2}$`)
)

// LoadBilling reads the Paystack settings. With no PAYSTACK_SECRET_KEY the paid plan
// simply isn't offered; with one, every other setting must be present and valid. Error
// messages name the setting, never its value.
func LoadBilling(env string) (*BillingConfig, error) {
	key := os.Getenv("PAYSTACK_SECRET_KEY")
	if key == "" {
		return nil, nil
	}
	// A live key outside production would take real money from tests; a test key in
	// production would hand out the paid plan for fake payments.
	switch {
	case env == "production" && !strings.HasPrefix(key, "sk_live_"):
		return nil, errors.New("PAYSTACK_SECRET_KEY must be a live key (sk_live_) in production")
	case env != "production" && !strings.HasPrefix(key, "sk_test_"):
		return nil, errors.New("PAYSTACK_SECRET_KEY must be a test key (sk_test_) outside production")
	}
	b := &BillingConfig{SecretKey: key, Plans: map[string]string{}, PricesKES: map[string]int64{},
		PricesUSD: map[string]int64{}, PaystackURL: "https://api.paystack.co"}
	for interval, name := range map[string]string{"month": "MONTHLY", "year": "YEARLY"} {
		code := os.Getenv("PAYSTACK_PLAN_" + name)
		if !planCodeRe.MatchString(code) {
			return nil, errors.New("PAYSTACK_PLAN_" + name + " must be a Paystack plan code (PLN_…)")
		}
		for currency, prices := range map[string]map[string]int64{"KES": b.PricesKES, "USD": b.PricesUSD} {
			setting := "PAYSTACK_PRICE_" + name + "_" + currency
			price, err := strconv.ParseInt(os.Getenv(setting), 10, 64)
			if err != nil || price < 1 || price > 1_000_000 {
				return nil, errors.New(setting + " must be the price in whole " + currency)
			}
			prices[interval] = price
		}
		b.Plans[interval] = code
	}
	if b.Plans["month"] == b.Plans["year"] {
		return nil, errors.New("PAYSTACK_PLAN_MONTHLY and PAYSTACK_PLAN_YEARLY must be different plans")
	}
	for _, c := range strings.Split(os.Getenv("BILLING_COUNTRIES"), ",") {
		c = strings.ToUpper(strings.TrimSpace(c))
		if c == "" {
			continue
		}
		if !countryRe.MatchString(c) {
			return nil, errors.New("BILLING_COUNTRIES must be two-letter country codes separated by commas")
		}
		if !slices.Contains(b.Countries, c) {
			b.Countries = append(b.Countries, c)
		}
	}
	if len(b.Countries) == 0 {
		return nil, errors.New("BILLING_COUNTRIES must list at least one country")
	}
	return b, nil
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

// LoadSiteName reads SITE_NAME, the name on pages and the sender name on emails.
func LoadSiteName() (string, error) {
	name := orDefault(strings.TrimSpace(os.Getenv("SITE_NAME")), "LanguageJobs")
	if len(name) > 60 || strings.ContainsAny(name, "<>\"\r\n") {
		return "", errors.New("SITE_NAME must be at most 60 characters, without <, >, quotes or line breaks")
	}
	return name, nil
}

// LoadUnsubscribeSecret reads the key that signs the links in emails: at least 32 random bytes, hex-encoded.
func LoadUnsubscribeSecret() ([]byte, error) { return loadSecret("UNSUBSCRIBE_SECRET") }

func loadSecret(name string) ([]byte, error) {
	b, err := hex.DecodeString(os.Getenv(name))
	if err != nil || len(b) < 32 {
		return nil, errors.New(name + " must be at least 32 random bytes in hex (openssl rand -hex 32)")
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
