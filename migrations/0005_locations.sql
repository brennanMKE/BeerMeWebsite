-- Chapters are now called locations (PRD §4.2). Everything is renamed in
-- place, so every row, id and foreign key is kept as it is; 0001-0004 still
-- say "chapter" because they are applied history.

ALTER TABLE chapters RENAME TO locations;
-- "location" was the city name ("San Francisco"); a location's location
-- would read badly.
ALTER TABLE locations RENAME COLUMN location TO city;
ALTER TABLE locations RENAME CONSTRAINT chapters_pkey TO locations_pkey;
ALTER TABLE locations RENAME CONSTRAINT chapters_slug_key TO locations_slug_key;
ALTER TABLE locations RENAME CONSTRAINT chapters_past_limit_check TO locations_past_limit_check;
ALTER TABLE locations RENAME CONSTRAINT chapters_profile_asset_fkey TO locations_profile_asset_fkey;
ALTER TABLE locations RENAME CONSTRAINT chapters_banner_asset_fkey TO locations_banner_asset_fkey;

-- The slug rule (locations.ValidSlug): 2-16 lowercase ASCII letters, digits
-- or hyphens, starting with a letter, and never a name the site uses for a
-- path or a subdomain. Keep the list the same as locations.Reserved.
ALTER TABLE locations DROP CONSTRAINT chapters_slug_check;
ALTER TABLE locations ADD CONSTRAINT locations_slug_check CHECK (
    slug ~ '^[a-z][a-z0-9-]{1,15}$'
    AND slug NOT IN (
        'accounts', 'admin', 'api', 'assets', 'atom', 'auth', 'events',
        'favicon.ico', 'feeds', 'go', 'healthz', 'ical', 'id', 'images',
        'mcp', 'media', 'next', 'robots.txt', 'rss', 'sitemap.xml', 'static',
        'well-known', 'www'
    )
);

ALTER TABLE assets RENAME COLUMN chapter_id TO location_id;
ALTER TABLE assets RENAME CONSTRAINT assets_chapter_id_fkey TO assets_location_id_fkey;

ALTER TABLE venues RENAME COLUMN chapter_id TO location_id;
ALTER TABLE venues RENAME CONSTRAINT venues_chapter_id_fkey TO venues_location_id_fkey;
ALTER TABLE venues RENAME CONSTRAINT venues_chapter_id_name_address_key TO venues_location_id_name_address_key;

ALTER TABLE events RENAME COLUMN chapter_id TO location_id;
ALTER TABLE events RENAME CONSTRAINT events_chapter_id_fkey TO events_location_id_fkey;
ALTER INDEX events_chapter_starts RENAME TO events_location_starts;

ALTER TABLE upload_tickets RENAME COLUMN chapter_id TO location_id;
ALTER TABLE upload_tickets RENAME CONSTRAINT upload_tickets_chapter_id_fkey TO upload_tickets_location_id_fkey;

-- Sealed credentials use the row's id as associated data, not the column
-- name, so they still open after the rename.
ALTER TABLE social_connections RENAME COLUMN chapter_id TO location_id;
ALTER TABLE social_connections RENAME CONSTRAINT social_connections_chapter_id_fkey TO social_connections_location_id_fkey;

ALTER TABLE social_settings RENAME COLUMN chapter_id TO location_id;
ALTER TABLE social_settings RENAME CONSTRAINT social_settings_chapter_id_fkey TO social_settings_location_id_fkey;
