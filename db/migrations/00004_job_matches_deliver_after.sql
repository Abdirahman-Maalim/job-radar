-- +goose Up
ALTER TABLE job_matches ADD COLUMN deliver_after timestamptz NOT NULL DEFAULT now();
DROP INDEX job_matches_unsent_idx;
-- The notifier asks "which unsent matches are due?", so index exactly that.
CREATE INDEX job_matches_due_idx ON job_matches (deliver_after) WHERE sent_at IS NULL;

-- +goose Down
DROP INDEX job_matches_due_idx;
CREATE INDEX job_matches_unsent_idx ON job_matches (matched_at) WHERE sent_at IS NULL;
ALTER TABLE job_matches DROP COLUMN deliver_after;