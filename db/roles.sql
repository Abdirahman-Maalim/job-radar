-- Creates the limited roles the programs connect as. Safe to re-run. Needs a superuser.
-- What each role may do is in grants.sql, which runs after this file.
-- Passwords come from the environment, never from this file. Run with: make db-roles
-- On Kubernetes, CloudNativePG creates these roles instead (deploy/k8s/base/roles.yaml).
\set ON_ERROR_STOP on
\getenv app_password APP_DB_PASSWORD
\getenv scanner_password SCANNER_DB_PASSWORD
\getenv matcher_password MATCHER_DB_PASSWORD
\getenv notifier_password NOTIFIER_DB_PASSWORD

SELECT format('CREATE ROLE %I', r)
FROM unnest(ARRAY['jobradar_app', 'jobradar_scanner', 'jobradar_matcher', 'jobradar_notifier', 'jobradar_backup']) AS r
WHERE NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = r)
\gexec

ALTER ROLE jobradar_app WITH LOGIN PASSWORD :'app_password'
    NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS
    CONNECTION LIMIT 20;
ALTER ROLE jobradar_app SET statement_timeout = '10s';

ALTER ROLE jobradar_scanner WITH LOGIN PASSWORD :'scanner_password'
    NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS
    CONNECTION LIMIT 10;
ALTER ROLE jobradar_scanner SET statement_timeout = '30s';

ALTER ROLE jobradar_matcher WITH LOGIN PASSWORD :'matcher_password'
    NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS
    CONNECTION LIMIT 5;
ALTER ROLE jobradar_matcher SET statement_timeout = '60s';

ALTER ROLE jobradar_notifier WITH LOGIN PASSWORD :'notifier_password'
    NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS
    CONNECTION LIMIT 5;
ALTER ROLE jobradar_notifier SET statement_timeout = '60s';

-- Makes the nightly export on Kubernetes. It exists here only so that grants.sql can name it.
ALTER ROLE jobradar_backup WITH NOLOGIN
    NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS;
