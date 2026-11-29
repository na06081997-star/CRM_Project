CREATE TABLE mcp_tokens (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name         text NOT NULL CHECK (length(name) BETWEEN 1 AND 80),
    user_id      uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    scope        text NOT NULL CHECK (scope IN ('read', 'full')),
    token_hash   bytea NOT NULL UNIQUE,
    prefix       text NOT NULL,
    allowed_ips  cidr[] NOT NULL CHECK (cardinality(allowed_ips) BETWEEN 1 AND 50),
    created_by   uuid REFERENCES users (id) ON DELETE SET NULL,
    created_at   timestamptz NOT NULL DEFAULT now(),
    expires_at   timestamptz,
    last_used_at timestamptz,
    last_used_ip text,
    revoked_at   timestamptz
);

ALTER TABLE audit_log ADD COLUMN mcp_token_id uuid REFERENCES mcp_tokens (id) ON DELETE SET NULL;
CREATE INDEX audit_log_created_idx ON audit_log (created_at DESC);
CREATE INDEX audit_log_actor_idx ON audit_log (actor_id, created_at DESC);
CREATE INDEX audit_log_mcp_idx ON audit_log (mcp_token_id, created_at DESC) WHERE mcp_token_id IS NOT NULL;
