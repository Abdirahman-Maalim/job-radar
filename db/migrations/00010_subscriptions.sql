-- +goose Up
-- Paid plans. A user is on the paid plan while any of their subscriptions has
-- paid_until in the future; everyone else is on the free plan. Only payment-provider
-- webhooks (and an admin, for 'manual') write here, never the user's own requests.
CREATE TABLE subscriptions (
    id                   uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id              uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    -- polar: card payments. paystack: M-Pesa later. manual: gifted or paid outside the site.
    provider             text        NOT NULL CHECK (provider IN ('polar', 'paystack', 'manual')),
    provider_id          text        NOT NULL CHECK (length(provider_id) BETWEEN 1 AND 200),
    status               text        NOT NULL CHECK (length(status) BETWEEN 1 AND 40),
    paid_until           timestamptz NOT NULL,
    cancel_at_period_end boolean     NOT NULL DEFAULT false,
    -- The provider's time for the newest event applied, so late, out-of-order
    -- webhooks can't roll a subscription back.
    last_event_at        timestamptz,
    created_at           timestamptz NOT NULL DEFAULT now(),
    updated_at           timestamptz NOT NULL DEFAULT now(),
    UNIQUE (provider, provider_id)
);
CREATE INDEX subscriptions_user_paid_idx ON subscriptions (user_id, paid_until);

-- Webhook ids already handled, so a provider's retries are applied once.
CREATE TABLE webhook_events (
    provider    text        NOT NULL,
    event_id    text        NOT NULL CHECK (length(event_id) BETWEEN 1 AND 200),
    received_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (provider, event_id)
);

-- +goose Down
DROP TABLE webhook_events;
DROP TABLE subscriptions;
