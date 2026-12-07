-- Fixed test data: exactly 2 matches are expected (jobs 1 and 5 for the active user).
INSERT INTO users (id, email, name, status, consent_version, confirmed_at) VALUES
    ('00000000-0000-0000-0000-000000000001', 'active@example.com',  'Active',  'active',  'test', now()),
    ('00000000-0000-0000-0000-000000000002', 'pending@example.com', 'Pending', 'pending', 'test', NULL);

INSERT INTO user_preferences (user_id, service_types, work_types, work_modes, country) VALUES
    ('00000000-0000-0000-0000-000000000001', '{interpreting}', '{freelance}', '{remote}', 'KE'),
    ('00000000-0000-0000-0000-000000000002', '{interpreting}', '{freelance}', '{remote}', 'KE');

INSERT INTO user_language_pairs (user_id, source_lang, target_lang) VALUES
    ('00000000-0000-0000-0000-000000000001', 'en', 'so'),
    ('00000000-0000-0000-0000-000000000002', 'en', 'so');

INSERT INTO jobs (company_name, source, external_id, url, title, fingerprint, languages, service_types, work_mode) VALUES
    ('Acme', 'greenhouse', '1', 'https://example.com/1', 'Somali Interpreter',          decode(repeat('01', 32), 'hex'), '{so}', '{interpreting}', 'remote'),  -- match
    ('Acme', 'greenhouse', '2', 'https://example.com/2', 'Spanish Interpreter',         decode(repeat('02', 32), 'hex'), '{es}', '{interpreting}', 'remote'),  -- wrong language
    ('Acme', 'greenhouse', '3', 'https://example.com/3', 'Somali Translator',           decode(repeat('03', 32), 'hex'), '{so}', '{translation}',  'remote'),  -- wrong service
    ('Acme', 'greenhouse', '4', 'https://example.com/4', 'Somali Interpreter, onsite',  decode(repeat('04', 32), 'hex'), '{so}', '{interpreting}', 'onsite'),  -- wrong work mode
    ('Acme', 'greenhouse', '5', 'https://example.com/5', 'Somali Interpreter (any)',    decode(repeat('05', 32), 'hex'), '{so}', '{interpreting}', 'unknown'); -- match (mode unknown)