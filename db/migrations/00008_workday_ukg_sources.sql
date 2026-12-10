-- +goose Up
-- Two more careers systems: Workday and UKG (UltiPro), used by many large employers.
-- ats_slug for these packs several parts ("tenant.wd1.site", "recruiting2.TENANT.board"),
-- which the length limit already allows.
ALTER TABLE companies DROP CONSTRAINT companies_ats_check;
ALTER TABLE companies ADD CONSTRAINT companies_ats_check CHECK (ats IN (
    'greenhouse', 'lever', 'ashby', 'workable', 'recruitee', 'teamtailor', 'personio',
    'breezy', 'bamboohr', 'smartrecruiters', 'html', 'workday', 'ukg'));

ALTER TABLE jobs DROP CONSTRAINT jobs_source_check;
ALTER TABLE jobs ADD CONSTRAINT jobs_source_check CHECK (source IN (
    'greenhouse', 'lever', 'ashby', 'workable', 'recruitee', 'teamtailor', 'personio',
    'breezy', 'bamboohr', 'smartrecruiters', 'html', 'google_alerts', 'adzuna', 'jooble',
    'workday', 'ukg'));

-- BambooHR job ids are small per-company numbers, so they now carry the company slug
-- ("acclaro:41"). Rename existing rows in place, so the next scan updates them instead
-- of adding them again and re-sending jobs people already got.
UPDATE jobs j SET external_id = lower(c.ats_slug) || ':' || j.external_id
FROM companies c
WHERE j.company_id = c.id AND j.source = 'bamboohr' AND j.external_id NOT LIKE '%:%';

-- +goose Down
UPDATE jobs SET external_id = split_part(external_id, ':', 2)
WHERE source = 'bamboohr' AND external_id LIKE '%:%';

-- Fails on purpose while Workday or UKG rows exist: remove them deliberately first.
ALTER TABLE jobs DROP CONSTRAINT jobs_source_check;
ALTER TABLE jobs ADD CONSTRAINT jobs_source_check CHECK (source IN (
    'greenhouse', 'lever', 'ashby', 'workable', 'recruitee', 'teamtailor', 'personio',
    'breezy', 'bamboohr', 'smartrecruiters', 'html', 'google_alerts', 'adzuna', 'jooble'));

ALTER TABLE companies DROP CONSTRAINT companies_ats_check;
ALTER TABLE companies ADD CONSTRAINT companies_ats_check CHECK (ats IN (
    'greenhouse', 'lever', 'ashby', 'workable', 'recruitee', 'teamtailor', 'personio',
    'breezy', 'bamboohr', 'smartrecruiters', 'html'));
