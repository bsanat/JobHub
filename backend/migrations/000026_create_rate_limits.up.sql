-- Attempt counters for login, registration and other forms bots abuse. Keys
-- are hashes (never a raw IP or email); a row lives for one time window.
-- The API runs as many serverless copies, so the counts must be shared here.
CREATE TABLE jobhub.rate_limits (
    key text NOT NULL,
    window_start timestamptz NOT NULL,
    hits integer NOT NULL DEFAULT 1,
    PRIMARY KEY (key, window_start)
);

CREATE INDEX rate_limits_window_idx ON jobhub.rate_limits (window_start);

ALTER TABLE jobhub.rate_limits ENABLE ROW LEVEL SECURITY;
