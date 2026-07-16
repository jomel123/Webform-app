-- Submissions tied to exact form version for schema integrity
CREATE TABLE submissions (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    account_id      UUID NOT NULL REFERENCES accounts(id),
    form_id         UUID NOT NULL REFERENCES forms(id),
    form_version_id UUID NOT NULL REFERENCES form_versions(id),
    data            JSONB NOT NULL,
    client_ip       INET,
    user_agent      TEXT,
    idempotency_key TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (form_id, idempotency_key)
);
