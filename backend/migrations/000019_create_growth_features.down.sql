DELETE FROM jobhub.admin_audit_events WHERE action IN ('job_report', 'job_promotion');
ALTER TABLE jobhub.admin_audit_events DROP CONSTRAINT admin_audit_events_action_valid;
ALTER TABLE jobhub.admin_audit_events ADD CONSTRAINT admin_audit_events_action_valid
    CHECK (action IN ('job_moderation', 'company_status'));
CREATE OR REPLACE FUNCTION jobhub.job_is_listed(candidate jobhub.jobs)
RETURNS boolean
LANGUAGE sql
STABLE
AS $$
    SELECT jobhub.job_is_public(candidate)
       AND NOT EXISTS (SELECT 1 FROM jobhub.job_duplicates d WHERE d.job_id = candidate.id);
$$;
ALTER TABLE jobhub.jobs DROP COLUMN promoted_until;
DROP TABLE jobhub.company_domain_claims;
DROP TABLE jobhub.external_applies;
DROP TABLE jobhub.job_event_counts;
DROP TABLE jobhub.job_reports;
DROP TABLE jobhub.job_alerts;
