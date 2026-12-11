-- +goose Up
-- What kind of work a job is, so it matches what people chose at sign-up. employment_type
-- is the careers system's own wording ("Full-Time", "fulltime_permanent", "Contract"),
-- kept so the classifier can be re-run; work_types is our reading of it plus the title.
-- Empty work_types means the job doesn't say, and matching treats it as open to everyone.
ALTER TABLE jobs ADD COLUMN employment_type text CHECK (length(employment_type) <= 100);
ALTER TABLE jobs ADD COLUMN work_types text[] NOT NULL DEFAULT '{}'
    CHECK (work_types <@ ARRAY['freelance', 'full_time', 'part_time']);

-- +goose Down
ALTER TABLE jobs DROP COLUMN work_types;
ALTER TABLE jobs DROP COLUMN employment_type;
