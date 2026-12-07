package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Abdirahman-Maalim/job-radar/internal/config"
	"github.com/Abdirahman-Maalim/job-radar/internal/db"
	"github.com/Abdirahman-Maalim/job-radar/internal/matcher"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(logger); err != nil {
		logger.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	once := flag.Bool("once", false, "match one time and exit")
	flag.Parse()

	env := os.Getenv("APP_ENV")
	if env == "" {
		env = "development"
	}
	dbURL := os.Getenv("MATCHER_DATABASE_URL")
	if dbURL == "" {
		return errors.New("MATCHER_DATABASE_URL is required")
	}
	if err := config.CheckTLS(env, dbURL); err != nil {
		return err
	}
	interval, err := durationEnv("MATCH_INTERVAL", 5*time.Minute, time.Minute, 24*time.Hour)
	if err != nil {
		return err
	}
	delay, err := durationEnv("FREE_DELIVERY_DELAY", 0, 0, 72*time.Hour)
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := db.Open(ctx, dbURL, "job-radar-matcher")
	if err != nil {
		return err
	}
	defer pool.Close()

	m := matcher.New(pool, delay)
	for {
		start := time.Now()
		n, err := m.Run(ctx)
		if err != nil {
			logger.Error("match failed", "err", err)
		} else {
			logger.Info("match finished", "new_matches", n, "duration_ms", time.Since(start).Milliseconds())
		}
		if *once {
			return err // in -once mode a failure must fail the command (CI relies on this)
		}
		select {
		case <-ctx.Done():
			logger.Info("shutting down")
			return nil
		case <-time.After(interval):
		}
	}
}

// durationEnv reads a duration like "5m" or "12h" and rejects values outside [minD, maxD].
func durationEnv(key string, def, minD, maxD time.Duration) (time.Duration, error) {
	v := os.Getenv(key)
	if v == "" {
		return def, nil
	}
	d, err := time.ParseDuration(v)
	if err != nil || d < minD || d > maxD {
		return 0, fmt.Errorf("%s must be a duration between %s and %s", key, minD, maxD)
	}
	return d, nil
}
