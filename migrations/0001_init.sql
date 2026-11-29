-- Chapters, venues, events and their images (PRD §6.5, milestone 2).

CREATE TABLE chapters (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    slug          text NOT NULL UNIQUE CHECK (slug ~ '^[a-z0-9][a-z0-9-]{0,30}$'),
    name          text NOT NULL,                 -- "SF Beer"
    location      text NOT NULL DEFAULT '',      -- "San Francisco"
    description   text NOT NULL DEFAULT '',
    time_zone     text NOT NULL,                 -- IANA name
    default_start time NOT NULL DEFAULT '18:00',
    default_end   time NOT NULL DEFAULT '20:00',
    bucket        text NOT NULL DEFAULT '',      -- Poikile bucket for the chapter's images
    profile_asset uuid,
    banner_asset  uuid,
    bluesky_handle text NOT NULL DEFAULT '',
    bluesky_did   text NOT NULL DEFAULT '',
    mastodon_url  text NOT NULL DEFAULT '',
    hashtags      text[] NOT NULL DEFAULT '{}',
    luma_calendar_id text NOT NULL DEFAULT '',   -- Luma calendar checked against (PRD §5.7)
    past_limit    integer NOT NULL DEFAULT 50 CHECK (past_limit >= 0),
    sort_order    integer NOT NULL DEFAULT 0,
    created_at    timestamptz NOT NULL DEFAULT now(),
    updated_at    timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE assets (
    id                uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    chapter_id        uuid NOT NULL REFERENCES chapters(id),
    kind              text NOT NULL DEFAULT 'image' CHECK (kind IN ('image')),
    content_type      text NOT NULL,
    width             integer NOT NULL DEFAULT 0,
    height            integer NOT NULL DEFAULT 0,
    size_bytes        bigint NOT NULL DEFAULT 0,
    sha256            text NOT NULL DEFAULT '',
    alt_text          text NOT NULL CHECK (alt_text <> ''),
    original_filename text NOT NULL DEFAULT '',
    -- variants: [{"name","width","height","content_type","size","etag"}]
    variants          jsonb NOT NULL DEFAULT '[]',
    -- legacy_path is the URL path the image had on the old static site
    -- ("/sf/banner-crafty-fox.jpg"); it redirects here and stays public.
    legacy_path       text UNIQUE,
    created_at        timestamptz NOT NULL DEFAULT now()
);

ALTER TABLE chapters
    ADD FOREIGN KEY (profile_asset) REFERENCES assets(id),
    ADD FOREIGN KEY (banner_asset) REFERENCES assets(id);

CREATE TABLE venues (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    chapter_id  uuid NOT NULL REFERENCES chapters(id),
    name        text NOT NULL,
    address     text NOT NULL DEFAULT '',
    yelp_url    text NOT NULL DEFAULT '',
    map_url     text NOT NULL DEFAULT '',
    photo_asset uuid REFERENCES assets(id),
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    UNIQUE (chapter_id, name, address)
);

CREATE TABLE events (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    chapter_id   uuid NOT NULL REFERENCES chapters(id),
    venue_id     uuid REFERENCES venues(id),
    title        text NOT NULL,
    starts_at    timestamptz NOT NULL,
    ends_at      timestamptz NOT NULL CHECK (ends_at > starts_at),
    status       text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'published', 'cancelled')),
    banner_asset uuid REFERENCES assets(id),
    photo_asset  uuid REFERENCES assets(id),
    notes        text NOT NULL DEFAULT '',
    luma_url     text NOT NULL DEFAULT '' CHECK (luma_url = '' OR luma_url ~ '^https://(luma\.com|lu\.ma)/'),
    sequence     integer NOT NULL DEFAULT 0,  -- iCal SEQUENCE, bumped on every edit
    published_at timestamptz,
    cancelled_at timestamptz,
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX events_chapter_starts ON events (chapter_id, starts_at);

CREATE TABLE server_settings (
    key   text PRIMARY KEY,
    value text NOT NULL
);
