-- Imported vacancies put into the JobHub format (short title, fixed sections).
-- The text as the source published it is kept here: importers overwrite
-- jobs.title and jobs.description on every run, and the trigger below puts the
-- edited text back while the source text is unchanged.
CREATE TABLE jobhub.job_rewrites (
    job_id uuid PRIMARY KEY REFERENCES jobhub.jobs(id) ON DELETE CASCADE,
    status text NOT NULL CHECK (status IN ('done', 'failed')),
    attempts integer NOT NULL DEFAULT 1,
    last_error text,
    source_title text NOT NULL,
    source_description text,
    title text,
    description text,
    company_name text,
    updated_at timestamptz NOT NULL DEFAULT now(),
    CHECK (status = 'failed' OR title IS NOT NULL)
);

ALTER TABLE jobhub.job_rewrites ENABLE ROW LEVEL SECURITY;

CREATE FUNCTION jobhub.keep_job_rewrite() RETURNS trigger
LANGUAGE plpgsql
SET search_path = ''
AS $$
DECLARE
    r jobhub.job_rewrites%ROWTYPE;
BEGIN
    SELECT * INTO r FROM jobhub.job_rewrites WHERE job_id = NEW.id AND status = 'done';
    IF NOT FOUND THEN
        RETURN NEW;
    END IF;
    IF NEW.title = r.source_title AND NEW.description IS NOT DISTINCT FROM r.source_description THEN
        NEW.title := r.title;
        NEW.description := r.description;
    ELSIF NEW.title <> r.title OR NEW.description IS DISTINCT FROM r.description THEN
        -- The source published a new text: show it as is until the next rewrite.
        DELETE FROM jobhub.job_rewrites WHERE job_id = NEW.id;
        NEW.skills := '{}';
        RETURN NEW;
    END IF;
    NEW.company_name_raw := COALESCE(NEW.company_name_raw, r.company_name);
    RETURN NEW;
END;
$$;

CREATE TRIGGER jobs_keep_rewrite
BEFORE UPDATE OF title, description ON jobhub.jobs
FOR EACH ROW WHEN (NEW.source <> 'jobhub')
EXECUTE FUNCTION jobhub.keep_job_rewrite();
