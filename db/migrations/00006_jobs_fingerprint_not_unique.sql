-- +goose Up
-- A job is identified by its posting on a source: (source, external_id), which is
-- already UNIQUE. The fingerprint (company + title + location) was also UNIQUE, which
-- silently dropped real postings that share a title and place, such as two separate
-- "Freelance Translator, Remote" jobs. It stays as a plain index, for spotting the same
-- job on two different sources (job boards, from step 6b-3).
ALTER TABLE jobs DROP CONSTRAINT jobs_fingerprint_key;
CREATE INDEX jobs_fingerprint_idx ON jobs (fingerprint);

-- +goose Down
-- Fails on purpose if postings with the same fingerprint now exist: rolling back must
-- not delete real jobs without someone deciding to.
DROP INDEX jobs_fingerprint_idx;
ALTER TABLE jobs ADD CONSTRAINT jobs_fingerprint_key UNIQUE (fingerprint);
