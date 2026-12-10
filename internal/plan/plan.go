// Package plan holds the free and paid plan rules, so every service applies the same ones.
package plan

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	FreeLanguagePairs = 2
	PaidLanguagePairs = 6
)

// Querier is a pool or a transaction.
type Querier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Status is a user's current plan.
type Status struct {
	Paid      bool
	PaidUntil *time.Time // the latest paid_until, even if it is in the past
}

// MaxLanguagePairs is how many language pairs the plan allows.
func (s Status) MaxLanguagePairs() int {
	if s.Paid {
		return PaidLanguagePairs
	}
	return FreeLanguagePairs
}

// Name is "paid" or "free".
func (s Status) Name() string {
	if s.Paid {
		return "paid"
	}
	return "free"
}

// Of returns the user's plan: paid while any subscription's paid_until is in the future.
func Of(ctx context.Context, q Querier, userID string) (Status, error) {
	var until *time.Time
	if err := q.QueryRow(ctx, `SELECT max(paid_until) FROM subscriptions WHERE user_id = $1`, userID).Scan(&until); err != nil {
		return Status{}, err
	}
	return Status{Paid: until != nil && until.After(time.Now()), PaidUntil: until}, nil
}
