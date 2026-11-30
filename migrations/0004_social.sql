-- Social posting to Bluesky and Mastodon (PRD §5.4, docs/social-posts.md).

-- One account per chapter and network. The credentials (the Bluesky app
-- password, the Mastodon access token) are sealed with AES-256-GCM under
-- ENCRYPTION_KEY, with the chapter id and network as associated data, so a
-- sealed value copied to another row does not open. They are never read
-- back out through the API.
CREATE TABLE social_connections (
    chapter_id      uuid NOT NULL REFERENCES chapters(id),
    network         text NOT NULL CHECK (network IN ('bluesky', 'mastodon')),
    -- account is the Bluesky handle, or the Mastodon instance's https URL.
    account         text NOT NULL CHECK (account <> ''),
    -- service is the Bluesky PDS ("" means https://bsky.social); unused for Mastodon.
    service         text NOT NULL DEFAULT '',
    sealed          bytea NOT NULL,
    -- status is the last connection test: unchecked, ok or error.
    status          text NOT NULL DEFAULT 'unchecked' CHECK (status IN ('unchecked', 'ok', 'error')),
    account_name    text NOT NULL DEFAULT '',   -- what the network says the account is (@handle)
    last_checked_at timestamptz,
    last_error      text NOT NULL DEFAULT '',
    updated_by      uuid REFERENCES organizers(id),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (chapter_id, network)
);

-- Per-chapter post settings. A missing row means the defaults.
CREATE TABLE social_settings (
    chapter_id         uuid PRIMARY KEY REFERENCES chapters(id),
    -- Templates; "" means the built-in default for that kind.
    announce_template  text NOT NULL DEFAULT '',
    reminder_template  text NOT NULL DEFAULT '',
    cancelled_template text NOT NULL DEFAULT '',
    -- How long after publishing the announcement goes: a grace period in
    -- which unpublishing drops it.
    announce_delay_minutes integer NOT NULL DEFAULT 2 CHECK (announce_delay_minutes BETWEEN 0 AND 10080),
    reminder_time      time NOT NULL DEFAULT '10:00',  -- local time on the event day
    -- review_first makes new posts drafts that wait for Send now or a time.
    review_first       boolean NOT NULL DEFAULT false,
    updated_by         uuid REFERENCES organizers(id),
    updated_at         timestamptz NOT NULL DEFAULT now()
);

-- The outbox: one row per post per network. The worker sends a row only
-- after moving it from scheduled to sending in one UPDATE, and a sent row
-- is never sent again. idempotency_key goes to Mastodon as the
-- Idempotency-Key header and seeds the Bluesky record key, so a retry after
-- a crash finds the first attempt instead of posting twice.
CREATE TABLE social_posts (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    event_id        uuid NOT NULL REFERENCES events(id) ON DELETE CASCADE,
    kind            text NOT NULL CHECK (kind IN ('announce', 'reminder', 'cancelled')),
    network         text NOT NULL CHECK (network IN ('bluesky', 'mastodon')),
    body            text NOT NULL,
    scheduled_at    timestamptz,
    state           text NOT NULL CHECK (state IN ('draft', 'scheduled', 'sending', 'sent', 'failed', 'cancelled')),
    idempotency_key uuid NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    remote_id       text NOT NULL DEFAULT '',   -- Bluesky at:// URI, Mastodon status id
    remote_url      text NOT NULL DEFAULT '',
    attempts        integer NOT NULL DEFAULT 0,
    next_attempt_at timestamptz,
    last_error      text NOT NULL DEFAULT '',
    -- edited: an organizer changed the body, so an event edit no longer rewrites it.
    edited          boolean NOT NULL DEFAULT false,
    -- stale: the event changed after this was written or sent.
    stale           boolean NOT NULL DEFAULT false,
    -- source is a hash of the event details the body was made from.
    source          text NOT NULL DEFAULT '',
    dry_run         boolean NOT NULL DEFAULT false,  -- "sent" by SOCIAL_DRY_RUN: nothing was posted
    claimed_at      timestamptz,
    sent_at         timestamptz,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    CHECK (state <> 'scheduled' OR scheduled_at IS NOT NULL)
);
CREATE INDEX social_posts_event ON social_posts (event_id);
CREATE INDEX social_posts_due ON social_posts (scheduled_at) WHERE state = 'scheduled';
-- At most one live post of each kind per event and network.
CREATE UNIQUE INDEX social_posts_one_live ON social_posts (event_id, kind, network)
    WHERE state IN ('draft', 'scheduled', 'sending', 'sent');

-- The social scopes for API keys.
ALTER TABLE api_keys DROP CONSTRAINT api_keys_scopes_check;
ALTER TABLE api_keys ADD CONSTRAINT api_keys_scopes_check CHECK (cardinality(scopes) > 0 AND scopes <@ ARRAY[
    'events:read', 'events:write', 'venues:read', 'venues:write',
    'images:read', 'images:write', 'social:read', 'social:write', 'audit:read', 'organizers:admin']::text[]);
