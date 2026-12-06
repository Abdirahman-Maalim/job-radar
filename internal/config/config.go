package config

import (
	"errors"
	"net/url"
	"os"
)

type Config struct {
	Env         string
	Port        string
	DatabaseURL string
}

func Load() (Config, error) {
	c := Config{
		Env:         getenv("APP_ENV", "development"),
		Port:        getenv("PORT", "8080"),
		DatabaseURL: os.Getenv("DATABASE_URL"),
	}
	if c.DatabaseURL == "" {
		return c, errors.New("DATABASE_URL is required")
	}
	if err := CheckTLS(c.Env, c.DatabaseURL); err != nil {
		return c, err
	}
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
	switch u.Query().Get("sslmode") {
	case "require", "verify-ca", "verify-full":
		return nil
	}
	return errors.New("database URL must use sslmode=require, verify-ca or verify-full outside development")
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
