-- Immutable published form snapshots
CREATE TABLE form_versions (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    form_id         UUID NOT NULL REFERENCES forms(id) ON DELETE CASCADE,
    version_number  INT NOT NULL,
    definition      JSONB NOT NULL,
    published_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    published_by    UUID REFERENCES accounts(id),
    UNIQUE (form_id, version_number)
);
