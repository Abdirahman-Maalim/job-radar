package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib" // registers the "pgx" database/sql driver
	"github.com/pressly/goose/v3"

	"github.com/Abdirahman-Maalim/job-radar/db/migrations"
	"github.com/Abdirahman-Maalim/job-radar/internal/config"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(); err != nil {
		logger.Error("migrate failed", "err", err)
		os.Exit(1)
	}
}

func run() error {
	cmd := "up"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}

	env := os.Getenv("APP_ENV")
	if env == "" {
		env = "development"
	}
	dbURL := os.Getenv("MIGRATION_DATABASE_URL")
	if dbURL == "" {
		return errors.New("MIGRATION_DATABASE_URL is required")
	}
	if err := config.CheckTLS(env, dbURL); err != nil {
		return err
	}
	if cmd == "down" && env != "development" {
		return errors.New("down is only allowed when APP_ENV=development")
	}

	db, err := sql.Open("pgx", dbURL)
	if err != nil {
		return errors.New("invalid MIGRATION_DATABASE_URL")
	}
	defer db.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	goose.SetBaseFS(migrations.FS)
	if err := goose.SetDialect("postgres"); err != nil {
		return err
	}

	switch cmd {
	case "up":
		return goose.UpContext(ctx, db, ".")
	case "status":
		return goose.StatusContext(ctx, db, ".")
	case "down":
		return goose.DownContext(ctx, db, ".")
	default:
		return fmt.Errorf("unknown command %q (use up, status or down)", cmd)
	}
}
