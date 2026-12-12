-- Company career sites without a listing API need one request per vacancy
-- (Halyk Bank publishes ~80). Keep a hard ceiling, but above one site's size.
ALTER TABLE jobhub.ingestion_runs DROP CONSTRAINT ingestion_runs_request_budget;
ALTER TABLE jobhub.ingestion_runs ADD CONSTRAINT ingestion_runs_request_budget CHECK (request_count BETWEEN 0 AND 150);
