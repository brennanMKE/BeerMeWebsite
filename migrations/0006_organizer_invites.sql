-- Organizer invites (docs/invites.md): an admin makes a single-use link,
-- /join/<code>; whoever opens it and signs in becomes an organizer. Only a
-- hash of the code is kept. An invite is bound to the account that uses it
-- (its Portiko subject), never to an email address.
CREATE TABLE organizer_invites (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    token_hash  bytea NOT NULL UNIQUE,           -- SHA-256 of the code
    created_by  uuid NOT NULL REFERENCES organizers(id),
    note        text NOT NULL DEFAULT '',
    is_admin    boolean NOT NULL DEFAULT false,  -- the organizer it makes is an admin
    created_at  timestamptz NOT NULL DEFAULT now(),
    expires_at  timestamptz NOT NULL,
    revoked_at  timestamptz,
    used_by     uuid REFERENCES organizers(id),
    used_at     timestamptz,
    CHECK ((used_by IS NULL) = (used_at IS NULL))
);
CREATE INDEX organizer_invites_created ON organizer_invites (created_at DESC);

-- /join is a page now, so no location may be called "join".
ALTER TABLE locations DROP CONSTRAINT locations_slug_check;
ALTER TABLE locations ADD CONSTRAINT locations_slug_check CHECK (
    slug ~ '^[a-z][a-z0-9-]{1,15}$'
    AND slug NOT IN (
        'accounts', 'admin', 'api', 'assets', 'atom', 'auth', 'events',
        'favicon.ico', 'feeds', 'go', 'healthz', 'ical', 'id', 'images',
        'join', 'mcp', 'media', 'next', 'robots.txt', 'rss', 'sitemap.xml',
        'static', 'well-known', 'www'
    )
);
