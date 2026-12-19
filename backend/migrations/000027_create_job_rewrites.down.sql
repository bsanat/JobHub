DROP TRIGGER IF EXISTS jobs_keep_rewrite ON jobhub.jobs;
DROP FUNCTION IF EXISTS jobhub.keep_job_rewrite();
UPDATE jobhub.jobs j SET title = r.source_title, description = r.source_description, skills = '{}'
FROM jobhub.job_rewrites r WHERE r.job_id = j.id AND r.status = 'done';
DROP TABLE IF EXISTS jobhub.job_rewrites;
