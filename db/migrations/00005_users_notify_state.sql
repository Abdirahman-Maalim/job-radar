-- +goose Up
ALTER TABLE users
    ADD COLUMN last_notified_at timestamptz,
    ADD COLUMN notify_failures  integer NOT NULL DEFAULT 0 CHECK (notify_failures >= 0);

-- +goose Down
ALTER TABLE users DROP COLUMN notify_failures, DROP COLUMN last_notified_at;