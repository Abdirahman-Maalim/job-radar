-- Reviewed output of cmd/discover. Every line was checked: careers-page links, or a
-- name guess whose board shows the right company. Loaded by `make db-seed`.
INSERT INTO companies (name, ats, ats_slug) VALUES ('TransPerfect', 'smartrecruiters', 'transperfect') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Keywords Studios', 'smartrecruiters', 'keywordsstudios') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Language Services Associates', 'smartrecruiters', 'languageservicesassociates') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('GLOBO Language Solutions', 'ashby', 'Globo') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Phrase', 'ashby', 'phrase') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('TELUS Digital', 'ashby', 'telus-digital') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Smartling', 'greenhouse', 'smartling') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('ElaN Languages', 'recruitee', 'elan') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Pixelogic Media', 'workable', 'pixelogicmedia') ON CONFLICT (ats, ats_slug) DO NOTHING;
-- 2026-12-09: Lilt was found through its careers-page link. The Workable boards below
-- were confirmed by the board's own registered company name; they had no open jobs that
-- day, which is why discovery (which needs at least one job to trust a guess) skipped
-- them. The scanner now checks them every hour.
INSERT INTO companies (name, ats, ats_slug) VALUES ('Lilt', 'ashby', 'lilt-corporate') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Acolad', 'workable', 'acolad') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Akorbi', 'workable', 'akorbi') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Capita Translation and Interpreting', 'workable', 'capita-translation-and-interpreting') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Gengo', 'workable', 'gengo') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Linguistica International', 'workable', 'linguisticainternational') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Lionbridge', 'workable', 'lionbridge') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('ProTranslating', 'workable', 'protranslating') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('TransPerfect', 'workable', 'transperfect') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Word360', 'workable', 'word360') ON CONFLICT (ats, ats_slug) DO NOTHING;
-- BambooHR and Breezy (step 6b-2b): boards found by the earlier Python tool and checked
-- live before merging.
INSERT INTO companies (name, ats, ats_slug) VALUES ('Day Translations', 'bamboohr', 'daytranslations') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Linguava Interpreters', 'bamboohr', 'linguava') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('CLEAR Global', 'bamboohr', 'clear') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Jeenie', 'breezy', 'jeenie') ON CONFLICT (ats, ats_slug) DO NOTHING;
-- 2026-12-09, after Teamtailor and Personio (step 6b-3): discovery with 10 ATS types,
-- each name guess checked against the board's job titles or registered company name.
INSERT INTO companies (name, ats, ats_slug) VALUES ('Argos Multilingual', 'bamboohr', 'argosmultilingual') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Acclaro', 'bamboohr', 'acclaro') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Datamundi', 'bamboohr', 'datamundi') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Supertext', 'personio', 'supertext') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Lingsoft', 'teamtailor', 'lingsoft') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Plint', 'teamtailor', 'plint') ON CONFLICT (ats, ats_slug) DO NOTHING;

-- Removed: workable/adastra is Adastra (data consulting), not Ad Astra (interpreting).
-- The names differ by one space; it was added on the name match alone. Its jobs go
-- first, so none are left behind without a company to close them. Safe to re-run.
DELETE FROM jobs WHERE company_id IN (SELECT id FROM companies WHERE ats = 'workable' AND ats_slug = 'adastra');
DELETE FROM companies WHERE ats = 'workable' AND ats_slug = 'adastra';
-- Workday and UKG (step 6d), found through the companies' careers-page links, and
-- LanguageWire's Workable board, linked from its careers page.
INSERT INTO companies (name, ats, ats_slug) VALUES ('Centific', 'workday', 'centific.wd1.Centific_Global') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Sorenson Communications', 'ukg', 'recruiting2.SOR1001SORE.1fe5e40e-4e0c-4b11-86e3-9a8e1f396263') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('LanguageWire', 'workable', 'languagewire') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('LanguageLine Solutions', 'workday', 'languageline.wd5.LLS_Careers') ON CONFLICT (ats, ats_slug) DO NOTHING;

-- Paused: Centific's Workday site sits behind a Cloudflare bot check (cf-mitigated:
-- challenge) that only a real browser passes. job-radar doesn't get around such checks,
-- so Centific is no longer scanned, and its jobs are closed so nobody gets alerts for
-- postings we can no longer confirm are open. Reactivate it if the check goes away.
UPDATE companies SET active = false WHERE ats = 'workday' AND ats_slug = 'centific.wd1.Centific_Global';
UPDATE jobs SET closed_at = now()
WHERE closed_at IS NULL
  AND company_id IN (SELECT id FROM companies WHERE ats = 'workday' AND ats_slug = 'centific.wd1.Centific_Global');
