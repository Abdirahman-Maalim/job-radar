-- +goose Up
-- The notifier claims a user with a short lease instead of holding a row lock while it
-- talks to the mail server. Until the lease ends, no other notifier copy picks the user,
-- and confirm or unsubscribe on the same row never wait on an email being sent.
ALTER TABLE users ADD COLUMN notify_lease_until timestamptz;

-- +goose Down
ALTER TABLE users DROP COLUMN notify_lease_until;
