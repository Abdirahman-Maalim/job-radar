package signup

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Abdirahman-Maalim/job-radar/internal/token"
)

// ConsentVersion records which wording of the consent text the user agreed to.
const ConsentVersion = "2026-12-v1"

// maxConfirmLinks is how many confirmation emails one address gets in 24 hours, however many
// different computers fill in the form.
const maxConfirmLinks = 4

var ErrInvalidToken = errors.New("invalid or expired token")

type Store struct{ pool *pgxpool.Pool }

func NewStore(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

// Create registers a pending user and returns a raw confirmation token to email.
// It returns "" when no email should be sent (already active, or a link was sent very recently).
// All SQL uses $1-style parameters: user input is never concatenated into queries.
func (s *Store) Create(ctx context.Context, in Request) (string, error) {
	var raw string
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var userID, status string
		err := tx.QueryRow(ctx, `
			INSERT INTO users (email, name, consent_version)
			VALUES ($1, $2, $3)
			ON CONFLICT (email) DO NOTHING
			RETURNING id`, in.Email, in.Name, ConsentVersion).Scan(&userID)

		switch {
		case err == nil: // new user
			if err := insertPreferences(ctx, tx, userID, in); err != nil {
				return err
			}
		case errors.Is(err, pgx.ErrNoRows): // email already registered
			if err := tx.QueryRow(ctx, `SELECT id, status FROM users WHERE email = $1`, in.Email).
				Scan(&userID, &status); err != nil {
				return err
			}
			if status == "active" {
				return nil
			}
			var enough bool // one link every 2 minutes, and maxConfirmLinks a day
			if err := tx.QueryRow(ctx, `
				SELECT count(*) >= $2 OR coalesce(max(created_at) > now() - interval '2 minutes', false)
				FROM email_tokens
				WHERE user_id = $1 AND purpose = 'confirm' AND created_at > now() - interval '24 hours'`,
				userID, maxConfirmLinks).Scan(&enough); err != nil {
				return err
			}
			if enough {
				// Stops anyone using the form to flood an inbox. Nothing changes either,
				// so the link already sent still confirms exactly what its email listed.
				return nil
			}
			// Not confirmed yet (or unsubscribed): the newest form is what they want, so it
			// replaces the old name and preferences. The new confirmation email lists them,
			// so if someone else submitted this address, its owner sees exactly what the
			// link would turn on before clicking.
			if err := ReplacePreferences(ctx, tx, userID, in); err != nil {
				return err
			}
			// Only the newest link should work.
			if _, err := tx.Exec(ctx, `
				UPDATE email_tokens SET used_at = now()
				WHERE user_id = $1 AND purpose = 'confirm' AND used_at IS NULL`, userID); err != nil {
				return err
			}
		default:
			return err
		}

		t, hash, err := token.New()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO email_tokens (user_id, token_hash, purpose, expires_at)
			VALUES ($1, $2, 'confirm', now() + interval '24 hours')`, userID, hash); err != nil {
			return err
		}
		raw = t
		return nil
	})
	if err != nil {
		return "", fmt.Errorf("signup: create: %w", err)
	}
	return raw, nil
}

// ReplacePreferences overwrites a user's name and preferences with in (already validated).
// Used by re-signup and by self-service updates.
func ReplacePreferences(ctx context.Context, tx pgx.Tx, userID string, in Request) error {
	if _, err := tx.Exec(ctx, `
		UPDATE users SET name = $2, consent_version = $3, consented_at = now(), updated_at = now()
		WHERE id = $1`, userID, in.Name, ConsentVersion); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM user_language_pairs WHERE user_id = $1`, userID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM user_preferences WHERE user_id = $1`, userID); err != nil {
		return err
	}
	return insertPreferences(ctx, tx, userID, in)
}

func insertPreferences(ctx context.Context, tx pgx.Tx, userID string, in Request) error {
	if _, err := tx.Exec(ctx, `
		INSERT INTO user_preferences
			(user_id, service_types, work_types, work_modes, country, city, work_countries, alert_frequency)
		VALUES ($1, $2, $3, $4, $5, NULLIF($6, ''), $7, $8)`,
		userID, in.ServiceTypes, in.WorkTypes, in.WorkModes, in.Country, in.City, in.WorkCountries, in.AlertFrequency,
	); err != nil {
		return err
	}
	for _, p := range in.LanguagePairs {
		if _, err := tx.Exec(ctx, `
			INSERT INTO user_language_pairs (user_id, source_lang, target_lang)
			VALUES ($1, $2, $3)`, userID, p.Source, p.Target); err != nil {
			return err
		}
	}
	return nil
}

// Confirm marks the token used and activates the user, in one transaction.
func (s *Store) Confirm(ctx context.Context, raw string) (userID string, err error) {
	if !token.Valid(raw) {
		return "", ErrInvalidToken
	}
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `
			UPDATE email_tokens SET used_at = now()
			WHERE token_hash = $1 AND purpose = 'confirm' AND used_at IS NULL AND expires_at > now()
			RETURNING user_id`, token.Hash(raw)).Scan(&userID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrInvalidToken
		}
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `
			UPDATE users SET status = 'active', confirmed_at = now(), updated_at = now()
			WHERE id = $1 AND status IN ('pending', 'unsubscribed')`, userID)
		return err
	})
	if errors.Is(err, ErrInvalidToken) {
		return "", ErrInvalidToken
	}
	if err != nil {
		return "", fmt.Errorf("signup: confirm: %w", err)
	}
	return userID, nil
}
