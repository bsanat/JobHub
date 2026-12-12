ALTER TABLE jobhub.ingestion_runs DROP CONSTRAINT ingestion_runs_request_budget;
UPDATE jobhub.ingestion_runs SET request_count = 50 WHERE request_count > 50;
ALTER TABLE jobhub.ingestion_runs ADD CONSTRAINT ingestion_runs_request_budget CHECK (request_count BETWEEN 0 AND 50);
