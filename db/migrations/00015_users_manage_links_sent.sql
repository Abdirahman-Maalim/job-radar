-- +goose Up
-- How many settings and delete links were emailed since the last quiet day, so many computers
-- together can't flood one inbox either.
ALTER TABLE users ADD COLUMN manage_links_sent integer NOT NULL DEFAULT 0 CHECK (manage_links_sent >= 0);

-- +goose Down
ALTER TABLE users DROP COLUMN manage_links_sent;
