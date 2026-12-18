-- Daily count of AI resume assistant requests per user. Each request is a paid
-- Claude API call, so the API refuses new ones once a user or the whole site
-- reaches its daily limit.
CREATE TABLE jobhub.assistant_usage (
    user_id uuid NOT NULL REFERENCES jobhub.users(id) ON DELETE CASCADE,
    day date NOT NULL,
    requests integer NOT NULL DEFAULT 0 CHECK (requests >= 0),
    PRIMARY KEY (user_id, day)
);

CREATE INDEX assistant_usage_day_idx ON jobhub.assistant_usage (day);

ALTER TABLE jobhub.assistant_usage ENABLE ROW LEVEL SECURITY;
