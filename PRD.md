# PRD — Beer Beer Beer Me (beerbeerbeer.me), modernized

**Status:** Draft, ready to build. No code written.
**Written:** 2026-11-29
**Replaces:** the static site in `~/Developer/brennanMKE/beerbeerbeer.me` (copied into [`legacy/`](legacy/) in this repo) plus the Apache CGI scripts that generate its feeds.

## 1. Summary

beerbeerbeer.me runs **SF Beer**, a monthly social for Swift developers (or anyone, really) that moves to a different bar each month. Today it is a hand-edited static page, an `events.json` file, and CGI scripts on Apache that turn that file into iCal, RSS, Atom and an HTML fragment. Every new event means editing JSON, uploading a banner image by hand, and posting to Bluesky by hand.

The new site is one Go binary with PostgreSQL and a Svelte single-page app. Organizers sign in with a passkey through **Portiko**, running inside the same binary. Images live in S3 through **Poikile**. Events are entered in an admin screen, the feeds are generated from the database, and announcements go out to **Bluesky and a new Mastodon account** on a schedule.

Every public URL that exists today keeps working.

## 2. Goals and non-goals

### Goals

1. **Keep every public URL and feed working**, with no subscriber having to re-subscribe (§4).
2. **Organizers manage events in the browser**: create, edit, cancel, publish, with a banner and photo per event.
3. **Passkey-only sign-in** for organizers, through Portiko embedded in the site.
4. **Images in S3 through Poikile**, not in the repository and not on the server's disk.
5. **Automatic posting to Bluesky and Mastodon**: an announcement when an event is published, a reminder before it, and a cancellation notice if it is cancelled.
6. **Valid feeds.** Fix the defects in the current ones (§4.4) without changing their URLs.
7. **Multiple locations from day one.** `/sf/` is San Francisco, the first location. Others such as `/oak/` (Oakland) and `/sj/` (San Jose) are added in the admin screen, with no code change or deploy, and get the same pages, feeds and social posting as SF (§4.2).

### Non-goals (for v1)

- RSVPs, attendee accounts, or any sign-in for the public. Visitors never sign in.
- A mailing list or email newsletter.
- Passwords, magic links, or social login. Passkeys only.
- Reading replies or engagement back from Bluesky or Mastodon.
- Native apps.

## 3. Users

| Who | What they do |
|---|---|
| **Visitor** | Reads a location page such as `/sf/`, sees the next event and past ones, subscribes to a feed or follows a social account. Never signs in. |
| **Subscriber** | A calendar app, feed reader, or bot polling `/sf/ical`, `/sf/rss`, `/sf/atom`. |
| **Follower** | Sees posts on Bluesky (`@sf.beerbeerbeer.me`) or Mastodon (new account). |
| **Organizer** | Signs in with a passkey; manages a location's events, venues, images and social posts. |
| **Admin** | An organizer who can also add organizers, manage locations, and connect social accounts. The first account enrolled is the admin. |

## 4. URLs and feeds to preserve

### 4.1 Public URLs

| URL | Today | New |
|---|---|---|
| `https://www.beerbeerbeer.me/` | Static page, one tile linking to SF | SPA route listing locations (just SF for now) |
| `https://www.beerbeerbeer.me/sf/` | Static page + SSI fragment | SPA route for the SF location, with server-rendered meta tags (§6.4) |
| `https://www.beerbeerbeer.me/sf` (no slash) | Works | 301 to `/sf/` |
| `webcal://www.beerbeerbeer.me/sf/ical` (= `https://…/sf/ical`) | CGI, `text/calendar` | Go handler, `text/calendar; charset=utf-8` |
| `https://www.beerbeerbeer.me/sf/rss` | CGI, `application/rss+xml` | Go handler, same type |
| `https://www.beerbeerbeer.me/sf/atom` | CGI, `application/atom+xml` | Go handler, same type |
| `https://www.beerbeerbeer.me/sf/events` | CGI HTML fragment, used by SSI | Keep serving the fragment (other sites may embed it); not used by the SPA |
| `https://www.beerbeerbeer.me/sf/events.json` | Static file | Keep, generated from the database, same shape as today plus new fields |
| `https://www.beerbeerbeer.me/sf/*.jpg`, `*.png`, `/images/*.png`, `/favicon.ico` | Static files | Keep working. Old image paths 301 to the Poikile-served URL of the migrated asset; feed icons and favicon ship in the SPA's `public/` |
| `https://sf.beerbeerbeer.me/.well-known/atproto-did` | Returns `did:plc:soiwup4dlevrwj57xpaach74` | **Must keep working**: it is how Bluesky verifies the `sf.beerbeerbeer.me` handle. Served by the Go app for the `sf.` host (DID stored per location), or left as a static file in Apache. Do not break this during cutover. |

The URLs above are not special cases for SF: they are what every location gets, with `sf` as the first location's slug (§4.2). The `<link rel="alternate">` tags for the three feeds stay in the `<head>` of each location page, so feed readers keep discovering them.

### 4.2 Multiple locations

Each location is identified by a short **slug** that is its first path segment. SF is the first; Oakland and San Jose are examples of what comes next.

| Location | Slug | Page | Feeds | Bluesky handle (optional) |
|---|---|---|---|---|
| San Francisco | `sf` | `/sf/` | `/sf/ical`, `/sf/rss`, `/sf/atom` | `@sf.beerbeerbeer.me` (exists) |
| Oakland | `oak` | `/oak/` | `/oak/ical`, `/oak/rss`, `/oak/atom` | `@oak.beerbeerbeer.me` |
| San Jose | `sj` | `/sj/` | `/sj/ical`, `/sj/rss`, `/sj/atom` | `@sj.beerbeerbeer.me` |

Rules:

- **Every location gets the same URL set**: `/{slug}/`, `/{slug}` (301 to the slash form), `/{slug}/ical`, `/{slug}/rss`, `/{slug}/atom`, `/{slug}/events`, `/{slug}/events.json`, and `/{slug}/events/{event}` for a single event (with `/{slug}/events/{event}.ics`). One router pattern serves them all; no location is hard-coded, including SF.
- **Slugs** are 2–16 lowercase ASCII letters, digits or hyphens, starting with a letter. They are **permanent**: once a location is published its slug never changes, because calendar subscriptions and feed readers hold its URLs. A location can be hidden (archived), which keeps its feeds serving past events and stops new posts, but it is never renamed or deleted while published.
- **Reserved slugs** that can never be a location, because the site uses them: `admin`, `api`, `auth`, `id`, `media`, `images`, `assets`, `static`, `well-known`, `feeds`, `ical`, `rss`, `atom`, `events`, `www`, `favicon.ico`, `robots.txt`, `sitemap.xml`. Validation rejects these in the admin screen and the database (check constraint).
- **Unknown slugs** return a real 404 page with status 404, not the SPA shell with 200.
- **Each location has its own**: name (e.g. "SF Beer", "Oakland Beer"), description, time zone, default start and end time, banner and profile image, venues, events, image bucket, social connections, hashtags, and post templates. Venues belong to one location.
- **Social accounts are per location.** Each location may connect its own Bluesky account (handle `{slug}.beerbeerbeer.me` by convention) and Mastodon account, or none. A location with no connection simply doesn't post. The `{slug}.beerbeerbeer.me` host serves `/.well-known/atproto-did` from the DID stored on the location, so adding a handle needs only a DNS record for the subdomain pointing at the server, not a code change. Apache's vhost accepts `*.beerbeerbeer.me` for this.
- **Organizers are per location.** An organizer is granted one or more locations; admins see all. Someone who runs Oakland can't edit SF.
- **The home page** (`/`) lists published locations, each linking to `/{slug}/` with its next event. With one location it looks like today's single SF tile.
- **Combined feeds** (`/ical`, `/rss`, `/atom` covering every location) are optional and not in v1; if added later they must not collide with location slugs, which the reserved list guarantees.
- **Sitemap** (`/sitemap.xml`) lists every published location page and event.

### 4.3 Social accounts

| Network | Account | Status |
|---|---|---|
| Bluesky | `@sf.beerbeerbeer.me` (`did:plc:soiwup4dlevrwj57xpaach74`) | Exists. Posted to by hand today. |
| Mastodon | **New**, e.g. `@sfbeer@<instance>` | To be created for SF; other locations may get their own (Q7). See open question Q1. Verify it with a `rel="me"` link on `/sf/`. |

### 4.4 Feed defects to fix (URLs unchanged)

Found by fetching the live feeds on 2026-11-29:

- **iCal** uses `UUID:` instead of `UID:`, and the value is a new random UUID on every request, so calendar apps cannot tell an updated event from a new one. New: a stable `UID:<event uuid>@beerbeerbeer.me` stored with the event, plus `DTSTAMP`, `SEQUENCE` (bumped on every edit), `STATUS:CANCELLED` for cancelled events, `X-WR-CALNAME`, `X-WR-TIMEZONE`, a `VTIMEZONE` for `America/Los_Angeles` (or UTC times, as today), CRLF line endings and 75-octet line folding (RFC 5545).
- **RSS** `pubDate` is `2025-01-14`, not RFC 822, and every `<link>` and missing `<guid>` points at the same page. New: RFC 822 dates, a `<guid isPermaLink="false">` per event, and `<link>` to the event's own anchor or page.
- **Atom** gives every entry the same `<id>`, and `<updated>` is a bare date. New: a unique `tag:` URI per entry, RFC 3339 timestamps, an `<author>`, and `rel="self"`.
- **Feed order**: today oldest first. New: upcoming events first (soonest first), then past (newest first), limited to a configurable number of past events.
- Every feed validates with the W3C feed validator and an iCal validator; this is a test in CI (golden files).

Because today's iCal UIDs are random per request, there is nothing to preserve there; switching to stable UIDs can only improve what subscribers see.

## 5. Features

### 5.1 Public site

- **Location page (`/sf/`)**: banner and profile image, name and description, feed and social icons (iCal, RSS, Atom, Bluesky, Mastodon), the next event prominently (venue, date, time, address, map link, Yelp link, photo), then upcoming and past events.
- **Home (`/`)**: one tile per location, as today.
- Mobile first, fast on a phone in a bar: the public route must be small (aim for under 50 KB of JS for the public bundle, admin code split out).
- Add-to-calendar link per event (single-event `.ics`), in addition to the subscription.
- Times always shown in the location's time zone.

### 5.2 Admin (organizers)

All under `/admin/`, behind a Portiko session.

- **Events**: create, edit, duplicate (the usual case: same time, new bar), publish, unpublish, cancel. Draft events do not appear anywhere public.
- **Venues**: name, address, Yelp URL, map URL, default photo. Venues are reused (Fieldwork has hosted twice).
- **Images**: upload banner and photo through Poikile (pre-signed PUT), pick an existing one, crop focal point for the banner.
- **Locations**: name, slug, description, time zone, default start/end time, profile and banner image, Bluesky and Mastodon connections. Admin only.
- **Organizers**: invite by code, remove, mark admin. Admin only.
- **Social posts**: see and edit the drafts for each event before they go out (§5.4).
- **Audit log**: who changed what, when.

### 5.3 Authentication (Portiko, embedded)

Follow Agora's pattern (`~/Developer/Kolonnade/Agora/internal/idp`, `internal/config/portiko.go`):

- Portiko's `provider` runs **in-process**, served at `https://www.beerbeerbeer.me/id` (the issuer), on the site's own port.
- Its tables live in a **`portiko` schema** of the site's database; `provider.Migrate` runs on every start.
- The site registers itself as a first-party client with `RegisterClient` on every start (redirect `/auth/callback`, back-channel logout `/auth/backchannel-logout`, events `/auth/events`).
- The site is a relying party through `rp` and `rp/session`, reaching the provider in-process (loopback) so startup does not depend on Apache.
- **Passkeys only.** `PORTIKO_PASSWORDS=off`. WebAuthn RP ID `beerbeerbeer.me` (the apex, so a future `sf.` or other host still works), origin `https://www.beerbeerbeer.me`.
- **Registration**: `PORTIKO_REGISTRATION=code` with `PORTIKO_BOOTSTRAP_CODE` for the first admin; afterwards organizers join only by an invite an admin creates (a `RegistrationPolicy`, as Agora does).
- **Authorization is the site's, not Portiko's.** The site keeps an `organizers` table keyed by Portiko subject, with `is_admin` and location membership. Portiko answers only who someone is.
- Mail for recovery goes through SES SMTP (`PORTIKO_SMTP_*`), or is disabled in development.
- Cookies are host-only `__Host-` cookies.

Portiko and Poikile are imported as Go modules (`github.com/Kolonnade/Portiko`, `github.com/Kolonnade/Poikile`), pinned to a commit. **Do not copy their code**; open an issue upstream if something needed is unexported. During development a `go.work` in a parent directory may point at local checkouts, as Agora does; the committed `go.mod` must build without it.

### 5.4 Social posting (Bluesky and Mastodon)

Reference: OpenCircuitSF's `internal/bluesky`, `internal/mastodon`, `internal/outbox`, and `docs/social-posts.md` in `~/Developer/OpenCircuitSF/Website`. Those are `internal` packages, so adapt them into this repo; keep their tests.

- **Connections**, per location, stored encrypted at rest:
  - Bluesky: handle + app password (atproto `createSession`, refresh the session, `createRecord` for `app.bsky.feed.post`), with link facets, hashtag facets, an external embed card for the event URL, and image upload (`uploadBlob`) for the event photo, with alt text.
  - Mastodon: instance URL + access token with `write:statuses write:media` scope; `POST /api/v2/media` then `POST /api/v1/statuses` with an `Idempotency-Key` header.
- **Post kinds per event**: *announce* (when published, or at a set lead time), *reminder* (day of, e.g. 10:00), *cancelled* (when cancelled after an announcement). Each kind has a default template per location, rendered into a draft the organizer can edit per network (Bluesky's 300-grapheme limit and Mastodon's 500-character limit are checked in the editor).
- **Outbox**: every post is a row with a scheduled time, network, body, idempotency key and state (`draft`, `scheduled`, `sending`, `sent`, `failed`, `cancelled`). A worker in the same binary sends due rows, retries with backoff, and never sends the same row twice (the idempotency key and the stored remote URI/ID guard retries). Editing an event after its announcement does not repost; it flags the draft as stale.
- **Hashtags** on the last line, lowercase, at most two (`#sanfrancisco #swiftlang` as defaults; configurable per location).
- **Kill switch**: a server setting that pauses all sending, and a dry-run mode for development that logs instead of posting.
- Record the remote post URL on the event, and show it in admin.

### 5.5 Images (Poikile)

Follow Agora's pattern (`~/Developer/Kolonnade/Agora/internal/assets`, `internal/server/server.go`):

- `store/s3` in production, `store/fs` (via `STORAGE_DIR`) in development; MinIO optional locally.
- One bucket per location (Poikile `bucket`, a site-specific kind such as `loc`), with keys `"<uuid>/original"` and `"<uuid>/<variant>"`. Filenames and alt text live in Postgres, never in keys.
- Upload by pre-signed PUT, limited to images and a size cap (e.g. 15 MB).
- `process/image` produces display sizes (banner, card, thumbnail, social) with private metadata (EXIF GPS) stripped; the original is kept untouched.
- Served through the app at `/media/{asset}/{variant}` by Poikile's `serve` handler and its two-tier cache. Poikile never decides who may see an asset; the site's resolver allows any asset attached to a published event or location, and organizers for anything else.
- Long `Cache-Control` with content-hashed URLs for public images, so Apache or a CDN can cache them.
- **Migration**: import every image in `legacy/sf/` (banners, photos, profile) into the SF bucket, attach them to the right events and location, and 301 the old paths. The oversized `banner (too big).png` is not migrated.

## 6. Architecture

### 6.1 Shape

```
Browser ── Apache (TLS, www.beerbeerbeer.me, sf.beerbeerbeer.me) ── beerme (Go, :8080)
                                                                    ├─ /           SPA (embedded web/dist)
                                                                    ├─ /sf/…        feeds, fragment, json
                                                                    ├─ /api/…       JSON API for the SPA
                                                                    ├─ /id/…        Portiko provider (embedded)
                                                                    ├─ /auth/…      relying-party callbacks
                                                                    ├─ /media/…     Poikile serve
                                                                    └─ workers      outbox sender, session sweep
                                                                         │
                                                       PostgreSQL ───────┤  schemas: public, portiko
                                                       S3 (Poikile) ─────┘
                                                       Bluesky / Mastodon APIs (outbound)
```

One binary, one systemd unit, one database. The SPA is built by Vite and embedded with `//go:embed`.

### 6.2 Stack

| Layer | Choice |
|---|---|
| Server | Go 1.26, `net/http` with the 1.22+ pattern router, `log/slog` |
| Database | PostgreSQL 16+, `pgx/v5`, plain SQL migrations in `migrations/`, run on start |
| Frontend | Svelte 5 + TypeScript + Vite, SPA, `svelte-check`, Vitest (same toolchain as OpenCircuitSF's `web/`) |
| Identity | Portiko (`provider`, `rp`, `rp/session`), embedded |
| Assets | Poikile (`store/s3`, `store/fs`, `bucket`, `upload`, `process/image`, `cache`, `serve`) |
| Feeds | Hand-written encoders with golden-file tests (no feed library needed) |
| Hosting | Existing Amazon Linux EC2 host, Apache 2 as the TLS reverse proxy, systemd |

### 6.3 Repository layout

```
cmd/beerme/          main: config, migrate, start provider, server, workers
internal/config/     env loading and validation
internal/db/         pool, migrations runner
internal/locations/  locations, venues, events (domain + store)
internal/feeds/      ical, rss, atom, fragment, events.json
internal/idp/        embedded Portiko provider
internal/auth/       relying party, organizers, invites, middleware
internal/assets/     Poikile wiring and resolver
internal/social/     bluesky, mastodon, outbox worker, templates
internal/api/        JSON API for the SPA
internal/web/        SPA serving, meta-tag injection, legacy redirects
migrations/          NNNN_name.sql
web/                 Svelte app (src/, public/, dist/ embedded)
scripts/             import-legacy (events.json + images), dev helpers
deploy/              systemd unit, Apache vhost, env example
docs/                configuration, deployment, feeds, social posting
```

### 6.4 SPA and link previews

Link previews (Bluesky, Mastodon, iMessage, Slack) do not run JavaScript. For `/` and `/{slug}/` the Go server fills the embedded `index.html` with real `<title>`, Open Graph, Twitter card, feed `<link rel="alternate">`, and `rel="me"` tags for the location and its next event before sending it. It also inlines the location's event list as `<noscript>` HTML (the same output as `/sf/events`) so the page reads without JavaScript and for search engines.

### 6.5 Data model (first cut)

- `locations` (id, slug unique and immutable once published, name, description, time_zone, default_start, default_end, profile_asset, banner_asset, bluesky_did, hashtags, status `draft|published|archived`, sort_order, created_at, …)
- `venues` (id, location_id, name, address, yelp_url, map_url, photo_asset)
- `events` (id uuid, location_id, venue_id, title, starts_at timestamptz, ends_at, status `draft|published|cancelled`, banner_asset, photo_asset, notes, sequence, published_at, updated_at)
- `assets` (id, location_id, kind, content_type, width, height, alt_text, original_filename, created_by)
- `organizers` (portiko_subject, display_name, is_admin, created_at, disabled_at), `location_organizers`
- `invites` (code hash, created_by, expires_at, used_by)
- `social_connections` (location_id, network, handle/instance, encrypted credentials, status)
- `social_posts` (id, event_id, kind, network, body, scheduled_at, state, idempotency_key, remote_id, remote_url, attempts, last_error)
- `audit_log` (actor, action, subject, before/after JSON, at)
- `server_settings` (key, value)

Event start and end are stored as `timestamptz`, computed from the location's local date and time when entered; feeds render in UTC or with `TZID`.

## 7. Migration and cutover

1. Import `legacy/sf/events.json` (13 events, Trick Dog 2025-01-14 through Crafty Fox 2026-11-10) as published SF events, creating venues from `location`, `address`, `yelp`.
2. Import images from `legacy/sf/` and `legacy/images/` into Poikile and attach them.
3. Store the Bluesky DID and connect the Bluesky app password; create and connect the Mastodon account.
4. Run the new binary beside Apache's CGI on a staging host name; diff the feeds against the old ones (same events, same times).
5. Switch Apache's `www.beerbeerbeer.me` vhost to proxy to the Go app. Keep `sf.beerbeerbeer.me/.well-known/atproto-did` working before, during and after.
6. Keep the old repository and CGI scripts in place, disabled, for one month for rollback.

## 8. Configuration (environment)

`BASE_URL`, `DATABASE_URL`, `LISTEN_ADDR`, `COOKIE_KEY`, `ENCRYPTION_KEY` (social credentials), `PORTIKO_EMBEDDED=1`, `PORTIKO_CRYPTO_KEY`, `PORTIKO_REGISTRATION`, `PORTIKO_BOOTSTRAP_CODE`, `PORTIKO_PASSWORDS=off`, `PORTIKO_SMTP_*`, `PORTIKO_EMAIL_FROM`, `PORTIKO_TRUSTED_PROXIES`, `S3_REGION`, `S3_ENDPOINT` (MinIO), `BUCKET_PREFIX`, `STORAGE_DIR` (development), `SOCIAL_DRY_RUN`, `SOCIAL_PAUSED`. Documented in `docs/configuration.md`; secrets only in `.env` (git-ignored) or the systemd environment file.

## 9. Quality bar

- `go test ./...` with a real PostgreSQL (test database per package), `go vet`, `staticcheck`.
- Golden-file tests for every feed and the fragment; feeds pass W3C and iCal validation.
- Bluesky and Mastodon clients tested against `httptest` servers; never call the real networks in tests.
- `npm run check` and `npm test` in `web/`.
- Accessibility: images have alt text (required at upload), color contrast passes, keyboard-usable admin.
- Security: CSRF protection on every state-changing API call, strict CSP, host-only cookies, credentials encrypted at rest, rate limits on the API, no secrets in logs.

## 10. Milestones

1. **Skeleton** — Go module, config, migrations, embedded SPA placeholder, health check, CI.
2. **Read-only public site** — locations, venues, events schema with SF as the first location; legacy import; generic `/{slug}/…` routing tested with a second fixture location (`oak`); `/`, `/sf/`, all feeds, fragment, events.json, redirects. Feature parity with today.
3. **Sign-in** — embedded Portiko, passkey enrollment with bootstrap code, organizers and invites.
4. **Admin** — events, venues, locations CRUD; audit log.
5. **Images** — Poikile upload, processing, serving; migrate legacy images.
6. **Social** — Bluesky and Mastodon connections, templates, outbox worker, dry run.
7. **Cutover** — deploy, Apache switch, verify feeds and the Bluesky handle, retire CGI.

## 11. Open questions

- **Q1.** Which Mastodon instance hosts the new account (e.g. `mastodon.social`, `sfba.social`, `hachyderm.io`, `iosdev.space`), and what handle?
- **Q2.** Is the audience still "Swift developers" first? It sets the default hashtags (`#swiftlang`, `#iosdev`, `#sanfrancisco`).
- **Q3.** Same EC2 host as today, or a new one? Is PostgreSQL already on it?
- **Q4.** Should `{slug}.beerbeerbeer.me` hosts serve anything besides the atproto DID (e.g. redirect to `/{slug}/`)?
- **Q7.** One Mastodon account per location, or one shared account that posts for every location?
- **Q5.** Keep the `/sf/events` HTML fragment indefinitely, or retire it after checking server logs for outside users?
- **Q6.** Reminder timing and lead time for announcements (defaults proposed: announce on publish, reminder at 10:00 on the day).
