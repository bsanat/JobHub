-- Past answers of the AI resume assistant, so a person can open them again.
-- Only the latest 30 per person are kept.
CREATE TABLE jobhub.assistant_history (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id uuid NOT NULL REFERENCES jobhub.users(id) ON DELETE CASCADE,
    kind text NOT NULL CHECK (kind IN ('review', 'resume')),
    instruction text NOT NULL DEFAULT '',
    title text NOT NULL DEFAULT '',
    score integer,
    result jsonb NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX assistant_history_user_idx ON jobhub.assistant_history (user_id, created_at DESC);

ALTER TABLE jobhub.assistant_history ENABLE ROW LEVEL SECURITY;
