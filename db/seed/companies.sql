-- Starter companies. ATS and slugs were verified by the earlier Python version.
-- Safe to re-run: existing rows are left alone.
INSERT INTO companies (name, ats, ats_slug) VALUES
    ('Appen',                    'greenhouse', 'appen'),
    ('Boostlingo',               'greenhouse', 'boostlingo'),
    ('Propio Language Services', 'greenhouse', 'propiolanguageservices'),
    ('RWS',                      'lever',      'rws'),
    ('Welocalize',               'lever',      'weloglobal')
ON CONFLICT (ats, ats_slug) DO NOTHING;