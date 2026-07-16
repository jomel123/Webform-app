-- Seed demo account and API key for local development
-- API key hash: bcrypt of 'demo-api-key-change-in-production' (cost 10)
INSERT INTO accounts (id, name, status)
VALUES (
    '00000000-0000-0000-0000-000000000001',
    'Demo Account',
    'active'
);

INSERT INTO api_keys (account_id, label, key_prefix, key_hash, lookup_digest)
VALUES (
    '00000000-0000-0000-0000-000000000001',
    'demo',
    'demo-api',
    '$2a$10$Ln.XBJ8KYByQakDSe12c0eZn2dKNwW/UBF57N2X3rVsBqCyBynyb.',
    'f49232d64fe71e9c4472bd2a0c7feca21da37a56927b175d5aa101e79c16d523'
);
