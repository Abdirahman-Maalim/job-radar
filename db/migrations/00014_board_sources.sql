-- +goose Up
-- Job boards: Jooble and Adzuna. Each board-and-country pair is one row in companies
-- (ats 'jooble', ats_slug 'us'), so it is scanned, paused and reported like any other.
ALTER TABLE companies DROP CONSTRAINT companies_ats_check;
ALTER TABLE companies ADD CONSTRAINT companies_ats_check CHECK (ats IN (
    'greenhouse', 'lever', 'ashby', 'workable', 'recruitee', 'teamtailor', 'personio',
    'breezy', 'bamboohr', 'smartrecruiters', 'html', 'workday', 'ukg', 'jooble', 'adzuna'));

-- When the scanner last finished a scan of this row. Boards have small daily request
-- limits, so they are scanned only every few hours; this is how the scanner knows.
ALTER TABLE companies ADD COLUMN scanned_at timestamptz;

-- +goose Down
ALTER TABLE companies DROP COLUMN scanned_at;
-- Fails on purpose while board rows exist: remove them deliberately first.
ALTER TABLE companies DROP CONSTRAINT companies_ats_check;
ALTER TABLE companies ADD CONSTRAINT companies_ats_check CHECK (ats IN (
    'greenhouse', 'lever', 'ashby', 'workable', 'recruitee', 'teamtailor', 'personio',
    'breezy', 'bamboohr', 'smartrecruiters', 'html', 'workday', 'ukg'));
