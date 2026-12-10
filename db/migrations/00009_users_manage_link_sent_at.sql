-- +goose Up
-- When a "manage your alerts" link was last emailed on request, so the form can't be
-- used to flood an inbox (one link per address every few minutes).
ALTER TABLE users ADD COLUMN manage_link_sent_at timestamptz;

-- +goose Down
ALTER TABLE users DROP COLUMN manage_link_sent_at;
