-- +goose Up
-- Paystack card subscriptions renew on Paystack's side; this is their code, used to
-- match later events (cancel, failed renewal) and to open Paystack's manage page.
ALTER TABLE subscriptions ADD COLUMN provider_sub_code text UNIQUE
    CHECK (length(provider_sub_code) BETWEEN 1 AND 100);

-- Every payment received: the record kept for tax. It outlives the account on purpose
-- (tax law asks for years of records), so deleting a user only blanks user_id, and it
-- holds no name, email or card details: just amounts, dates and the two pieces of
-- country evidence (the card's country and the country the user gave).
CREATE TABLE payments (
    id               uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id          uuid        REFERENCES users (id) ON DELETE SET NULL,
    provider         text        NOT NULL CHECK (provider IN ('polar', 'paystack', 'manual')),
    reference        text        NOT NULL CHECK (length(reference) BETWEEN 1 AND 100),
    channel          text        NOT NULL CHECK (length(channel) BETWEEN 1 AND 40),
    billing_interval text        NOT NULL CHECK (billing_interval IN ('month', 'year')),
    currency         text        NOT NULL CHECK (currency ~ '^[A-Z]{3}$'),
    amount           bigint      NOT NULL CHECK (amount > 0),   -- in the currency's subunit (cents)
    fees             bigint      NOT NULL DEFAULT 0 CHECK (fees >= 0),
    payment_country  text        CHECK (payment_country ~ '^[A-Z]{2}$'),  -- from the card or wallet
    declared_country text        CHECK (declared_country ~ '^[A-Z]{2}$'), -- what the user told us
    paid_at          timestamptz NOT NULL,
    created_at       timestamptz NOT NULL DEFAULT now(),
    UNIQUE (provider, reference)
);
CREATE INDEX payments_paid_at_idx ON payments (paid_at);

-- +goose Down
DROP TABLE payments;
ALTER TABLE subscriptions DROP COLUMN provider_sub_code;
