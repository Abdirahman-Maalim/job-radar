-- +goose Up
-- The paid_until date we last sent a "your instant alerts end soon" reminder for, so each
-- prepaid period (M-Pesa, or a card subscription that was cancelled) gets one reminder.
-- Paying again moves paid_until, which makes the next period due for its own reminder.
ALTER TABLE users ADD COLUMN renewal_reminded_for timestamptz;

-- +goose Down
ALTER TABLE users DROP COLUMN renewal_reminded_for;
