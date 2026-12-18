-- People registered in the JobHub Telegram bot: chosen categories and city,
-- and when they last got new vacancies.
CREATE TABLE jobhub.telegram_subscribers (
    chat_id bigint PRIMARY KEY,
    telegram_user_id bigint NOT NULL,
    username text NOT NULL DEFAULT '',
    first_name text NOT NULL DEFAULT '',
    language text NOT NULL DEFAULT 'ru',
    categories text[] NOT NULL DEFAULT '{}',
    city_id text NOT NULL DEFAULT '',
    status text NOT NULL DEFAULT 'active',
    last_notified_at timestamptz NOT NULL DEFAULT now(),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT telegram_subscribers_language_valid CHECK (language IN ('ru', 'kk')),
    CONSTRAINT telegram_subscribers_status_valid CHECK (status IN ('active', 'stopped')),
    CONSTRAINT telegram_subscribers_sizes CHECK (length(username) <= 64 AND length(first_name) <= 128 AND length(city_id) <= 40 AND cardinality(categories) <= 30)
);

ALTER TABLE jobhub.telegram_subscribers ENABLE ROW LEVEL SECURITY;
CREATE INDEX telegram_subscribers_active_idx ON jobhub.telegram_subscribers (last_notified_at) WHERE status = 'active';
