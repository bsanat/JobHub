-- Indexes for foreign keys that had none. They speed up employer and admin
-- lookups by job and keep deletes of jobs, users and resumes from scanning
-- whole tables. All tables are small today, so plain CREATE INDEX is quick.
CREATE INDEX IF NOT EXISTS applications_job_id_idx ON jobhub.applications (job_id);
CREATE INDEX IF NOT EXISTS applications_resume_id_idx ON jobhub.applications (resume_id);
CREATE INDEX IF NOT EXISTS application_status_events_actor_user_id_idx ON jobhub.application_status_events (actor_user_id);
CREATE INDEX IF NOT EXISTS candidate_skills_skill_id_idx ON jobhub.candidate_skills (skill_id);
CREATE INDEX IF NOT EXISTS saved_jobs_job_id_idx ON jobhub.saved_jobs (job_id);
CREATE INDEX IF NOT EXISTS jobs_created_by_user_id_idx ON jobhub.jobs (created_by_user_id);
CREATE INDEX IF NOT EXISTS admin_audit_events_admin_user_id_idx ON jobhub.admin_audit_events (admin_user_id);
CREATE INDEX IF NOT EXISTS company_domain_claims_company_id_idx ON jobhub.company_domain_claims (company_id);
CREATE INDEX IF NOT EXISTS external_applies_job_id_idx ON jobhub.external_applies (job_id);
