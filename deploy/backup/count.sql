-- What a restored copy is compared by.
SELECT 'users ' || count(*) FROM users UNION ALL
SELECT 'subscriptions ' || count(*) FROM subscriptions UNION ALL
SELECT 'companies ' || count(*) FROM companies UNION ALL
SELECT 'jobs ' || count(*) FROM jobs UNION ALL
SELECT 'job_matches ' || count(*) FROM job_matches UNION ALL
SELECT 'migration ' || max(version_id) FROM goose_db_version;
