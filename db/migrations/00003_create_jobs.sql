-- +goose Up
CREATE TABLE companies (
    id         uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    name       text        NOT NULL CHECK (length(name) BETWEEN 1 AND 200),
    website    text        CHECK (website ~ '^https://' AND length(website) <= 2048),
    ats        text        NOT NULL CHECK (ats IN ('greenhouse', 'lever', 'ashby', 'workable', 'recruitee',
                           'teamtailor', 'personio', 'breezy', 'bamboohr', 'smartrecruiters', 'html')),
    ats_slug   text        NOT NULL CHECK (length(ats_slug) BETWEEN 1 AND 300),
    active     boolean     NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (ats, ats_slug)
);

CREATE TABLE jobs (
    id            uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id    uuid        REFERENCES companies (id) ON DELETE SET NULL,
    company_name  text        NOT NULL CHECK (length(company_name) BETWEEN 1 AND 200),
    source        text        NOT NULL CHECK (source IN ('greenhouse', 'lever', 'ashby', 'workable', 'recruitee',
                              'teamtailor', 'personio', 'breezy', 'bamboohr', 'smartrecruiters', 'html',
                              'google_alerts', 'adzuna', 'jooble')),
    external_id   text        NOT NULL CHECK (length(external_id) BETWEEN 1 AND 500),
    url           text        NOT NULL CHECK (url ~ '^https?://' AND length(url) <= 2048),
    title         text        NOT NULL CHECK (length(title) BETWEEN 1 AND 300),
    location      text        CHECK (length(location) <= 300),
    description   text        CHECK (length(description) <= 100000),
    fingerprint   bytea       NOT NULL UNIQUE CHECK (length(fingerprint) = 32),
    languages     text[]      NOT NULL DEFAULT '{}',
    service_types text[]      NOT NULL DEFAULT '{}'
                              CHECK (service_types <@ ARRAY['translation', 'interpreting', 'transcription', 'ai_training']),
    work_mode     text        NOT NULL DEFAULT 'unknown'
                              CHECK (work_mode IN ('remote', 'onsite', 'hybrid', 'unknown')),
    countries     text[]      NOT NULL DEFAULT '{}',
    posted_at     timestamptz,
    first_seen_at timestamptz NOT NULL DEFAULT now(),
    last_seen_at  timestamptz NOT NULL DEFAULT now(),
    closed_at     timestamptz,
    UNIQUE (source, external_id)
);
CREATE INDEX jobs_languages_idx  ON jobs USING gin (languages);
CREATE INDEX jobs_first_seen_idx ON jobs (first_seen_at DESC);
CREATE INDEX jobs_company_idx    ON jobs (company_id);

CREATE TABLE job_matches (
    user_id    uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    job_id     uuid        NOT NULL REFERENCES jobs (id) ON DELETE CASCADE,
    matched_at timestamptz NOT NULL DEFAULT now(),
    sent_at    timestamptz,
    PRIMARY KEY (user_id, job_id)
);
CREATE INDEX job_matches_job_idx    ON job_matches (job_id);
CREATE INDEX job_matches_unsent_idx ON job_matches (matched_at) WHERE sent_at IS NULL;

-- +goose Down
DROP TABLE job_matches;
DROP TABLE jobs;
DROP TABLE companies;