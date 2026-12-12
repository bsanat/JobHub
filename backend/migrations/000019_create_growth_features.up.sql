-- Saved searches delivered by the Telegram bot or a daily email, without an account.
CREATE TABLE jobhub.job_alerts (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    channel text NOT NULL,
    query text NOT NULL DEFAULT '',
    city_id text NOT NULL DEFAULT '',
    language text NOT NULL DEFAULT 'ru',
    telegram_chat_id bigint,
    email text,
    start_code text NOT NULL UNIQUE,
    unsubscribe_token text NOT NULL UNIQUE,
    status text NOT NULL DEFAULT 'pending',
    last_sent_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    confirmed_at timestamptz,
    CONSTRAINT job_alerts_channel_valid CHECK (channel IN ('telegram', 'email')),
    CONSTRAINT job_alerts_status_valid CHECK (status IN ('pending', 'active', 'unsubscribed')),
    CONSTRAINT job_alerts_language_valid CHECK (language IN ('ru', 'kk')),
    CONSTRAINT job_alerts_query_size CHECK (length(query) <= 120 AND length(city_id) <= 40),
    CONSTRAINT job_alerts_email_for_email CHECK (channel <> 'email' OR (email IS NOT NULL AND length(email) <= 254))
);
ALTER TABLE jobhub.job_alerts ENABLE ROW LEVEL SECURITY;
CREATE INDEX job_alerts_active_idx ON jobhub.job_alerts (status, last_sent_at) WHERE status = 'active';

-- Visitor complaints. reporter_hash is a salted hash of the client, never the IP itself.
CREATE TABLE jobhub.job_reports (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    job_id uuid NOT NULL REFERENCES jobhub.jobs(id) ON DELETE CASCADE,
    reason text NOT NULL,
    comment text NOT NULL DEFAULT '',
    reporter_hash text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    resolved_at timestamptz,
    resolution text,
    CONSTRAINT job_reports_reason_valid CHECK (reason IN ('scam', 'closed', 'duplicate', 'other')),
    CONSTRAINT job_reports_comment_size CHECK (length(comment) <= 500),
    CONSTRAINT job_reports_resolution_valid CHECK (resolution IS NULL OR resolution IN ('hidden', 'kept')),
    UNIQUE (job_id, reporter_hash)
);
ALTER TABLE jobhub.job_reports ENABLE ROW LEVEL SECURITY;
CREATE INDEX job_reports_open_idx ON jobhub.job_reports (job_id) WHERE resolved_at IS NULL;

-- Daily counters for employer statistics.
CREATE TABLE jobhub.job_event_counts (
    job_id uuid NOT NULL REFERENCES jobhub.jobs(id) ON DELETE CASCADE,
    kind text NOT NULL,
    day date NOT NULL DEFAULT current_date,
    count integer NOT NULL DEFAULT 0,
    PRIMARY KEY (job_id, kind, day),
    CONSTRAINT job_event_counts_kind_valid CHECK (kind IN ('view', 'save', 'apply_click'))
);
ALTER TABLE jobhub.job_event_counts ENABLE ROW LEVEL SECURITY;

-- Candidates' clicks on "apply on the company site", shown in "My applications".
CREATE TABLE jobhub.external_applies (
    user_id uuid NOT NULL REFERENCES jobhub.users(id) ON DELETE CASCADE,
    job_id uuid NOT NULL REFERENCES jobhub.jobs(id) ON DELETE CASCADE,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, job_id)
);
ALTER TABLE jobhub.external_applies ENABLE ROW LEVEL SECURITY;

-- Employers prove they work at a company with a code sent to an address on its domain.
CREATE TABLE jobhub.company_domain_claims (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    company_id uuid NOT NULL REFERENCES jobhub.companies(id) ON DELETE CASCADE,
    user_id uuid NOT NULL REFERENCES jobhub.users(id) ON DELETE CASCADE,
    email text NOT NULL,
    code_hash text NOT NULL,
    attempts integer NOT NULL DEFAULT 0,
    expires_at timestamptz NOT NULL,
    verified_at timestamptz,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT company_domain_claims_attempts CHECK (attempts BETWEEN 0 AND 10)
);
ALTER TABLE jobhub.company_domain_claims ENABLE ROW LEVEL SECURITY;
CREATE INDEX company_domain_claims_user_idx ON jobhub.company_domain_claims (user_id, created_at DESC);

-- Paid or admin-granted placement at the top of the feed.
ALTER TABLE jobhub.jobs ADD COLUMN promoted_until timestamptz;

-- Three open complaints hide a vacancy until a moderator decides; a moderator's
-- "hidden" decision hides it for good.
CREATE OR REPLACE FUNCTION jobhub.job_is_listed(candidate jobhub.jobs)
RETURNS boolean
LANGUAGE sql
STABLE
AS $$
    SELECT jobhub.job_is_public(candidate)
       AND NOT EXISTS (SELECT 1 FROM jobhub.job_duplicates d WHERE d.job_id = candidate.id)
       AND NOT EXISTS (SELECT 1 FROM jobhub.job_reports r WHERE r.job_id = candidate.id AND r.resolution = 'hidden')
       AND (SELECT count(*) FROM jobhub.job_reports r WHERE r.job_id = candidate.id AND r.resolved_at IS NULL) < 3;
$$;

ALTER TABLE jobhub.admin_audit_events DROP CONSTRAINT admin_audit_events_action_valid;
ALTER TABLE jobhub.admin_audit_events ADD CONSTRAINT admin_audit_events_action_valid
    CHECK (action IN ('job_moderation', 'company_status', 'job_report', 'job_promotion'));
