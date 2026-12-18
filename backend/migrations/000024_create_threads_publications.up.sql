-- Vacancies posted to the JobHub Threads account. A row is claimed as
-- 'sending' before the post goes out, so a vacancy is never posted twice.
CREATE TABLE jobhub.threads_publications (
    job_id uuid PRIMARY KEY REFERENCES jobhub.jobs(id) ON DELETE CASCADE,
    status text NOT NULL CHECK (status IN ('sending', 'sent', 'failed')),
    threads_media_id text,
    error_code text,
    attempts integer NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    sent_at timestamptz
);

CREATE INDEX threads_publications_sent_at_idx
    ON jobhub.threads_publications (sent_at)
    WHERE status = 'sent';

ALTER TABLE jobhub.threads_publications ENABLE ROW LEVEL SECURITY;

-- Long-lived access tokens of outside services that the scheduled jobs renew
-- themselves (a Threads token lasts 60 days and is refreshed weekly).
CREATE TABLE jobhub.integration_tokens (
    name text PRIMARY KEY CHECK (name IN ('threads')),
    token text NOT NULL CHECK (length(token) > 0),
    refreshed_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz
);

ALTER TABLE jobhub.integration_tokens ENABLE ROW LEVEL SECURITY;
