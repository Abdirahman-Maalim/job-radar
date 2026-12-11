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
-- Job boards, one row per country. A row is scanned only when its key is set
-- (JOOBLE_KEYS has a key per country; Adzuna's one key covers all its countries), so
-- these are safe to have without keys. Each scan makes one request per search word
-- (sources.BoardQueries, 4 today): mind the free plans' limits. Jooble: 100 requests a
-- day per country key, scanned every 6 hours = 16 (24 where local words are added). Adzuna: check your dashboard; 5
-- countries once a day = 20 a day.
INSERT INTO companies (name, ats, ats_slug, website) VALUES
    ('Jooble (United States)',  'jooble', 'us', 'https://jooble.org'),
    ('Jooble (United Kingdom)', 'jooble', 'gb', 'https://uk.jooble.org'),
    ('Jooble (Canada)',         'jooble', 'ca', 'https://ca.jooble.org'),
    ('Jooble (Australia)',      'jooble', 'au', 'https://au.jooble.org'),
    ('Jooble (Kenya)',          'jooble', 'ke', 'https://ke.jooble.org'),
    ('Jooble (Nigeria)',        'jooble', 'ng', 'https://ng.jooble.org'),
    ('Jooble (South Africa)',   'jooble', 'za', 'https://za.jooble.org'),
    ('Jooble (UAE)',            'jooble', 'ae', 'https://ae.jooble.org'),
    ('Adzuna (United Kingdom)', 'adzuna', 'gb', 'https://www.adzuna.co.uk'),
    ('Adzuna (United States)',  'adzuna', 'us', 'https://www.adzuna.com'),
    ('Adzuna (Canada)',         'adzuna', 'ca', 'https://www.adzuna.ca'),
    ('Adzuna (Australia)',      'adzuna', 'au', 'https://www.adzuna.com.au'),
    ('Adzuna (South Africa)',   'adzuna', 'za', 'https://www.adzuna.co.za')
ON CONFLICT (ats, ats_slug) DO NOTHING;

-- European Jooble countries. Each also searches in its own language (sources.localQueries:
-- "Dolmetscher", "traducteur", ...), so a scan is 5-6 requests: still far below 100 a day.
INSERT INTO companies (name, ats, ats_slug, website) VALUES
    ('Jooble (Germany)',     'jooble', 'de', 'https://de.jooble.org'),
    ('Jooble (France)',      'jooble', 'fr', 'https://fr.jooble.org'),
    ('Jooble (Netherlands)', 'jooble', 'nl', 'https://nl.jooble.org'),
    ('Jooble (Ireland)',     'jooble', 'ie', 'https://ie.jooble.org'),
    ('Jooble (Spain)',       'jooble', 'es', 'https://es.jooble.org'),
    ('Jooble (Italy)',       'jooble', 'it', 'https://it.jooble.org'),
    ('Jooble (Belgium)',     'jooble', 'be', 'https://be.jooble.org'),
    ('Jooble (Sweden)',      'jooble', 'se', 'https://se.jooble.org')
ON CONFLICT (ats, ats_slug) DO NOTHING;
