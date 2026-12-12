CREATE TABLE jobhub.admin_audit_events (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    admin_user_id uuid NOT NULL REFERENCES jobhub.users (id),
    action text NOT NULL,
    target_type text NOT NULL,
    target_id uuid NOT NULL,
    previous_value text,
    new_value text,
    reason text,
    created_at timestamptz NOT NULL DEFAULT now(),
    CONSTRAINT admin_audit_events_action_valid CHECK (action IN ('job_moderation', 'company_status')),
    CONSTRAINT admin_audit_events_target_valid CHECK (target_type IN ('job', 'company')),
    CONSTRAINT admin_audit_events_reason_length CHECK (reason IS NULL OR char_length(reason) <= 1000)
);
CREATE INDEX admin_audit_events_created_idx ON jobhub.admin_audit_events (created_at DESC);
ALTER TABLE jobhub.admin_audit_events ENABLE ROW LEVEL SECURITY;
COMMENT ON TABLE jobhub.admin_audit_events IS 'Append-only log of admin moderation actions. Access is through the authenticated Go API only.';
