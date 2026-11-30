-- API keys for the /api/v1 admin operations and /admin/mcp (docs/api.md).
-- Only the SHA-256 of a key is stored. A key belongs to an organizer and
-- stops working when that organizer is disabled.

CREATE TABLE api_keys (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    organizer_id uuid NOT NULL REFERENCES organizers(id),
    name         text NOT NULL CHECK (name <> '' AND length(name) <= 80),
    -- prefix is the key's first 12 characters ("bm_" and 9 more): shown in
    -- lists, and the index a key is looked up by before its hash is compared.
    prefix       text NOT NULL,
    key_hash     bytea NOT NULL UNIQUE CHECK (length(key_hash) = 32),
    scopes       text[] NOT NULL CHECK (cardinality(scopes) > 0 AND scopes <@ ARRAY[
                     'events:read', 'events:write', 'venues:read', 'venues:write',
                     'images:read', 'images:write', 'audit:read', 'organizers:admin']::text[]),
    created_at   timestamptz NOT NULL DEFAULT now(),
    expires_at   timestamptz NOT NULL CHECK (expires_at > created_at),
    last_used_at timestamptz,
    revoked_at   timestamptz
);
CREATE INDEX api_keys_prefix ON api_keys (prefix);
CREATE UNIQUE INDEX api_keys_active_name ON api_keys (organizer_id, lower(name)) WHERE revoked_at IS NULL;

-- Which key made a change, and by which route: session, api_key, mcp or
-- upload. The key's name is copied so the log reads without a join.
ALTER TABLE audit_log
    ADD COLUMN api_key_id   uuid REFERENCES api_keys(id),
    ADD COLUMN api_key_name text NOT NULL DEFAULT '',
    ADD COLUMN via          text NOT NULL DEFAULT '';

-- A single-use, ten-minute ticket to upload one image, made by the
-- create_image_upload tool so an MCP client can send a file with curl
-- instead of through the model. The URL carries the id; the secret goes in
-- the Authorization header.
CREATE TABLE upload_tickets (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    secret_hash  bytea NOT NULL CHECK (length(secret_hash) = 32),
    chapter_id   uuid NOT NULL REFERENCES chapters(id),
    organizer_id uuid NOT NULL REFERENCES organizers(id),
    api_key_id   uuid REFERENCES api_keys(id),
    alt_text     text NOT NULL CHECK (alt_text <> ''),
    created_at   timestamptz NOT NULL DEFAULT now(),
    expires_at   timestamptz NOT NULL,
    used_at      timestamptz,
    asset_id     uuid REFERENCES assets(id)
);
