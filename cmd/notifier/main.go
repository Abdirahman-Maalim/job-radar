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
	"github.com/Abdirahman-Maalim/job-radar/internal/mail"
	"github.com/Abdirahman-Maalim/job-radar/internal/notifier"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(logger); err != nil {
		logger.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	once := flag.Bool("once", false, "send one round of emails and exit")
	flag.Parse()

	env := config.Env()
	dbURL := os.Getenv("NOTIFIER_DATABASE_URL")
	if dbURL == "" {
		return errors.New("NOTIFIER_DATABASE_URL is required")
	}
	if err := config.CheckTLS(env, dbURL); err != nil {
		return err
	}
	mailCfg, err := config.LoadMail(env)
	if err != nil {
		return err
	}
	secret, err := config.LoadUnsubscribeSecret()
	if err != nil {
		return err
	}
	siteName, err := config.LoadSiteName()
	if err != nil {
		return err
	}
	interval, err := durationEnv("NOTIFY_INTERVAL", 2*time.Minute, 30*time.Second, time.Hour)
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := db.Open(ctx, dbURL, "job-radar-notifier")
	if err != nil {
		return err
	}
	defer pool.Close()

	n := &notifier.Notifier{
		Pool: pool,
		Mailer: mail.SMTP{
			Addr:       mailCfg.SMTPAddr,
			From:       mailCfg.MailFrom,
			FromName:   siteName,
			Username:   mailCfg.SMTPUsername,
			Password:   mailCfg.SMTPPassword,
			RequireTLS: env != "development",
		},
		Secret:   secret,
		BaseURL:  mailCfg.PublicBaseURL,
		SiteName: siteName,
		Logger:   logger,
	}

	for {
		start := time.Now()
		sent, failed, err := n.RunOnce(ctx)
		if err != nil {
			logger.Error("notify round failed", "err", err)
		} else {
			logger.Info("notify round finished", "emails_sent", sent, "failed", failed,
				"duration_ms", time.Since(start).Milliseconds())
		}
		// Reminders before prepaid time runs out: a cheap query, so every round.
		if rSent, rFailed, rErr := n.RemindOnce(ctx); rErr != nil {
			logger.Error("reminder round failed", "err", rErr)
			err = errors.Join(err, rErr)
		} else {
			failed += rFailed
			if rSent+rFailed > 0 {
				logger.Info("reminders sent", "sent", rSent, "failed", rFailed)
			}
		}
		if *once {
			if err == nil && failed > 0 {
				err = fmt.Errorf("%d emails failed", failed)
			}
			return err // in -once mode any failure fails the command (CI relies on this)
		}
		select {
		case <-ctx.Done():
			logger.Info("shutting down")
			return nil
		case <-time.After(interval):
		}
	}
}

// durationEnv reads a duration like "2m" and rejects values outside [minD, maxD].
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
