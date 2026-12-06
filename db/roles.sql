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