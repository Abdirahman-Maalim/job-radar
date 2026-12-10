package main

import (
	"context"
	"errors"
	"flag"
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
	s := &scanner.Scanner{
		Store: store,
		Sources: map[string]sources.Source{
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
		},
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
