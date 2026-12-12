-- One vacancy is often published on the company site, hh.kz and several
-- Telegram channels. Every copy keeps its own row (source tracking, expiry);
-- this table points a copy at the posting the public feed keeps.
CREATE TABLE jobhub.job_duplicates (
    job_id uuid PRIMARY KEY REFERENCES jobhub.jobs(id) ON DELETE CASCADE,
    canonical_job_id uuid NOT NULL REFERENCES jobhub.jobs(id) ON DELETE CASCADE,
    score real NOT NULL DEFAULT 0,
    reason text NOT NULL,
    detected_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT job_duplicates_not_self CHECK (job_id <> canonical_job_id)
);
ALTER TABLE jobhub.job_duplicates ENABLE ROW LEVEL SECURITY;
CREATE INDEX job_duplicates_canonical_idx ON jobhub.job_duplicates (canonical_job_id);

-- Listed = public and not a copy of another posting. Detail pages keep using
-- job_is_public so saved links to a copy still open.
CREATE OR REPLACE FUNCTION jobhub.job_is_listed(candidate jobhub.jobs)
RETURNS boolean
LANGUAGE sql
STABLE
AS $$
    SELECT jobhub.job_is_public(candidate)
       AND NOT EXISTS (SELECT 1 FROM jobhub.job_duplicates d WHERE d.job_id = candidate.id);
$$;
