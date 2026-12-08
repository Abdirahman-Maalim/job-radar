-- Starter companies. Every ATS slug here was checked against the live API.
-- Safe to re-run: existing rows are left alone.
INSERT INTO companies (name, ats, ats_slug) VALUES
    ('Appen',                    'greenhouse', 'appen'),
    ('Boostlingo',               'greenhouse', 'boostlingo'),
    ('Propio Language Services', 'greenhouse', 'propiolanguageservices'),
    ('RWS',                      'lever',      'rws'),
    ('Welocalize',               'lever',      'weloglobal'),
    -- AI-training marketplace: posts language-specific expert roles.
    ('Mercor',                   'ashby',      'mercor'),
    -- Language technology: hires language specialists alongside engineers.
    ('DeepL',                    'ashby',      'deepl')
ON CONFLICT (ats, ats_slug) DO NOTHING;