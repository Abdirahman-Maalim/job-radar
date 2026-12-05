package config

import (
	"errors"
	"os"
)

// Config holds settings read from environment variables.
type Config struct {
	Env         string // development | production
	Port        string
	DatabaseURL string
}

// Load reads the config and checks required values.
func Load() (Config, error) {
	c := Config{
		Env:         getenv("APP_ENV", "development"),
		Port:        getenv("PORT", "8080"),
		DatabaseURL: os.Getenv("DATABASE_URL"),
	}
	if c.DatabaseURL == "" && c.Env != "development" {
		return c, errors.New("DATABASE_URL is required outside development")
	}
	return c, nil
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
