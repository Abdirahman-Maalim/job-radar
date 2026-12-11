-- Creates the limited role the API connects as. Safe to re-run.
-- Run with: make db-roles   (the password comes from APP_DB_PASSWORD, never from this file)
\set ON_ERROR_STOP on
\getenv app_password APP_DB_PASSWORD

SELECT format('CREATE ROLE jobradar_app LOGIN PASSWORD %L', :'app_password')
WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'jobradar_app')
\gexec

ALTER ROLE jobradar_app WITH LOGIN PASSWORD :'app_password'
    NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS
    CONNECTION LIMIT 20;
ALTER ROLE jobradar_app SET statement_timeout = '10s';

REVOKE ALL ON DATABASE jobradar FROM PUBLIC;
GRANT CONNECT ON DATABASE jobradar TO jobradar_app;

REVOKE CREATE ON SCHEMA public FROM PUBLIC;
GRANT USAGE ON SCHEMA public TO jobradar_app;

-- Row access only: no CREATE, DROP, ALTER or TRUNCATE.
GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO jobradar_app;
ALTER DEFAULT PRIVILEGES FOR ROLE jobradar IN SCHEMA public
    GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO jobradar_app;

-- The app must never touch migration history.
SELECT 'REVOKE ALL ON TABLE public.goose_db_version FROM jobradar_app'
WHERE to_regclass('public.goose_db_version') IS NOT NULL
\gexec
-- ---------------------------------------------------------------------------
-- Scanner role: it handles untrusted internet content, so it gets only what
-- scanning needs. No access to users, preferences, tokens or matches.
-- These grants name tables, so run this file after migrations (make db-setup does).
\getenv scanner_password SCANNER_DB_PASSWORD

SELECT format('CREATE ROLE jobradar_scanner LOGIN PASSWORD %L', :'scanner_password')
WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'jobradar_scanner')
\gexec

ALTER ROLE jobradar_scanner WITH LOGIN PASSWORD :'scanner_password'
    NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS
    CONNECTION LIMIT 10;
ALTER ROLE jobradar_scanner SET statement_timeout = '30s';

GRANT CONNECT ON DATABASE jobradar TO jobradar_scanner;
GRANT USAGE ON SCHEMA public TO jobradar_scanner;
GRANT SELECT ON companies TO jobradar_scanner;
-- Only the scan time: which companies exist stays an owner decision (db/seed).
GRANT UPDATE (scanned_at) ON companies TO jobradar_scanner;
GRANT SELECT, INSERT, UPDATE ON jobs TO jobradar_scanner;
-- ---------------------------------------------------------------------------
-- Matcher role: reads preferences and jobs, writes matches. Column-level grants
-- let it see a user's id and status, but never their email or name.
\getenv matcher_password MATCHER_DB_PASSWORD

SELECT format('CREATE ROLE jobradar_matcher LOGIN PASSWORD %L', :'matcher_password')
WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'jobradar_matcher')
\gexec

ALTER ROLE jobradar_matcher WITH LOGIN PASSWORD :'matcher_password'
    NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS
    CONNECTION LIMIT 5;
ALTER ROLE jobradar_matcher SET statement_timeout = '60s';

GRANT CONNECT ON DATABASE jobradar TO jobradar_matcher;
GRANT USAGE ON SCHEMA public TO jobradar_matcher;
GRANT SELECT (id, status, confirmed_at) ON users TO jobradar_matcher;
GRANT SELECT ON user_preferences, user_language_pairs, jobs TO jobradar_matcher;
GRANT SELECT (user_id, job_id), INSERT ON job_matches TO jobradar_matcher;
-- Paid users get instant delivery and more language pairs.
GRANT SELECT (user_id, paid_until) ON subscriptions TO jobradar_matcher;
-- ---------------------------------------------------------------------------
-- Notifier role: needs a user's email to send to, but not their name, tokens or
-- language pairs. It can only record what was sent.
\getenv notifier_password NOTIFIER_DB_PASSWORD

SELECT format('CREATE ROLE jobradar_notifier LOGIN PASSWORD %L', :'notifier_password')
WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'jobradar_notifier')
\gexec

ALTER ROLE jobradar_notifier WITH LOGIN PASSWORD :'notifier_password'
    NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS
    CONNECTION LIMIT 5;
ALTER ROLE jobradar_notifier SET statement_timeout = '60s';

GRANT CONNECT ON DATABASE jobradar TO jobradar_notifier;
GRANT USAGE ON SCHEMA public TO jobradar_notifier;
GRANT SELECT (id, email, status, last_notified_at, notify_failures, notify_lease_until, renewal_reminded_for),
      UPDATE (last_notified_at, notify_failures, notify_lease_until, renewal_reminded_for) ON users TO jobradar_notifier;
-- country: whether the renewal reminder offers M-Pesa (Kenya only).
GRANT SELECT (user_id, alert_frequency, country) ON user_preferences TO jobradar_notifier;
-- source: emails credit the job board a listing came from (Adzuna's terms ask for it).
GRANT SELECT (id, title, company_name, location, url, work_mode, closed_at, posted_at, source) ON jobs TO jobradar_notifier;
GRANT SELECT, UPDATE (sent_at) ON job_matches TO jobradar_notifier;
-- Someone who upgrades gets matches that were waiting for the free plan's delay.
-- The renewal reminder skips people whose card renews by itself.
GRANT SELECT (user_id, paid_until, provider, provider_sub_code, status, cancel_at_period_end)
      ON subscriptions TO jobradar_notifier;