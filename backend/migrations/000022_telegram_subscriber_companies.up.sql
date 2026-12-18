-- Companies a bot subscriber follows; their new vacancies always come.
ALTER TABLE jobhub.telegram_subscribers
    ADD COLUMN companies uuid[] NOT NULL DEFAULT '{}',
    ADD CONSTRAINT telegram_subscribers_companies_size CHECK (cardinality(companies) <= 50);
