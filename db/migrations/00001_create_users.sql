-- +goose Up
CREATE TABLE users (
    id              uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    email           text        NOT NULL UNIQUE
                                CHECK (length(email) BETWEEN 3 AND 254 AND email = lower(email)),
    name            text        NOT NULL CHECK (length(name) BETWEEN 1 AND 100),
    status          text        NOT NULL DEFAULT 'pending'
                                CHECK (status IN ('pending', 'active', 'unsubscribed')),
    consent_version text        NOT NULL,
    consented_at    timestamptz NOT NULL DEFAULT now(),
    confirmed_at    timestamptz,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE user_preferences (
    user_id         uuid        PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    service_types   text[]      NOT NULL CHECK (cardinality(service_types) >= 1
                                AND service_types <@ ARRAY['translation', 'interpreting', 'transcription', 'ai_training']),
    work_types      text[]      NOT NULL CHECK (cardinality(work_types) >= 1
                                AND work_types <@ ARRAY['freelance', 'full_time', 'part_time']),
    work_modes      text[]      NOT NULL CHECK (cardinality(work_modes) >= 1
                                AND work_modes <@ ARRAY['remote', 'onsite', 'hybrid']),
    country         text        NOT NULL CHECK (country ~ '^[A-Z]{2}$'),
    city            text        CHECK (length(city) <= 100),
    work_countries  text[]      NOT NULL DEFAULT '{}' CHECK (cardinality(work_countries) <= 50),
    alert_frequency text        NOT NULL DEFAULT 'instant'
                                CHECK (alert_frequency IN ('instant', 'daily', 'weekly')),
    updated_at      timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE user_language_pairs (
    id          uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    source_lang text        NOT NULL CHECK (source_lang ~ '^[a-z]{2,3}$'),
    target_lang text        NOT NULL CHECK (target_lang ~ '^[a-z]{2,3}$'),
    created_at  timestamptz NOT NULL DEFAULT now(),
    CHECK (source_lang <> target_lang),
    UNIQUE (user_id, source_lang, target_lang)
);

-- +goose Down
DROP TABLE user_language_pairs;
DROP TABLE user_preferences;
DROP TABLE users;