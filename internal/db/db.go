package db

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// startTimeout is how long Open waits for the database to answer.
const startTimeout = 30 * time.Second

// Open creates a bounded connection pool and waits until the database answers.
func Open(ctx context.Context, databaseURL, appName string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		// Don't wrap err: parse errors can echo the URL, including the password.
		return nil, errors.New("db: invalid database URL")
	}
	cfg.MaxConns = 10
	cfg.MinConns = 0
	cfg.MaxConnLifetime = time.Hour
	cfg.MaxConnIdleTime = 5 * time.Minute
	cfg.HealthCheckPeriod = time.Minute
	cfg.ConnConfig.ConnectTimeout = 5 * time.Second
	cfg.ConnConfig.RuntimeParams["application_name"] = appName

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("db: create pool: %w", err)
	}

	// Keep trying: in Kubernetes a new pod's connections are refused until its network
	// policies are in place, a moment after it starts.
	waitCtx, cancel := context.WithTimeout(ctx, startTimeout)
	defer cancel()
	for {
		err := pool.Ping(waitCtx)
		if err == nil {
			return pool, nil
		}
		select {
		case <-waitCtx.Done():
			pool.Close()
			return nil, fmt.Errorf("db: ping: %w", err)
		case <-time.After(time.Second):
		}
	}
}
