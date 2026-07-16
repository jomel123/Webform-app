-- API keys: supports rotation and multiple keys per account
CREATE TABLE api_keys (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    account_id      UUID NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    label           TEXT NOT NULL DEFAULT 'default',
    key_prefix      TEXT NOT NULL,
    key_hash        TEXT NOT NULL,
    lookup_digest   TEXT NOT NULL UNIQUE,
    last_used_at    TIMESTAMPTZ,
    revoked_at      TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_api_keys_account ON api_keys(account_id);
CREATE INDEX idx_api_keys_prefix ON api_keys(key_prefix) WHERE revoked_at IS NULL;
