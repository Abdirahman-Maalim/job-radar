-- What each limited role may do. Safe to re-run. Run as the database owner (jobradar),
-- after the migrations (the grants name tables) and after the roles exist.
\set ON_ERROR_STOP on

-- All or nothing, so running programs never see a moment without their rights.
BEGIN;

REVOKE ALL ON DATABASE jobradar FROM PUBLIC;
REVOKE CREATE ON SCHEMA public FROM PUBLIC;
GRANT CONNECT ON DATABASE jobradar TO jobradar_app, jobradar_scanner, jobradar_matcher, jobradar_notifier, jobradar_backup;
GRANT USAGE ON SCHEMA public TO jobradar_app, jobradar_scanner, jobradar_matcher, jobradar_notifier;

-- ---------------------------------------------------------------------------
-- API: the only program the internet reaches. It can't change jobs (their links go out in
-- every email) or companies, and it can't change or delete a payment once recorded.
-- First everything is taken away: earlier versions could write to every table, new ones too.
ALTER DEFAULT PRIVILEGES FOR ROLE jobradar IN SCHEMA public REVOKE ALL ON TABLES FROM jobradar_app;
REVOKE ALL ON ALL TABLES IN SCHEMA public FROM jobradar_app;
GRANT SELECT, INSERT, UPDATE, DELETE ON users, email_tokens TO jobradar_app;
GRANT SELECT, INSERT, DELETE ON user_preferences, user_language_pairs, webhook_events TO jobradar_app;
GRANT SELECT, INSERT, UPDATE ON subscriptions TO jobradar_app;
-- The two columns say whether a payment is already there; amounts and people stay unreadable.
GRANT INSERT, SELECT (provider, reference) ON payments TO jobradar_app;
-- The public job pages, and deleting old matches.
GRANT SELECT (id, title, company_name, location, work_mode, url, service_types, languages, posted_at,
              first_seen_at, closed_at, source) ON jobs TO jobradar_app;
GRANT SELECT, DELETE ON job_matches TO jobradar_app;

-- ---------------------------------------------------------------------------
-- Scanner: it handles untrusted internet content, so it gets only what scanning
-- needs. No access to users, preferences, tokens or matches.
GRANT SELECT ON companies TO jobradar_scanner;
-- Only the scan time: which companies exist stays an owner decision (db/seed).
GRANT UPDATE (scanned_at) ON companies TO jobradar_scanner;
GRANT SELECT, INSERT, UPDATE ON jobs TO jobradar_scanner;

-- ---------------------------------------------------------------------------
-- Matcher: reads preferences and jobs, writes matches. Column-level grants let it
-- see a user's id and status, but never their email or name.
GRANT SELECT (id, status, confirmed_at) ON users TO jobradar_matcher;
GRANT SELECT ON user_preferences, user_language_pairs, jobs TO jobradar_matcher;
GRANT SELECT (user_id, job_id), INSERT ON job_matches TO jobradar_matcher;
-- Paid users get instant delivery and more language pairs.
GRANT SELECT (user_id, paid_until) ON subscriptions TO jobradar_matcher;

-- ---------------------------------------------------------------------------
-- Notifier: needs a user's email to send to, but not their name, tokens or
-- language pairs. It can only record what was sent.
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

COMMIT;
