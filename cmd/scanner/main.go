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

	"github.com/Abdirahman-Maalim/job-radar/internal/classify"
	"github.com/Abdirahman-Maalim/job-radar/internal/config"
	"github.com/Abdirahman-Maalim/job-radar/internal/db"
	"github.com/Abdirahman-Maalim/job-radar/internal/scanner"
	"github.com/Abdirahman-Maalim/job-radar/internal/sources"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(logger); err != nil {
		logger.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	once := flag.Bool("once", false, "scan one time and exit")
	reclassify := flag.Bool("reclassify", false, "re-run the classifier over all stored jobs and exit")
	flag.Parse()

	env := os.Getenv("APP_ENV")
	if env == "" {
		env = "development"
	}
	dbURL := os.Getenv("SCANNER_DATABASE_URL")
	if dbURL == "" {
		return errors.New("SCANNER_DATABASE_URL is required")
	}
	if err := config.CheckTLS(env, dbURL); err != nil {
		return err
	}
	interval := time.Hour
	if v := os.Getenv("SCAN_INTERVAL"); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil || d < 5*time.Minute {
			return errors.New("SCAN_INTERVAL must be a duration of at least 5m, such as 1h")
		}
		interval = d
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := db.Open(ctx, dbURL, "job-radar-scanner")
	if err != nil {
		return err
	}
	defer pool.Close()

	store := scanner.NewStore(pool)
	if *reclassify {
		n, err := store.Reclassify(ctx, classify.Apply)
		if err != nil {
			return err
		}
		logger.Info("reclassify finished", "changed", n)
		return nil
	}

	client := sources.NewClient()
	srcs := map[string]sources.Source{
		"greenhouse":      sources.Greenhouse{Client: client},
		"lever":           sources.Lever{Client: client},
		"ashby":           sources.Ashby{Client: client},
		"workable":        sources.Workable{Client: client},
		"smartrecruiters": sources.SmartRecruiters{Client: client},
		"recruitee":       sources.Recruitee{Client: client},
		"breezy":          sources.Breezy{Client: client},
		"bamboohr":        sources.BambooHR{Client: client},
		"teamtailor":      sources.Teamtailor{Client: client},
		"personio":        sources.Personio{Client: client},
		"workday":         sources.Workday{Client: client},
		"ukg":             sources.UKG{Client: client},
	}
	if err := addBoards(srcs, logger); err != nil {
		return err
	}
	s := &scanner.Scanner{
		Store:   store,
		Sources: srcs,

		Logger: logger,
	}

	for {
		s.RunOnce(ctx)
		if *once {
			return nil
		}
		select {
		case <-ctx.Done():
			logger.Info("shutting down")
			return nil
		case <-time.After(interval):
		}
	}
}

// addBoards adds Jooble and Adzuna when their keys are set. Keys live only in the
// environment (.env locally, a Sealed Secret in production) and never in logs.
func addBoards(srcs map[string]sources.Source, logger *slog.Logger) error {
	// One try per request: a board's 429 means today's limit is used up, so a retry
	// would only waste requests.
	client := sources.NewClient()
	client.Attempts = 1

	keys, err := sources.ParseJoobleKeys(os.Getenv("JOOBLE_KEYS"))
	if err != nil {
		return err
	}
	if len(keys) > 0 {
		every, err := durationEnvOr("JOOBLE_SCAN_INTERVAL", 6*time.Hour, time.Hour, 7*24*time.Hour)
		if err != nil {
			return err
		}
		srcs["jooble"] = sources.Jooble{Client: client, Keys: keys, Interval: every}
		logger.Info("jooble enabled", "countries", len(keys), "every", every.String())
	}

	id, key := os.Getenv("ADZUNA_APP_ID"), os.Getenv("ADZUNA_APP_KEY")
	switch {
	case id == "" && key == "":
	case !sources.ValidAdzunaCredentials(id, key):
		return errors.New("ADZUNA_APP_ID and ADZUNA_APP_KEY must both be set, letters and digits only")
	default:
		every, err := durationEnvOr("ADZUNA_SCAN_INTERVAL", 24*time.Hour, time.Hour, 7*24*time.Hour)
		if err != nil {
			return err
		}
		srcs["adzuna"] = sources.Adzuna{Client: client, AppID: id, AppKey: key, Interval: every}
		logger.Info("adzuna enabled", "every", every.String())
	}
	return nil
}

// durationEnvOr reads a duration like "6h", or returns def when unset.
func durationEnvOr(name string, def, minD, maxD time.Duration) (time.Duration, error) {
	v := os.Getenv(name)
	if v == "" {
		return def, nil
	}
	d, err := time.ParseDuration(v)
	if err != nil || d < minD || d > maxD {
		return 0, fmt.Errorf("%s must be a duration between %s and %s, such as 6h", name, minD, maxD)
	}
	return d, nil
}
