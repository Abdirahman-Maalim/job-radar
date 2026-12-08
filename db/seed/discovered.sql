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
